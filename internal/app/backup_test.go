package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/backup"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var ownPlace = app.BackupPlace{Endpoint: "http://storage:8333", Bucket: "bonsai-photos"}

func mustSecret(value string) backup.Secret {
	secret, err := backup.ParseSecret(value)
	if err != nil {
		panic(err)
	}
	return secret
}

func backupInput(change func(in *app.BackupInput)) app.BackupInput {
	in := app.BackupInput{
		Endpoint: "https://s3.example.com", Region: "us-east-1", Bucket: "bonsai-copy", Folder: "bonsai-keeper", AccessKey: "key", Secret: mustSecret("hidden"),
	}
	if change != nil {
		change(&in)
	}
	return in
}

func fakeBox() *SecretBoxMock {
	return &SecretBoxMock{
		SealFunc: func(_ uuid.UUID, secret backup.Secret) ([]byte, error) {
			return []byte("sealed:" + secret.Value()), nil
		},
		OpenFunc: func(uuid.UUID, []byte) (backup.Secret, error) { return mustSecret("stored"), nil },
	}
}

func backupsOf(b *backup.Backup, findErr error) *BackupRepositoryMock {
	return &BackupRepositoryMock{
		FindByOwnerFunc: func(context.Context, uuid.UUID) (*backup.Backup, error) { return b, findErr },
		SaveFunc:        func(context.Context, *backup.Backup) error { return nil },
		SaveStatusFunc:  func(context.Context, *backup.Backup) error { return nil },
		RequestFunc:     func(context.Context, uuid.UUID, time.Time) error { return nil },
		DeleteFunc:      func(context.Context, uuid.UUID) error { return nil },
	}
}

