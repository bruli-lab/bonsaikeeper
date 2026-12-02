package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const problemColumns = "id, owner_id, name_ca, name_en, kind, signs_ca, signs_en, advice_ca, advice_en, created_at, updated_at"

type ProblemRepository struct {
	pool   *pgxpool.Pool
	tracer trace.Tracer
}

func NewProblemRepository(pool *pgxpool.Pool, tracer trace.Tracer) *ProblemRepository {
	return &ProblemRepository{pool: pool, tracer: tracer}
}

func (r *ProblemRepository) FindVisible(ctx context.Context, userID uuid.UUID) ([]*health.Problem, error) {
	ctx, span := r.tracer.Start(ctx, "ProblemRepository.FindVisible", trace.WithAttributes(attribute.String("user.id", userID.String())))
	defer span.End()
	rows, err := r.pool.Query(ctx, "SELECT "+problemColumns+" FROM health_problems WHERE owner_id IS NULL OR owner_id = $1 ORDER BY name_ca", userID)
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list problems: %w", err))
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*health.Problem, error) { return scanProblem(row) })
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("problems.count", len(found)))
	span.SetStatus(codes.Ok, "problems listed")
	return found, nil
}

func (r *ProblemRepository) FindByID(ctx context.Context, id uuid.UUID) (*health.Problem, error) {
	ctx, span := r.tracer.Start(ctx, "ProblemRepository.FindByID", trace.WithAttributes(attribute.String("problem.id", id.String())))
	defer span.End()
	p, err := scanProblem(r.pool.QueryRow(ctx, "SELECT "+problemColumns+" FROM health_problems WHERE id = $1", id))
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "problem found")
	return p, nil
}

func (r *ProblemRepository) Add(ctx context.Context, p *health.Problem) error {
	ctx, span := r.tracer.Start(ctx, "ProblemRepository.Add", trace.WithAttributes(attribute.String("problem.id", p.ID().String())))
	defer span.End()
	d := p.Details()
	_, err := r.pool.Exec(ctx,
		"INSERT INTO health_problems ("+problemColumns+") VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)",
		p.ID(), nullableID(p.OwnerID()), d.Names.Catalan.String(), d.Names.English.String(), d.Kind.String(),
		d.Signs.Catalan.String(), d.Signs.English.String(), d.Advice.Catalan.String(), d.Advice.English.String(), p.CreatedAt(), p.UpdatedAt(),
	)
	if err != nil {
		return recordError(span, problemWriteError(err))
	}
	span.SetStatus(codes.Ok, "problem added")
	return nil
}

func (r *ProblemRepository) Update(ctx context.Context, p *health.Problem) error {
	ctx, span := r.tracer.Start(ctx, "ProblemRepository.Update", trace.WithAttributes(attribute.String("problem.id", p.ID().String())))
	defer span.End()
	d := p.Details()
	tag, err := r.pool.Exec(ctx,
		`UPDATE health_problems SET name_ca = $2, name_en = $3, kind = $4, signs_ca = $5, signs_en = $6, advice_ca = $7, advice_en = $8,
		updated_at = $9 WHERE id = $1`,
		p.ID(), d.Names.Catalan.String(), d.Names.English.String(), d.Kind.String(),
		d.Signs.Catalan.String(), d.Signs.English.String(), d.Advice.Catalan.String(), d.Advice.English.String(), p.UpdatedAt(),
	)
	if err != nil {
		return recordError(span, problemWriteError(err))
	}
	if tag.RowsAffected() == 0 {
		return recordError(span, health.ErrProblemNotFound)
	}
	span.SetStatus(codes.Ok, "problem updated")
	return nil
}

func (r *ProblemRepository) Delete(ctx context.Context, id uuid.UUID) error {
	ctx, span := r.tracer.Start(ctx, "ProblemRepository.Delete", trace.WithAttributes(attribute.String("problem.id", id.String())))
	defer span.End()
	tag, err := r.pool.Exec(ctx, "DELETE FROM health_problems WHERE id = $1", id)
	if err != nil {
		if isReferenced(err) {
			return recordError(span, health.ErrProblemInUse)
		}
		return recordError(span, fmt.Errorf("failed to delete problem: %w", err))
	}
	if tag.RowsAffected() == 0 {
		return recordError(span, health.ErrProblemNotFound)
	}
	span.SetStatus(codes.Ok, "problem deleted")
	return nil
}

func problemWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return health.ErrProblemNameInUse
	}
	return fmt.Errorf("failed to write problem: %w", err)
}

func scanProblem(row pgx.Row) (*health.Problem, error) {
	var (
		id                                                         uuid.UUID
		ownerID                                                    *uuid.UUID
		nameCa, nameEn, kind, signsCa, signsEn, adviceCa, adviceEn string
		createdAt, updatedAt                                       time.Time
	)
	err := row.Scan(&id, &ownerID, &nameCa, &nameEn, &kind, &signsCa, &signsEn, &adviceCa, &adviceEn, &createdAt, &updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, health.ErrProblemNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read problem: %w", err)
	}
	details, err := problemDetails(&[7]string{nameCa, nameEn, kind, signsCa, signsEn, adviceCa, adviceEn})
	if err != nil {
		return nil, fmt.Errorf("invalid stored problem %s: %w", id, err)
	}
	owner := uuid.Nil
	if ownerID != nil {
		owner = *ownerID
	}
	return health.RestoreProblem(id, owner, &details, createdAt, updatedAt), nil
}

func problemDetails(v *[7]string) (health.ProblemDetails, error) {
	var (
		d   health.ProblemDetails
		err error
	)
	if d.Names.Catalan, err = health.ParseName(v[0]); err != nil {
		return d, err
	}
	if d.Names.English, err = health.ParseName(v[1]); err != nil {
		return d, err
	}
	if d.Kind, err = health.ParseKind(v[2]); err != nil {
		return d, err
	}
	texts := []*health.Text{&d.Signs.Catalan, &d.Signs.English, &d.Advice.Catalan, &d.Advice.English}
	for i, t := range texts {
		if *t, err = health.ParseText(v[3+i], health.MaxSignsLength, health.ErrInvalidSigns); err != nil {
			return d, err
		}
	}
	return d, nil
}
