package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/backup"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

const (
	previousOwner = "90000000-0000-4000-8000-000000000001"
	copyDay       = "2026-12-24"
	copyFile      = "bonsai-keeper/data/" + copyDay + ".json"
)

func recoveriesOf(stored *backup.Recovery, empty bool) *RecoveryRepositoryMock {
	return &RecoveryRepositoryMock{
		FindByOwnerFunc: func(context.Context, uuid.UUID) (*backup.Recovery, error) {
			if stored == nil {
				return nil, backup.ErrRecoveryNotFound
			}
			data := stored.Data()
			return backup.RestoreRecovery(&data), nil
		},
		EmptyFunc: func(context.Context, uuid.UUID) (bool, error) { return empty, nil },
		SaveFunc: func(_ context.Context, r *backup.Recovery) error {
			data := r.Data()
			stored = backup.RestoreRecovery(&data)
			return nil
		},
		LoadFunc: func(context.Context, *backup.Recovery, map[string][]json.RawMessage) error { return nil },
	}
}

func copyDocument(format string, version, schema int) []byte {
	return fmt.Appendf(nil, `{"format": %q, "version": %d, "schema": %d, "tables": {"users": [{"id": %q}],
		"trees": [{"owner_id": %q}, {"owner_id": %q}], "photos": [{}], "care_applications": [], "tree_works": [{}, {}, {}]}}`,
		format, version, schema, previousOwner, previousOwner, previousOwner)
}

type recoveryRun struct {
	deps       app.RunRecoveryDeps
	recoveries *RecoveryRepositoryMock
	storage    *PhotoStorageMock
	store      *memoryStore
	photos     []*photo.Photo
}

func newRecoveryRun(stored *backup.Recovery) *recoveryRun {
	r := &recoveryRun{
		recoveries: recoveriesOf(stored, true),
		store:      &memoryStore{files: map[string][]byte{copyFile: copyDocument("bonsai-keeper-export", 1, 5)}},
	}
	for range 4 {
		r.photos = append(r.photos, fixtures.PhotoBuilder{ID: new(uuid.New()), File: &photo.File{Format: photo.JPEG, Width: 10, Height: 10, Bytes: 8}}.Build())
	}
	r.store.files["bonsai-keeper/photos/"+r.photos[1].ID().String()+".jpg"] = []byte("original")
	r.store.files["bonsai-keeper/photos/"+r.photos[2].ID().String()+".jpg"] = []byte("broken")
	r.storage = &PhotoStorageMock{
		GetFunc: func(_ context.Context, id uuid.UUID, _ photo.Size) (io.ReadCloser, error) {
			if id == r.photos[0].ID() {
				return io.NopCloser(bytes.NewReader(nil)), nil
			}
			return nil, photo.ErrNotFound
		},
		PutFunc:    func(context.Context, uuid.UUID, photo.Size, string, []byte) error { return nil },
		DeleteFunc: func(context.Context, uuid.UUID) error { return nil },
	}
	r.deps = app.RunRecoveryDeps{
		RecoveryDeps: app.RecoveryDeps{
			Users: usersWithRole(user.RoleAdmin, nil), Backups: backupsOf(fixtures.BackupBuilder{}.Build(), nil), Recoveries: r.recoveries,
			Tables: &ExportReaderMock{SchemaFunc: schemaOf(5)}, Box: fakeBox(), Stores: storesOf(r.store),
		},
		Photos:  &PhotoRepositoryMock{FindByOwnerFunc: func(context.Context, uuid.UUID) ([]*photo.Photo, error) { return r.photos, nil }},
		Storage: r.storage,
		Images: &ImageProcessorMock{ProcessFunc: func(_ context.Context, data []byte) (*app.ProcessedImage, error) {
			switch string(data) {
			case "broken":
				return nil, photo.ErrInvalidImage
			case "demanding":
				return nil, photo.ErrTooDemanding
			}
			return &app.ProcessedImage{File: photo.File{Format: photo.JPEG, Width: 10, Height: 10, Bytes: 8}}, nil
		}},
	}
	return r
}

func requestedRecovery(change func(r *backup.Recovery)) *backup.Recovery {
	r, err := backup.NewRecovery(careOwnerID, copyDay, now)
	if err != nil {
		panic(err)
	}
	if change != nil {
		change(r)
	}
	return r
}

