package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/backup"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	RunBackupCmdName  = "run_backup"
	BackupsKept       = 30
	backupSaveTimeout = 5 * time.Second
)

type RunBackupCmd struct {
	OwnerID uuid.UUID
	At      time.Time
}

func (RunBackupCmd) Name() string {
	return RunBackupCmdName
}

type RunBackupDeps struct {
	Users   UserRepository
	Photos  PhotoRepository
	Storage PhotoStorage
	Tables  ExportReader
	Backups BackupRepository
	Box     SecretBox
	Stores  BackupStores
}

type RunBackup struct {
	deps   RunBackupDeps
	tracer trace.Tracer
}

func (h *RunBackup) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := h.tracer.Start(ctx, "RunBackup")
	defer span.End()
	co, ok := cmd.(RunBackupCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(RunBackupCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("user.id", co.OwnerID.String()))
	b, err := h.deps.Backups.FindByOwner(ctx, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	owner, err := h.deps.Users.FindByID(ctx, co.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if !b.Due(co.At, owner.Timezone().Location()) {
		span.SetStatus(codes.Ok, "backup not due")
		return nil, nil
	}
	b.Start(co.At)
	if err = h.deps.Backups.SaveStatus(ctx, b); err != nil {
		return nil, recordError(span, err)
	}
	begun := time.Now()
	copied, copyErr := h.copy(ctx, b, owner, co.At)
	finishedAt := co.At.Add(time.Since(begun))
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), backupSaveTimeout)
	defer cancel()
	if ctx.Err() != nil {
		b.Interrupt(finishedAt)
		return nil, recordError(span, errors.Join(ctx.Err(), h.deps.Backups.SaveStatus(saveCtx, b)))
	}
	if copyErr == nil {
		b.Succeed(copied, finishedAt)
		if err = h.deps.Backups.SaveStatus(saveCtx, b); err != nil {
			return nil, recordError(span, err)
		}
		span.SetAttributes(attribute.Int("backup.photos", copied.Photos), attribute.Int("backup.missing", copied.Missing), attribute.Int64("backup.bytes", copied.Bytes))
		span.SetStatus(codes.Ok, "backup done")
		return nil, nil
	}
	_ = recordError(span, copyErr)
	reason := backup.ReasonOf(copyErr)
	first := b.Fail(reason, finishedAt)
	if err = h.deps.Backups.SaveStatus(saveCtx, b); err != nil {
		return nil, recordError(span, errors.Join(copyErr, err))
	}
	return []event.Event{BackupFailed{
		BasicEvent: event.NewBasicEvent(BackupFailedEventName, uuid.New(), co.OwnerID.String()),
		OwnerID:    co.OwnerID, Topic: owner.Reminders().Topic(), Locale: owner.Reminders().Locale(), Reason: string(reason), Detail: copyErr.Error(), First: first,
	}}, nil
}

func (h *RunBackup) copy(ctx context.Context, b *backup.Backup, owner *user.User, at time.Time) (backup.Copied, error) {
	settings := b.Settings()
	secret, err := h.deps.Box.Open(b.OwnerID(), settings.SealedSecret)
	if err != nil {
		return backup.Copied{}, err
	}
	store := h.deps.Stores.Open(&settings.Destination, secret)
	data, err := exportData(ctx, h.deps.Tables, b.OwnerID(), at)
	if err != nil {
		return backup.Copied{}, err
	}
	photos, err := h.deps.Photos.FindByOwner(ctx, b.OwnerID())
	if err != nil {
		return backup.Copied{}, err
	}
	copied, err := h.copyPhotos(ctx, store, settings.Destination.Folder+"/photos/", photos)
	if err != nil {
		return backup.Copied{}, err
	}
	folder := settings.Destination.Folder + "/data/"
	day := at.In(owner.Timezone().Location()).Format(time.DateOnly)
	if err := store.Put(ctx, folder+day+".json", "application/json", data); err != nil {
		return backup.Copied{}, err
	}
	copied.Bytes += int64(len(data))
	if err = deleteOldBackups(ctx, store, folder); err != nil {
		trace.SpanFromContext(ctx).RecordError(err)
	}
	return copied, nil
}

func (h *RunBackup) copyPhotos(ctx context.Context, store BackupStore, folder string, photos []*photo.Photo) (backup.Copied, error) {
	stored, err := store.List(ctx, folder)
	if err != nil {
		return backup.Copied{}, err
	}
	var copied backup.Copied
	for _, p := range photos {
		key := folder + p.ID().String() + "." + p.File().Format.Extension()
		size, found := stored[key]
		if !found || size != p.File().Bytes {
			size, err = h.copyPhoto(ctx, store, p, key)
			if errors.Is(err, photo.ErrNotFound) {
				copied.Missing++
				continue
			}
			if err != nil {
				return backup.Copied{}, err
			}
		}
		copied.Photos++
		copied.Bytes += size
	}
	return copied, nil
}

func (h *RunBackup) copyPhoto(ctx context.Context, store BackupStore, p *photo.Photo, key string) (int64, error) {
	reader, err := h.deps.Storage.Get(ctx, p.ID(), photo.Original)
	if err != nil {
		return 0, err
	}
	data, err := io.ReadAll(reader)
	if err = errors.Join(err, reader.Close()); err != nil {
		return 0, fmt.Errorf("failed to read the photo %s: %w", p.ID(), err)
	}
	return int64(len(data)), store.Put(ctx, key, p.ContentType(photo.Original), data)
}

func deleteOldBackups(ctx context.Context, store BackupStore, folder string) error {
	stored, err := store.List(ctx, folder)
	if err != nil {
		return err
	}
	keys := make([]string, 0, len(stored))
	for key := range stored {
		day, isData := strings.CutSuffix(strings.TrimPrefix(key, folder), ".json")
		if _, err := time.Parse(time.DateOnly, day); isData && err == nil {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	var errs []error
	for _, key := range keys[:max(0, len(keys)-BackupsKept)] {
		errs = append(errs, store.Delete(ctx, key))
	}
	return errors.Join(errs...)
}

func NewRunBackup(deps *RunBackupDeps, tracer trace.Tracer) *RunBackup {
	return &RunBackup{deps: *deps, tracer: tracer}
}
