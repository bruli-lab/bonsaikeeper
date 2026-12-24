package app

import (
	"context"
	"errors"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/backup"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const FindBackupQueryName = "find_backup"

type FindBackupQuery struct {
	OwnerID uuid.UUID
}

func (FindBackupQuery) Name() string {
	return FindBackupQueryName
}

type BackupView struct {
	Saved       bool
	Endpoint    string
	Region      string
	Bucket      string
	Folder      string
	AccessKey   string
	Frequency   string
	RunAt       string
	Requested   bool
	StartedAt   time.Time
	SucceededAt time.Time
	FailedSince time.Time
	Reason      string
	NextAt      time.Time
	Photos      int
	Missing     int
	Bytes       int64
}

type FindBackup struct {
	users   UserRepository
	backups BackupRepository
	tracer  trace.Tracer
}

func (h *FindBackup) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := h.tracer.Start(ctx, "FindBackup")
	defer span.End()
	q, ok := query.(FindBackupQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(FindBackupQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("user.id", q.OwnerID.String()))
	found, err := h.backups.FindByOwner(ctx, q.OwnerID)
	if errors.Is(err, backup.ErrNotFound) {
		span.SetStatus(codes.Ok, "no backup settings")
		return BackupView{Region: backup.DefaultRegion, Folder: backup.DefaultFolder, Frequency: backup.Monthly.String(), RunAt: backup.DefaultTime}, nil
	}
	if err != nil {
		return nil, recordError(span, err)
	}
	owner, err := h.users.FindByID(ctx, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "backup settings found")
	return backupViewOf(found, owner.Timezone().Location()), nil
}

func backupViewOf(b *backup.Backup, loc *time.Location) BackupView {
	settings, status := b.Settings(), b.Status()
	local := func(at time.Time) time.Time {
		if at.IsZero() {
			return at
		}
		return at.In(loc)
	}
	return BackupView{
		Saved: true, Endpoint: settings.Destination.Endpoint, Region: settings.Destination.Region, Bucket: settings.Destination.Bucket,
		Folder: settings.Destination.Folder, AccessKey: settings.Destination.AccessKey, Frequency: settings.Frequency.String(), RunAt: settings.RunAt.String(),
		Requested: !status.RequestedAt.IsZero(), StartedAt: local(status.StartedAt), SucceededAt: local(status.SucceededAt), FailedSince: local(status.FailedSince),
		Reason: string(status.Reason), NextAt: b.NextAt(loc), Photos: status.Copied.Photos, Missing: status.Copied.Missing, Bytes: status.Copied.Bytes,
	}
}

func NewFindBackup(users UserRepository, backups BackupRepository, tracer trace.Tracer) *FindBackup {
	return &FindBackup{users: users, backups: backups, tracer: tracer}
}