func TestRunRecovery_Handle(t *testing.T) {
	t.Parallel()
	cmd := app.RunRecoveryCmd{OwnerID: careOwnerID, At: now}
	last := func(r *recoveryRun) backup.RecoveryData {
		calls := r.recoveries.SaveCalls()
		return calls[len(calls)-1].R.Data()
	}

	t.Run(`Given a photo already in the app, one in the copy, a broken one and one that is not in the copy,
	when Handle method is called,
	then the data is loaded for the new user and only the second photo is stored`, func(t *testing.T) {
		t.Parallel()
		r := newRecoveryRun(requestedRecovery(nil))

		events, err := app.NewRunRecovery(&r.deps, tracer()).Handle(t.Context(), cmd)

		require.NoError(t, err)
		require.Empty(t, events)
		require.Len(t, r.recoveries.LoadCalls(), 1)
		tables := r.recoveries.LoadCalls()[0].Tables
		require.JSONEq(t, `{"owner_id": "`+careOwnerID.String()+`"}`, string(tables["trees"][1]))
		require.Len(t, r.storage.PutCalls(), 3)
		require.Equal(t, r.photos[1].ID(), r.storage.PutCalls()[0].ID)
		require.Equal(t, photo.Thumb, r.storage.PutCalls()[2].Size)
		done := last(r)
		require.False(t, done.FinishedAt.IsZero())
		require.Equal(t, backup.Recovered{Photos: 2, Missing: 2, Total: 1}, done.Recovered)
	})

	t.Run(`Given a photo of the copy that needs too much memory,
	when Handle method is called,
	then it counts as missing and the recovery finishes`, func(t *testing.T) {
		t.Parallel()
		r := newRecoveryRun(requestedRecovery(nil))
		r.store.files["bonsai-keeper/photos/"+r.photos[2].ID().String()+".jpg"] = []byte("demanding")

		_, err := app.NewRunRecovery(&r.deps, tracer()).Handle(t.Context(), cmd)

		require.NoError(t, err)
		done := last(r)
		require.False(t, done.FinishedAt.IsZero())
		require.Equal(t, backup.Recovered{Photos: 2, Missing: 2, Total: 1}, done.Recovered)
	})

	t.Run(`Given a recovery with the data already in,
	when Handle method is called,
	then only the photos go on`, func(t *testing.T) {
		t.Parallel()
		r := newRecoveryRun(requestedRecovery(func(r *backup.Recovery) { r.Load(4, now) }))
		_, err := app.NewRunRecovery(&r.deps, tracer()).Handle(t.Context(), cmd)
		require.NoError(t, err)
		require.Empty(t, r.recoveries.LoadCalls())
		require.False(t, last(r).FinishedAt.IsZero())
	})

	failures := []struct {
		name     string
		change   func(r *recoveryRun)
		loaded   bool
		expected backup.Reason
	}{
		{name: "no settings", expected: backup.NoSettings, change: func(r *recoveryRun) { r.deps.Backups = backupsOf(nil, backup.ErrNotFound) }},
		{name: "a copy that is not there", expected: backup.CopyNotFound, change: func(r *recoveryRun) { delete(r.store.files, copyFile) }},
		{name: "something else in the file", expected: backup.InvalidCopy, change: func(r *recoveryRun) { r.store.files[copyFile] = []byte("<html>") }},
		{name: "another document", expected: backup.InvalidCopy, change: func(r *recoveryRun) { r.store.files[copyFile] = copyDocument("other", 1, 5) }},
		{name: "a newer format", expected: backup.NewerCopy, change: func(r *recoveryRun) { r.store.files[copyFile] = copyDocument("bonsai-keeper-export", 2, 5) }},
		{name: "a newer database", expected: backup.NewerCopy, change: func(r *recoveryRun) { r.store.files[copyFile] = copyDocument("bonsai-keeper-export", 1, 6) }},
		{name: "an app with data", expected: backup.NotEmpty, change: func(r *recoveryRun) {
			r.recoveries.LoadFunc = func(context.Context, *backup.Recovery, map[string][]json.RawMessage) error { return backup.ErrNotEmpty }
		}},
		{name: "a storage of the app that fails", loaded: true, expected: backup.Internal, change: func(r *recoveryRun) {
			r.storage.PutFunc = func(context.Context, uuid.UUID, photo.Size, string, []byte) error { return errTest }
		}},
	}
	for _, tt := range failures {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns an error and keeps the reason`, func(t *testing.T) {
			t.Parallel()
			r := newRecoveryRun(requestedRecovery(nil))
			tt.change(r)
			_, err := app.NewRunRecovery(&r.deps, tracer()).Handle(t.Context(), cmd)
			require.Error(t, err)
			require.Equal(t, tt.expected, last(r).Reason)
			require.Equal(t, tt.loaded, !last(r).LoadedAt.IsZero())
			require.True(t, last(r).FinishedAt.IsZero())
		})
	}

	t.Run(`Given the app stopping while the photos are stored,
	when Handle method is called,
	then it is requested again and it is not a failure`, func(t *testing.T) {
		t.Parallel()
		r := newRecoveryRun(requestedRecovery(nil))
		ctx, cancel := context.WithCancel(t.Context())
		r.storage.PutFunc = func(ctx context.Context, _ uuid.UUID, _ photo.Size, _ string, _ []byte) error {
			cancel()
			return ctx.Err()
		}
		_, err := app.NewRunRecovery(&r.deps, tracer()).Handle(ctx, cmd)
		require.ErrorIs(t, err, context.Canceled)
		require.False(t, last(r).RequestedAt.IsZero())
		require.True(t, last(r).FailedSince.IsZero())
		require.False(t, last(r).LoadedAt.IsZero())
	})

	t.Run(`Given a finished recovery, none at all and an invalid command,
	when Handle method is called,
	then nothing is recovered`, func(t *testing.T) {
		t.Parallel()
		r := newRecoveryRun(requestedRecovery(func(r *backup.Recovery) { r.Finish(now) }))
		_, err := app.NewRunRecovery(&r.deps, tracer()).Handle(t.Context(), cmd)
		require.NoError(t, err)
		require.Empty(t, r.recoveries.SaveCalls())
		_, err = app.NewRunRecovery(&r.deps, tracer()).Handle(t.Context(), otherCmd{})
		require.IsType(t, cqs.InvalidCommandError{}, err)
		none := newRecoveryRun(nil)
		_, err = app.NewRunRecovery(&none.deps, tracer()).Handle(t.Context(), cmd)
		require.ErrorIs(t, err, backup.ErrRecoveryNotFound)
	})
}

func TestRequestRecovery_Handle(t *testing.T) {
	t.Parallel()
	failedWithPhotos := requestedRecovery(func(r *backup.Recovery) { r.Load(4, now); r.Fail(backup.Denied, now) })
	tests := []struct {
		name        string
		cmd         cqs.Command
		role        user.Role
		notEmpty    bool
		stored      *backup.Recovery
		expectedErr error
		loaded      bool
	}{
		{name: "an invalid command", cmd: otherCmd{}, role: user.RoleAdmin, expectedErr: cqs.InvalidCommandError{}},
		{name: "a member", role: user.RoleMember, expectedErr: user.ErrForbidden},
		{name: "an app with data", role: user.RoleAdmin, notEmpty: true, expectedErr: backup.ErrNotEmpty},
		{name: "an invalid copy", cmd: app.RequestRecoveryCmd{OwnerID: careOwnerID, Copy: "x", At: now}, role: user.RoleAdmin, expectedErr: backup.ErrCopyNotFound},
		{name: "an empty app", role: user.RoleAdmin},
		{name: "a recovery that failed with the photos", role: user.RoleAdmin, notEmpty: true, stored: failedWithPhotos, loaded: true},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then the recovery is requested or it returns the expected error`, func(t *testing.T) {
			t.Parallel()
			recoveries := recoveriesOf(tt.stored, !tt.notEmpty)
			cmd := tt.cmd
			if cmd == nil {
				cmd = app.RequestRecoveryCmd{OwnerID: careOwnerID, Copy: copyDay, At: now}
			}
			_, err := app.NewRequestRecovery(usersWithRole(tt.role, nil), recoveries, tracer()).Handle(t.Context(), cmd)
			requireError(t, tt.expectedErr, err)
			if tt.expectedErr != nil {
				require.Empty(t, recoveries.SaveCalls())
				return
			}
			saved := recoveries.SaveCalls()[0].R
			require.True(t, saved.Due(now))
			require.Equal(t, tt.loaded, saved.Loaded())
		})
	}
}