func TestSaveBackup_Handle(t *testing.T) {
	t.Parallel()
	cmd := func(change func(c *app.SaveBackupCmd)) app.SaveBackupCmd {
		c := app.SaveBackupCmd{OwnerID: careOwnerID, Input: backupInput(nil), Frequency: "monthly", RunAt: "04:30", At: now}
		if change != nil {
			change(&c)
		}
		return c
	}
	tests := []struct {
		name           string
		cmd            cqs.Command
		stored         *backup.Backup
		findErr        error
		saveErr        error
		expectedErr    error
		expectedSecret string
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "an invalid address", cmd: cmd(func(c *app.SaveBackupCmd) { c.Input.Endpoint = "s3" }), expectedErr: backup.ErrInvalidEndpoint},
		{
			name: "the storage of the app", expectedErr: backup.ErrSamePlace,
			cmd: cmd(func(c *app.SaveBackupCmd) { c.Input.Endpoint, c.Input.Bucket = "http://STORAGE:8333/", "bonsai-photos" }),
		},
		{name: "an unknown frequency", cmd: cmd(func(c *app.SaveBackupCmd) { c.Frequency = "hourly" }), expectedErr: backup.ErrInvalidFrequency},
		{name: "an invalid time", cmd: cmd(func(c *app.SaveBackupCmd) { c.RunAt = "25:00" }), expectedErr: user.ErrInvalidReminderTime},
		{name: "a failing read", cmd: cmd(nil), findErr: errTest, expectedErr: errTest},
		{name: "a failing write", cmd: cmd(nil), findErr: backup.ErrNotFound, saveErr: errTest, expectedErr: errTest},
		{
			name: "new settings without a secret", cmd: cmd(func(c *app.SaveBackupCmd) { c.Input.Secret = backup.Secret{} }),
			findErr: backup.ErrNotFound, expectedErr: backup.ErrInvalidSecret,
		},
		{name: "new settings", cmd: cmd(nil), findErr: backup.ErrNotFound, expectedSecret: "sealed:hidden"},
		{name: "stored settings and a new secret", cmd: cmd(nil), stored: fixtures.BackupBuilder{}.Build(), expectedSecret: "sealed:hidden"},
		{
			name: "stored settings and no new secret", cmd: cmd(func(c *app.SaveBackupCmd) { c.Input.Secret = backup.Secret{} }),
			stored: fixtures.BackupBuilder{}.Build(), expectedSecret: "sealed",
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it saves the settings or returns the expected error`, func(t *testing.T) {
			t.Parallel()
			backups := backupsOf(tt.stored, tt.findErr)
			backups.SaveFunc = func(context.Context, *backup.Backup) error { return tt.saveErr }

			_, err := app.NewSaveBackup(backups, fakeBox(), ownPlace, tracer()).Handle(t.Context(), tt.cmd)

			requireError(t, tt.expectedErr, err)
			if tt.expectedErr != nil {
				return
			}
			saved := backups.SaveCalls()[0].B.Settings()
			require.Equal(t, tt.expectedSecret, string(saved.SealedSecret))
			require.Equal(t, backup.Monthly, saved.Frequency)
			require.Equal(t, "04:30", saved.RunAt.String())
		})
	}
}

type memoryStore struct {
	files   map[string][]byte
	putErr  error
	listErr error
	getErr  error
	puts    []string
	onPut   func()
}

func (m *memoryStore) mock() *BackupStoreMock {
	return &BackupStoreMock{
		ListFunc: func(_ context.Context, prefix string) (map[string]int64, error) {
			found := map[string]int64{}
			for key, data := range m.files {
				if len(key) >= len(prefix) && key[:len(prefix)] == prefix {
					found[key] = int64(len(data))
				}
			}
			return found, m.listErr
		},
		GetFunc: func(_ context.Context, key string, _ int64) ([]byte, error) {
			if m.getErr != nil {
				return nil, m.getErr
			}
			data, found := m.files[key]
			if !found {
				return nil, backup.ErrFileNotFound
			}
			return data, nil
		},
		PutFunc: func(_ context.Context, key, _ string, data []byte) error {
			if m.onPut != nil {
				m.onPut()
			}
			if m.putErr != nil {
				return m.putErr
			}
			m.puts = append(m.puts, key)
			m.files[key] = data
			return nil
		},
		DeleteFunc: func(_ context.Context, key string) error {
			delete(m.files, key)
			return nil
		},
	}
}

func storesOf(m *memoryStore) *BackupStoresMock {
	return &BackupStoresMock{OpenFunc: func(*backup.Destination, backup.Secret) app.BackupStore { return m.mock() }}
}

func TestTestBackup_Handle(t *testing.T) {
	t.Parallel()
	typed, blank := backupInput(nil), backupInput(func(in *app.BackupInput) { in.Secret = backup.Secret{} })
	tests := []struct {
		name           string
		cmd            cqs.Command
		findErr        error
		putErr         error
		listErr        error
		expectedErr    error
		expectedSecret string
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "a denied write", cmd: app.TestBackupCmd{OwnerID: careOwnerID, Input: typed}, putErr: backup.ErrDenied, expectedErr: backup.ErrDenied},
		{name: "a denied list", cmd: app.TestBackupCmd{OwnerID: careOwnerID, Input: typed}, listErr: backup.ErrDenied, expectedErr: backup.ErrDenied},
		{name: "no secret at all", cmd: app.TestBackupCmd{OwnerID: careOwnerID, Input: blank}, findErr: backup.ErrNotFound, expectedErr: backup.ErrInvalidSecret},
		{name: "a failing read", cmd: app.TestBackupCmd{OwnerID: careOwnerID, Input: blank}, findErr: errTest, expectedErr: errTest},
		{name: "a typed secret", cmd: app.TestBackupCmd{OwnerID: careOwnerID, Input: typed}, expectedSecret: "hidden"},
		{name: "the stored secret", cmd: app.TestBackupCmd{OwnerID: careOwnerID, Input: blank}, expectedSecret: "stored"},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it writes, lists and deletes a file or returns the expected error`, func(t *testing.T) {
			t.Parallel()
			store := &memoryStore{files: map[string][]byte{}, putErr: tt.putErr, listErr: tt.listErr}
			stores := storesOf(store)
			backups := backupsOf(fixtures.BackupBuilder{}.Build(), tt.findErr)

			_, err := app.NewTestBackup(backups, fakeBox(), stores, ownPlace, tracer()).Handle(t.Context(), tt.cmd)

			requireError(t, tt.expectedErr, err)
			if tt.expectedErr != nil {
				return
			}
			require.Equal(t, tt.expectedSecret, stores.OpenCalls()[0].Secret.Value())
			require.Len(t, store.puts, 1)
			require.Empty(t, store.files)
		})
	}
}

