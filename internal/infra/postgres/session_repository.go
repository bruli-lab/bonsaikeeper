package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/session"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

type SessionRepository struct {
	pool   *pgxpool.Pool
	tracer trace.Tracer
}

func NewSessionRepository(pool *pgxpool.Pool, tracer trace.Tracer) *SessionRepository {
	return &SessionRepository{pool: pool, tracer: tracer}
}

func (r *SessionRepository) Add(ctx context.Context, s *session.Session) error {
	ctx, span := r.tracer.Start(ctx, "SessionRepository.Add", trace.WithAttributes(attribute.String("user.id", s.UserID().String())))
	defer span.End()
	_, err := r.pool.Exec(ctx,
		"INSERT INTO user_sessions (token_hash, user_id, created_at, expires_at) VALUES ($1, $2, $3, $4)",
		s.TokenHash(), s.UserID(), s.CreatedAt(), s.ExpiresAt(),
	)
	if err != nil {
		return recordError(span, fmt.Errorf("failed to insert session: %w", err))
	}
	span.SetStatus(codes.Ok, "session added")
	return nil
}

func (r *SessionRepository) FindByTokenHash(ctx context.Context, tokenHash string) (*session.Session, error) {
	ctx, span := r.tracer.Start(ctx, "SessionRepository.FindByTokenHash")
	defer span.End()
	var (
		userID               uuid.UUID
		createdAt, expiresAt time.Time
	)
	err := r.pool.QueryRow(ctx,
		"SELECT user_id, created_at, expires_at FROM user_sessions WHERE token_hash = $1", tokenHash,
	).Scan(&userID, &createdAt, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, session.ErrNotFound
	}
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to read session: %w", err))
	}
	span.SetStatus(codes.Ok, "session found")
	return session.Restore(tokenHash, userID, createdAt, expiresAt), nil
}

func (r *SessionRepository) Delete(ctx context.Context, tokenHash string) error {
	ctx, span := r.tracer.Start(ctx, "SessionRepository.Delete")
	defer span.End()
	if _, err := r.pool.Exec(ctx, "DELETE FROM user_sessions WHERE token_hash = $1", tokenHash); err != nil {
		return recordError(span, fmt.Errorf("failed to delete session: %w", err))
	}
	span.SetStatus(codes.Ok, "session deleted")
	return nil
}

func (r *SessionRepository) DeleteOthers(ctx context.Context, userID uuid.UUID, keepTokenHash string) error {
	ctx, span := r.tracer.Start(ctx, "SessionRepository.DeleteOthers", trace.WithAttributes(attribute.String("user.id", userID.String())))
	defer span.End()
	tag, err := r.pool.Exec(ctx, "DELETE FROM user_sessions WHERE user_id = $1 AND token_hash <> $2", userID, keepTokenHash)
	if err != nil {
		return recordError(span, fmt.Errorf("failed to delete sessions: %w", err))
	}
	span.SetAttributes(attribute.Int64("sessions.deleted", tag.RowsAffected()))
	span.SetStatus(codes.Ok, "other sessions deleted")
	return nil
}

func (r *SessionRepository) DeleteExpired(ctx context.Context, now time.Time) error {
	ctx, span := r.tracer.Start(ctx, "SessionRepository.DeleteExpired")
	defer span.End()
	tag, err := r.pool.Exec(ctx, "DELETE FROM user_sessions WHERE expires_at <= $1", now)
	if err != nil {
		return recordError(span, fmt.Errorf("failed to delete expired sessions: %w", err))
	}
	span.SetAttributes(attribute.Int64("sessions.deleted", tag.RowsAffected()))
	span.SetStatus(codes.Ok, "expired sessions deleted")
	return nil
}
