package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/backup"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const selectBackups = `SELECT owner_id, endpoint, region, bucket, folder, access_key, sealed_secret, frequency, run_at, scheduled_from,
	requested_at, started_at, attempted_at, succeeded_at, failed_since, failure_reason, photos, missing, bytes FROM backups `

type BackupRepository struct {
	pool   *pgxpool.Pool
	tracer trace.Tracer
}

func NewBackupRepository(pool *pgxpool.Pool, tracer trace.Tracer) *BackupRepository {
	return &BackupRepository{pool: pool, tracer: tracer}
}

func (r *BackupRepository) FindByOwner(ctx context.Context, ownerID uuid.UUID) (*backup.Backup, error) {
	ctx, span := r.tracer.Start(ctx, "BackupRepository.FindByOwner", trace.WithAttributes(attribute.String("user.id", ownerID.String())))
	defer span.End()
	rows, err := r.pool.Query(ctx, selectBackups+"WHERE owner_id = $1", ownerID)
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to find the backup settings: %w", err))
	}
	found, err := pgx.CollectExactlyOneRow(rows, scanBackup)
	if errors.Is(err, pgx.ErrNoRows) {
		span.SetStatus(codes.Ok, "no backup settings")
		return nil, backup.ErrNotFound
	}
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to find the backup settings: %w", err))
	}
	span.SetStatus(codes.Ok, "backup settings found")
	return found, nil
}

func (r *BackupRepository) FindCandidates(ctx context.Context) ([]*backup.Backup, error) {
	ctx, span := r.tracer.Start(ctx, "BackupRepository.FindCandidates")
	defer span.End()
	rows, err := r.pool.Query(ctx, selectBackups+"WHERE frequency <> 'manual' OR requested_at IS NOT NULL OR started_at IS NOT NULL ORDER BY owner_id")
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list the backup settings: %w", err))
	}
	found, err := pgx.CollectRows(rows, scanBackup)
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list the backup settings: %w", err))
	}
	span.SetStatus(codes.Ok, "backup settings listed")
	return found, nil
}

func (r *BackupRepository) Save(ctx context.Context, b *backup.Backup) error {
	ctx, span := r.tracer.Start(ctx, "BackupRepository.Save", trace.WithAttributes(attribute.String("user.id", b.OwnerID().String())))
	defer span.End()
	s := b.Settings()
	d := s.Destination
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO backups (owner_id, endpoint, region, bucket, folder, access_key, sealed_secret, frequency, run_at, scheduled_from)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			ON CONFLICT (owner_id) DO UPDATE SET endpoint = excluded.endpoint, region = excluded.region, bucket = excluded.bucket, folder = excluded.folder,
				access_key = excluded.access_key, sealed_secret = excluded.sealed_secret, frequency = excluded.frequency, run_at = excluded.run_at,
				scheduled_from = excluded.scheduled_from, attempted_at = NULL`,
			b.OwnerID(), d.Endpoint, d.Region, d.Bucket, d.Folder, d.AccessKey, s.SealedSecret, s.Frequency.String(), s.RunAt.String(), b.ScheduledFrom())
		if err != nil || !b.Moved() {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE backups SET requested_at = NULL, started_at = NULL, succeeded_at = NULL, failed_since = NULL, failure_reason = '',
			photos = 0, missing = 0, bytes = 0 WHERE owner_id = $1`, b.OwnerID())
		return err
	})
	if err != nil {
		return recordError(span, fmt.Errorf("failed to save the backup settings: %w", err))
	}
	span.SetStatus(codes.Ok, "backup settings saved")
	return nil
}

func (r *BackupRepository) SaveStatus(ctx context.Context, b *backup.Backup) error {
	ctx, span := r.tracer.Start(ctx, "BackupRepository.SaveStatus", trace.WithAttributes(attribute.String("user.id", b.OwnerID().String())))
	defer span.End()
	s, d := b.Status(), b.Settings().Destination
	_, err := r.pool.Exec(ctx, `UPDATE backups SET requested_at = $5, started_at = $6, attempted_at = $7, succeeded_at = $8, failed_since = $9,
			failure_reason = $10, photos = $11, missing = $12, bytes = $13
		WHERE owner_id = $1 AND endpoint = $2 AND bucket = $3 AND folder = $4`,
		b.OwnerID(), d.Endpoint, d.Bucket, d.Folder, optionalTime(s.RequestedAt), optionalTime(s.StartedAt), optionalTime(s.AttemptedAt),
		optionalTime(s.SucceededAt), optionalTime(s.FailedSince), string(s.Reason), s.Copied.Photos, s.Copied.Missing, s.Copied.Bytes)
	if err != nil {
		return recordError(span, fmt.Errorf("failed to save the backup status: %w", err))
	}
	span.SetStatus(codes.Ok, "backup status saved")
	return nil
}

func (r *BackupRepository) Request(ctx context.Context, ownerID uuid.UUID, at time.Time) error {
	ctx, span := r.tracer.Start(ctx, "BackupRepository.Request", trace.WithAttributes(attribute.String("user.id", ownerID.String())))
	defer span.End()
	tag, err := r.pool.Exec(ctx, "UPDATE backups SET requested_at = CASE WHEN started_at IS NULL THEN $2 ELSE requested_at END WHERE owner_id = $1", ownerID, at)
	if err != nil {
		return recordError(span, fmt.Errorf("failed to request the backup: %w", err))
	}
	if tag.RowsAffected() == 0 {
		return recordError(span, backup.ErrNotFound)
	}
	span.SetStatus(codes.Ok, "backup requested")
	return nil
}

func (r *BackupRepository) Delete(ctx context.Context, ownerID uuid.UUID) error {
	ctx, span := r.tracer.Start(ctx, "BackupRepository.Delete", trace.WithAttributes(attribute.String("user.id", ownerID.String())))
	defer span.End()
	if _, err := r.pool.Exec(ctx, "DELETE FROM backups WHERE owner_id = $1", ownerID); err != nil {
		return recordError(span, fmt.Errorf("failed to delete the backup settings: %w", err))
	}
	span.SetStatus(codes.Ok, "backup settings deleted")
	return nil
}

func scanBackup(row pgx.CollectableRow) (*backup.Backup, error) {
	var (
		data                                               backup.Data
		runAt                                              string
		requested, started, attempted, succeeded, failedAt *time.Time
	)
	s, st := &data.Settings, &data.Status
	d := &s.Destination
	err := row.Scan(&data.OwnerID, &d.Endpoint, &d.Region, &d.Bucket, &d.Folder, &d.AccessKey, &s.SealedSecret, &s.Frequency, &runAt, &data.ScheduledFrom,
		&requested, &started, &attempted, &succeeded, &failedAt, &st.Reason, &st.Copied.Photos, &st.Copied.Missing, &st.Copied.Bytes)
	if err != nil {
		return nil, err
	}
	if s.RunAt, err = user.ParseReminderTime(runAt); err != nil {
		return nil, err
	}
	st.RequestedAt, st.StartedAt, st.AttemptedAt = timeOf(requested), timeOf(started), timeOf(attempted)
	st.SucceededAt, st.FailedSince = timeOf(succeeded), timeOf(failedAt)
	return backup.Restore(&data), nil
}

func optionalTime(at time.Time) *time.Time {
	if at.IsZero() {
		return nil
	}
	return &at
}

func timeOf(at *time.Time) time.Time {
	if at == nil {
		return time.Time{}
	}
	return *at
}
