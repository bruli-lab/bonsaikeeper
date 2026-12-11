package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

type DiagnosisSuggestionRepository struct {
	pool   *pgxpool.Pool
	tracer trace.Tracer
}

func NewDiagnosisSuggestionRepository(pool *pgxpool.Pool, tracer trace.Tracer) *DiagnosisSuggestionRepository {
	return &DiagnosisSuggestionRepository{pool: pool, tracer: tracer}
}

type storedCandidate struct {
	ProblemID  uuid.UUID `json:"problem_id"`
	Confidence string    `json:"confidence"`
	Reason     string    `json:"reason"`
	Check      string    `json:"check"`
}

func (r *DiagnosisSuggestionRepository) FindByCase(ctx context.Context, caseID uuid.UUID) (*health.Suggestion, error) {
	ctx, span := r.tracer.Start(ctx, "DiagnosisSuggestionRepository.FindByCase", trace.WithAttributes(attribute.String("case.id", caseID.String())))
	defer span.End()
	var (
		d   health.SuggestionData
		raw []byte
	)
	err := r.pool.QueryRow(ctx,
		"SELECT case_id, owner_id, fingerprint, model, candidates, dismissed, context, created_at FROM health_case_suggestions WHERE case_id = $1", caseID,
	).Scan(&d.CaseID, &d.OwnerID, &d.Fingerprint, &d.Model, &raw, &d.Dismissed, &d.Context, &d.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, health.ErrSuggestionNotFound
	}
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to find diagnosis suggestion: %w", err))
	}
	var stored []storedCandidate
	if err = json.Unmarshal(raw, &stored); err != nil {
		return nil, recordError(span, fmt.Errorf("failed to decode diagnosis suggestion: %w", err))
	}
	for _, c := range stored {
		d.Candidates = append(d.Candidates, health.Candidate{
			ProblemID: c.ProblemID, Confidence: health.Confidence(c.Confidence), Reason: c.Reason, Check: c.Check,
		})
	}
	span.SetStatus(codes.Ok, "diagnosis suggestion found")
	return health.RestoreSuggestion(&d), nil
}

func (r *DiagnosisSuggestionRepository) Save(ctx context.Context, s *health.Suggestion) error {
	ctx, span := r.tracer.Start(ctx, "DiagnosisSuggestionRepository.Save", trace.WithAttributes(attribute.String("case.id", s.CaseID().String())))
	defer span.End()
	d := s.Data()
	stored := make([]storedCandidate, 0, len(d.Candidates))
	for _, c := range d.Candidates {
		stored = append(stored, storedCandidate{ProblemID: c.ProblemID, Confidence: c.Confidence.String(), Reason: c.Reason, Check: c.Check})
	}
	raw, err := json.Marshal(stored)
	if err != nil {
		return recordError(span, fmt.Errorf("failed to encode diagnosis suggestion: %w", err))
	}
	err = pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO health_case_suggestions (case_id, owner_id, fingerprint, model, candidates, dismissed, context, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (case_id) DO UPDATE SET fingerprint = EXCLUDED.fingerprint, model = EXCLUDED.model, candidates = EXCLUDED.candidates,
dismissed = EXCLUDED.dismissed, context = EXCLUDED.context, created_at = EXCLUDED.created_at`,
			d.CaseID, d.OwnerID, d.Fingerprint, d.Model, raw, dismissedIDs(d.Dismissed), d.Context, d.CreatedAt); err != nil {
			return fmt.Errorf("failed to save diagnosis suggestion: %w", err)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO diagnosis_requests (owner_id, case_id, created_at) VALUES ($1, $2, $3)",
			d.OwnerID, d.CaseID, d.CreatedAt); err != nil {
			return fmt.Errorf("failed to record diagnosis request: %w", err)
		}
		return nil
	})
	if err != nil {
		return recordError(span, err)
	}
	span.SetStatus(codes.Ok, "diagnosis suggestion saved")
	return nil
}

func (r *DiagnosisSuggestionRepository) CountSince(ctx context.Context, ownerID uuid.UUID, since time.Time) (int, error) {
	ctx, span := r.tracer.Start(ctx, "DiagnosisSuggestionRepository.CountSince", trace.WithAttributes(attribute.String("user.id", ownerID.String())))
	defer span.End()
	var count int
	if err := r.pool.QueryRow(ctx, "SELECT count(*) FROM diagnosis_requests WHERE owner_id = $1 AND created_at >= $2", ownerID, since).Scan(&count); err != nil {
		return 0, recordError(span, fmt.Errorf("failed to count diagnosis requests: %w", err))
	}
	span.SetStatus(codes.Ok, "diagnosis requests counted")
	return count, nil
}

func (r *DiagnosisSuggestionRepository) SaveDismissed(ctx context.Context, s *health.Suggestion) error {
	ctx, span := r.tracer.Start(ctx, "DiagnosisSuggestionRepository.SaveDismissed", trace.WithAttributes(attribute.String("case.id", s.CaseID().String())))
	defer span.End()
	tag, err := r.pool.Exec(ctx, "UPDATE health_case_suggestions SET dismissed = $2 WHERE case_id = $1", s.CaseID(), dismissedIDs(s.Dismissed()))
	if err != nil {
		return recordError(span, fmt.Errorf("failed to save dismissed candidates: %w", err))
	}
	if tag.RowsAffected() == 0 {
		return recordError(span, health.ErrSuggestionNotFound)
	}
	span.SetStatus(codes.Ok, "dismissed candidates saved")
	return nil
}

func dismissedIDs(ids []uuid.UUID) []uuid.UUID {
	if ids == nil {
		return []uuid.UUID{}
	}
	return ids
}