func TestRecoveryQueries(t *testing.T) {
	t.Parallel()
	t.Run(`Given a folder with copies and other files,
	when they are listed and one is read,
	then only the copies are listed, the newest first, and it says what the copy has`, func(t *testing.T) {
		t.Parallel()
		r := newRecoveryRun(nil)
		r.store.files["bonsai-keeper/data/2026-12-25.json"] = []byte("{}")
		r.store.files["bonsai-keeper/data/notes.json"] = nil
		copies, err := app.NewListCopies(&r.deps.RecoveryDeps, tracer()).Handle(t.Context(), app.ListCopiesQuery{OwnerID: careOwnerID})
		require.NoError(t, err)
		require.Equal(t, app.CopiesView{Possible: true, Copies: []app.CopyView{
			{Day: "2026-12-25", Bytes: 2}, {Day: copyDay, Bytes: int64(len(r.store.files[copyFile]))},
		}}, copies)
		found, err := app.NewFindCopy(&r.deps.RecoveryDeps, tracer()).Handle(t.Context(), app.FindCopyQuery{OwnerID: careOwnerID, Copy: copyDay})
		require.NoError(t, err)
		require.Equal(t, app.CopyContentView{Possible: true, Day: copyDay, Trees: 2, Photos: 1, Works: 3}, found)
		require.Empty(t, r.recoveries.SaveCalls())
	})

	t.Run(`Given an app with data and a member,
	when the copies are listed and read,
	then the first can only look at them and the second gets an error without opening the storage`, func(t *testing.T) {
		t.Parallel()
		r := newRecoveryRun(nil)
		r.recoveries.EmptyFunc = func(context.Context, uuid.UUID) (bool, error) { return false, nil }
		copies, err := app.NewListCopies(&r.deps.RecoveryDeps, tracer()).Handle(t.Context(), app.ListCopiesQuery{OwnerID: careOwnerID})
		require.NoError(t, err)
		require.Equal(t, app.CopiesView{Copies: []app.CopyView{{Day: copyDay, Bytes: int64(len(r.store.files[copyFile]))}}}, copies)
		found, err := app.NewFindCopy(&r.deps.RecoveryDeps, tracer()).Handle(t.Context(), app.FindCopyQuery{OwnerID: careOwnerID, Copy: copyDay})
		require.NoError(t, err)
		require.Equal(t, app.CopyContentView{Day: copyDay, Trees: 2, Photos: 1, Works: 3}, found)
		r.deps.Users = usersWithRole(user.RoleMember, nil)
		r.deps.Stores = &BackupStoresMock{}
		_, err = app.NewFindCopy(&r.deps.RecoveryDeps, tracer()).Handle(t.Context(), app.FindCopyQuery{OwnerID: careOwnerID, Copy: copyDay})
		require.ErrorIs(t, err, user.ErrForbidden)
		_, err = app.NewFindCopy(&r.deps.RecoveryDeps, tracer()).Handle(t.Context(), app.FindCopyQuery{OwnerID: careOwnerID, Copy: "../x"})
		require.ErrorIs(t, err, backup.ErrCopyNotFound)
	})

	t.Run(`Given a running recovery and one that has just failed,
	when the state and the due ones are read,
	then the profile knows the progress and nothing is due`, func(t *testing.T) {
		t.Parallel()
		running := requestedRecovery(func(r *backup.Recovery) { r.Start(now); r.Load(4, now); r.Progress(1, 1) })
		recoveries := recoveriesOf(running, false)
		view, err := app.NewFindBackup(usersWithRole(user.RoleAdmin, nil), treesOf(careOwnerID), backupsOf(nil, backup.ErrNotFound), recoveries, tracer()).
			Handle(t.Context(), app.FindBackupQuery{OwnerID: careOwnerID})
		require.NoError(t, err)
		require.Equal(t, app.RecoveryView{Copy: copyDay, StartedAt: now, Loaded: true, Photos: 1, Missing: 1, Total: 4}, view.(app.BackupView).Recovery)
		recoveries.FindUnfinishedFunc = func(context.Context) ([]*backup.Recovery, error) { return []*backup.Recovery{running}, nil }
		due := app.NewFindDueRecoveries(recoveries, tracer())
		found, err := due.Handle(t.Context(), app.FindDueRecoveriesQuery{Now: now})
		require.NoError(t, err)
		require.Empty(t, found)
		found, err = due.Handle(t.Context(), app.FindDueRecoveriesQuery{Now: now.Add(time.Hour)})
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{careOwnerID}, found)
	})
}