type backupRun struct {
	deps    app.RunBackupDeps
	backups *BackupRepositoryMock
	storage *PhotoStorageMock
	store   *memoryStore
	photos  []*photo.Photo
}

func schemaOf(version int64) func(context.Context) (int64, error) {
	return func(context.Context) (int64, error) { return version, nil }
}

func treesOf(owners ...uuid.UUID) *TreeRepositoryMock {
	return &TreeRepositoryMock{FindByOwnerFunc: func(_ context.Context, ownerID uuid.UUID) ([]*tree.Tree, error) {
		if slices.Contains(owners, ownerID) {
			return []*tree.Tree{fixtures.TreeBuilder{OwnerID: &ownerID}.Build()}, nil
		}
		return nil, nil
	}}
}

func newBackupRun(status *backup.Status) *backupRun {
	content := []byte("original")
	size := int64(len(content))
	missing := uuid.New()
	r := &backupRun{store: &memoryStore{files: map[string][]byte{}}, backups: backupsOf(fixtures.BackupBuilder{Status: status}.Build(), nil)}
	for _, id := range []uuid.UUID{uuid.New(), uuid.New(), missing} {
		r.photos = append(r.photos, fixtures.PhotoBuilder{ID: &id, File: &photo.File{Format: photo.JPEG, Width: 10, Height: 10, Bytes: size}}.Build())
	}
	r.storage = &PhotoStorageMock{GetFunc: func(_ context.Context, id uuid.UUID, _ photo.Size) (io.ReadCloser, error) {
		if id == missing {
			return nil, photo.ErrNotFound
		}
		return io.NopCloser(bytes.NewReader(content)), nil
	}}
	r.deps = app.RunBackupDeps{
		Users: &UserRepositoryMock{FindByIDFunc: func(context.Context, uuid.UUID) (*user.User, error) {
			return fixtures.UserBuilder{Reminders: new(fixtures.MustReminders("bonsai-pau", "09:00", "ca"))}.Build(), nil
		}},
		Photos: &PhotoRepositoryMock{FindByOwnerFunc: func(context.Context, uuid.UUID) ([]*photo.Photo, error) { return r.photos, nil }},
		Tables: &ExportReaderMock{SchemaFunc: schemaOf(5), TablesFunc: func(context.Context, uuid.UUID) (map[string][]json.RawMessage, error) {
			return map[string][]json.RawMessage{"trees": {}}, nil
		}},
		Storage: r.storage, Backups: r.backups, Box: fakeBox(), Stores: storesOf(r.store),
	}
	return r
}

