package app

import (
	"context"
	"errors"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/backup"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const BackupFailedEventName = "backup_failed"

type BackupFailed struct {
	event.BasicEvent
	OwnerID uuid.UUID
	Topic   string
	Locale  string
	Reason  string
	Detail  string
	First   bool
}

type BackupInput struct {
	Endpoint  string
	Region    string
	Bucket    string
	Folder    string
	AccessKey string
	Secret    backup.Secret
}

type BackupPlace struct {
	Endpoint string
	Bucket   string
}

type backupWriter struct {
	backups BackupRepository
	box     SecretBox
	own     BackupPlace
}

func (w *backupWriter) destination(in *BackupInput) (backup.Destination, error) {
	d, err := backup.NewDestination(&backup.Destination{
		Endpoint: in.Endpoint, Region: in.Region, Bucket: in.Bucket, Folder: in.Folder, AccessKey: in.AccessKey,
	})
	if err != nil {
		return backup.Destination{}, err
	}
	if d.SamePlace(w.own.Endpoint, w.own.Bucket) {
		return backup.Destination{}, backup.ErrSamePlace
	}
	return d, nil
}

type SaveBackupCmd struct {
	OwnerID   uuid.UUID
	Input     BackupInput
	Frequency string
	RunAt     string
	At        time.Time
}

const SaveBackupCmdName = "save_backup"

func (SaveBackupCmd) Name() string {
	return SaveBackupCmdName
}

type SaveBackup struct {
	writer backupWriter
	tracer trace.Tracer
}

func (h *SaveBackup) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := h.tracer.Start(ctx, "SaveBackup")
	defer span.End()
	co, ok := cmd.(SaveBackupCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(SaveBackupCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("user.id", co.OwnerID.String()), attribute.String("backup.frequency", co.Frequency))
	if err := h.save(ctx, &co); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "backup settings saved")
	return nil, nil
}

func (h *SaveBackup) save(ctx context.Context, co *SaveBackupCmd) error {
	destination, err := h.writer.destination(&co.Input)
	if err != nil {
		return err
	}
	frequency, err := backup.ParseFrequency(co.Frequency)
	if err != nil {
		return err
	}
	runAt, err := user.ParseReminderTime(co.RunAt)
	if err != nil {
		return err
	}
	settings := &backup.Settings{Destination: destination, Frequency: frequency, RunAt: runAt}
	if !co.Input.Secret.IsZero() {
		if settings.SealedSecret, err = h.writer.box.Seal(co.OwnerID, co.Input.Secret); err != nil {
			return err
		}
	}
	found, err := h.writer.backups.FindByOwner(ctx, co.OwnerID)
	switch {
	case errors.Is(err, backup.ErrNotFound):
		if found, err = backup.New(co.OwnerID, settings, co.At); err != nil {
			return err
		}
	case err != nil:
		return err
	default:
		found.Update(settings, co.At)
	}
	return h.writer.backups.Save(ctx, found)
}

func NewSaveBackup(backups BackupRepository, box SecretBox, own BackupPlace, tracer trace.Tracer) *SaveBackup {
	return &SaveBackup{writer: backupWriter{backups: backups, box: box, own: own}, tracer: tracer}
}
