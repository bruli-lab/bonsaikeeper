package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/alert"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

type ReminderFailureRepository struct {
	pool   *pgxpool.Pool
	tracer trace.Tracer
}

func NewReminderFailureRepository(pool *pgxpool.Pool, tracer trace.Tracer) *ReminderFailureRepository {
	return &ReminderFailureRepository{pool: pool, tracer: tracer}
}

func (r *ReminderFailureRepository) Record(ctx context.Context, ownerID uuid.UUID, topic string, reason alert.FailureReason, at time.Time) error {
	ctx, span := r.tracer.Start(ctx, "ReminderFailureRepository.Record", trace.WithAttributes(attribute.String("user.id", ownerID.String())))
	defer span.End()
	_, err := r.pool.Exec(ctx, `INSERT INTO reminder_failures AS f (owner_id, topic, reason, failed_since) VALUES ($1, $2, $3, $4)
		ON CONFLICT (owner_id) DO UPDATE SET topic = excluded.topic, reason = excluded.reason,
			failed_since = CASE WHEN f.topic = excluded.topic THEN f.failed_since ELSE excluded.failed_since END`,
		ownerID, topic, string(reason), at)
	if err != nil {
		return recordError(span, fmt.Errorf("failed to record the reminder failure: %w", err))
	}
	span.SetStatus(codes.Ok, "reminder failure recorded")
	return nil
}

func (r *ReminderFailureRepository) Clear(ctx context.Context, ownerID uuid.UUID) error {
	ctx, span := r.tracer.Start(ctx, "ReminderFailureRepository.Clear", trace.WithAttributes(attribute.String("user.id", ownerID.String())))
	defer span.End()
	if _, err := r.pool.Exec(ctx, "DELETE FROM reminder_failures WHERE owner_id = $1", ownerID); err != nil {
		return recordError(span, fmt.Errorf("failed to clear the reminder failure: %w", err))
	}
	span.SetStatus(codes.Ok, "reminder failure cleared")
	return nil
}