func TestRunBackup_Handle(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, time.December, 24, 23, 30, 0, 0, time.UTC)
	requested := &backup.Status{RequestedAt: at}
	cmd := app.RunBackupCmd{OwnerID: careOwnerID, At: at}

	t.Run(`Given a requested copy with a photo already copied, one missing in the app and 31 data files,
	when Handle method is called,
	then it uploads only the other photo and the data of the local day, and keeps the 30 newest data files`, func(t *testing.T) {
		t.Parallel()
		r := newBackupRun(requested)
		r.store.files["bonsai-keeper/photos/"+r.photos[0].ID().String()+".jpg"] = []byte("original")
		r.store.files["bonsai-keeper/data/notes.txt"] = []byte("mine")
		for day := range 31 {
			r.store.files[fmt.Sprintf("bonsai-keeper/data/2026-10-%02d.json", day+1)] = nil
		}

		events, err := app.NewRunBackup(&r.deps, tracer()).Handle(t.Context(), cmd)

		require.NoError(t, err)
		require.Empty(t, events)
		data := "bonsai-keeper/data/2026-12-25.json"
		require.Equal(t, []string{"bonsai-keeper/photos/" + r.photos[1].ID().String() + ".jpg", data}, r.store.puts)
		require.Contains(t, string(r.store.files[data]), "bonsai-keeper-export")
		require.Contains(t, string(r.store.files[data]), `"schema": 5`)
		require.NotContains(t, r.store.files, "bonsai-keeper/data/2026-10-02.json")
		require.Contains(t, r.store.files, "bonsai-keeper/data/2026-10-03.json")
		require.Contains(t, r.store.files, "bonsai-keeper/data/notes.txt")
		require.Len(t, r.backups.SaveStatusCalls(), 2)
		status := r.backups.SaveStatusCalls()[1].B.Status()
		require.Equal(t, backup.Copied{Photos: 2, Missing: 1, Bytes: 16 + int64(len(r.store.files[data]))}, status.Copied)
		require.False(t, status.SucceededAt.IsZero())
	})

	failures := []struct {
		name     string
		change   func(r *backupRun)
		expected string
	}{
		{name: "a storage that denies", change: func(r *backupRun) { r.store.putErr = backup.ErrDenied }, expected: "denied"},
		{name: "a list that fails", change: func(r *backupRun) { r.store.listErr = backup.ErrUnreachable }, expected: "unreachable"},
		{name: "a photo that cannot be read", expected: "internal", change: func(r *backupRun) {
			r.storage.GetFunc = func(context.Context, uuid.UUID, photo.Size) (io.ReadCloser, error) { return nil, errTest }
		}},
		{name: "a secret that cannot be opened", expected: "secret", change: func(r *backupRun) {
			r.deps.Box = &SecretBoxMock{OpenFunc: func(uuid.UUID, []byte) (backup.Secret, error) { return backup.Secret{}, backup.ErrSecretUnusable }}
		}},
	}
	for _, tt := range failures {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it records the failure and returns the event`, func(t *testing.T) {
			t.Parallel()
			r := newBackupRun(requested)
			tt.change(r)

			events, err := app.NewRunBackup(&r.deps, tracer()).Handle(t.Context(), cmd)

			require.NoError(t, err)
			require.Len(t, events, 1)
			failed, ok := events[0].(app.BackupFailed)
			require.True(t, ok)
			require.True(t, failed.First)
			require.Equal(t, tt.expected, failed.Reason)
			require.Equal(t, "bonsai-pau", failed.Topic)
			require.NotContains(t, r.store.puts, "bonsai-keeper/data/2026-12-25.json")
			require.Equal(t, tt.expected, string(r.backups.SaveStatusCalls()[1].B.Status().Reason))
		})
	}

	t.Run(`Given the app stopping in the middle of a copy,
	when Handle method is called,
	then the copy is requested again and it is not a failure`, func(t *testing.T) {
		t.Parallel()
		r := newBackupRun(requested)
		ctx, cancel := context.WithCancel(t.Context())
		r.store.onPut, r.store.putErr = cancel, context.Canceled

		events, err := app.NewRunBackup(&r.deps, tracer()).Handle(ctx, cmd)

		require.ErrorIs(t, err, context.Canceled)
		require.Empty(t, events)
		status := r.backups.SaveStatusCalls()[1].B.Status()
		require.False(t, status.RequestedAt.IsZero())
		require.True(t, status.StartedAt.IsZero())
		require.True(t, status.FailedSince.IsZero())
	})

	t.Run(`Given a copy that is not due, an invalid command and a failing read,
	when Handle method is called,
	then nothing is copied`, func(t *testing.T) {
		t.Parallel()
		r := newBackupRun(&backup.Status{SucceededAt: at})
		handler := app.NewRunBackup(&r.deps, tracer())
		events, err := handler.Handle(t.Context(), cmd)
		require.NoError(t, err)
		require.Empty(t, events)
		_, err = handler.Handle(t.Context(), otherCmd{})
		require.IsType(t, cqs.InvalidCommandError{}, err)
		r.backups.FindByOwnerFunc = func(context.Context, uuid.UUID) (*backup.Backup, error) { return nil, errTest }
		_, err = handler.Handle(t.Context(), cmd)
		require.ErrorIs(t, err, errTest)
		require.Empty(t, r.backups.SaveStatusCalls())
		require.Empty(t, r.store.puts)
	})
}

func TestBackupRequestsAndQueries(t *testing.T) {
	t.Parallel()
	users := &UserRepositoryMock{FindByIDFunc: func(context.Context, uuid.UUID) (*user.User, error) { return fixtures.UserBuilder{}.Build(), nil }}
	t.Run(`Given stored settings,
	when they are requested and deleted,
	then the repository is called for the owner`, func(t *testing.T) {
		t.Parallel()
		backups := backupsOf(nil, nil)
		request, remove := app.NewRequestBackup(backups, tracer()), app.NewDeleteBackup(backups, tracer())
		_, err := request.Handle(t.Context(), app.RequestBackupCmd{OwnerID: careOwnerID, At: now})
		require.NoError(t, err)
		_, err = remove.Handle(t.Context(), app.DeleteBackupCmd{OwnerID: careOwnerID})
		require.NoError(t, err)
		require.Equal(t, careOwnerID, backups.RequestCalls()[0].OwnerID)
		require.Equal(t, careOwnerID, backups.DeleteCalls()[0].OwnerID)
		_, err = request.Handle(t.Context(), otherCmd{})
		require.IsType(t, cqs.InvalidCommandError{}, err)
		_, err = remove.Handle(t.Context(), otherCmd{})
		require.IsType(t, cqs.InvalidCommandError{}, err)
	})

	t.Run(`Given no settings,
	when they are read,
	then the defaults are returned`, func(t *testing.T) {
		t.Parallel()
		result, err := app.NewFindBackup(users, treesOf(), backupsOf(nil, backup.ErrNotFound), recoveriesOf(nil, false), tracer()).
			Handle(t.Context(), app.FindBackupQuery{OwnerID: careOwnerID})
		require.NoError(t, err)
		require.Equal(t, app.BackupView{Region: "us-east-1", Folder: "bonsai-keeper", Frequency: "monthly", RunAt: "03:00", NoTrees: true}, result)
	})

	t.Run(`Given stored settings with a copy,
	when they are read,
	then the moments are in the timezone of the owner`, func(t *testing.T) {
		t.Parallel()
		stored := fixtures.BackupBuilder{Status: &backup.Status{SucceededAt: now, Copied: backup.Copied{Photos: 4, Bytes: 9}}}.Build()
		result, err := app.NewFindBackup(users, treesOf(careOwnerID), backupsOf(stored, nil), recoveriesOf(nil, false), tracer()).
			Handle(t.Context(), app.FindBackupQuery{OwnerID: careOwnerID})
		require.NoError(t, err)
		view, ok := result.(app.BackupView)
		require.True(t, ok)
		require.True(t, view.Saved)
		require.Equal(t, "2026-12-01 11:00", view.SucceededAt.Format("2006-01-02 15:04"))
		require.Equal(t, "2026-12-08 03:00", view.NextAt.Format("2006-01-02 15:04"))
		require.Equal(t, 4, view.Photos)
	})

	t.Run(`Given a due copy, another one that is not and another one of an owner without trees,
	when the due ones are listed,
	then only the first is returned`, func(t *testing.T) {
		t.Parallel()
		due, later, empty := uuid.New(), uuid.New(), uuid.New()
		backups := &BackupRepositoryMock{FindCandidatesFunc: func(context.Context) ([]*backup.Backup, error) {
			return []*backup.Backup{
				fixtures.BackupBuilder{OwnerID: &due, Status: &backup.Status{RequestedAt: now}}.Build(),
				fixtures.BackupBuilder{OwnerID: &empty, Status: &backup.Status{RequestedAt: now}}.Build(),
				fixtures.BackupBuilder{OwnerID: &later, Status: &backup.Status{SucceededAt: now}}.Build(),
			}, nil
		}}
		result, err := app.NewFindDueBackups(users, treesOf(due, later), backups, tracer()).Handle(t.Context(), app.FindDueBackupsQuery{Now: now})
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{due}, result)
	})
}
