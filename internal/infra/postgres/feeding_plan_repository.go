package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	feedingPlanSelect = `SELECT f.id, f.owner_id, f.name, f.prep_day, f.start_on, f.bottle_ml, f.postponed_to, f.paused, f.reminded_at, f.created_at, f.updated_at
	FROM feeding_plans f`
	feedingBottleSelect = `SELECT b.plan_id, b.id, b.notes,
	ARRAY(SELECT p.product_id FROM feeding_bottle_products p WHERE p.bottle_id = b.id ORDER BY p.position),
	ARRAY(SELECT p.dose FROM feeding_bottle_products p WHERE p.bottle_id = b.id ORDER BY p.position),
	ARRAY(SELECT w.week FROM feeding_plan_weeks w WHERE w.bottle_id = b.id ORDER BY w.week)
	FROM feeding_bottles b WHERE b.plan_id = ANY($1) ORDER BY b.plan_id, b.position`
	feedingMarkSelect = `SELECT plan_id, year, week, state, application_id FROM feeding_plan_marks WHERE plan_id = ANY($1) ORDER BY plan_id, year, week`
)

type FeedingPlanRepository struct {
	pool   *pgxpool.Pool
	tracer trace.Tracer
}

func NewFeedingPlanRepository(pool *pgxpool.Pool, tracer trace.Tracer) *FeedingPlanRepository {
	return &FeedingPlanRepository{pool: pool, tracer: tracer}
}

func (r *FeedingPlanRepository) FindByID(ctx context.Context, id uuid.UUID) (*care.FeedingPlan, error) {
	ctx, span := r.tracer.Start(ctx, "FeedingPlanRepository.FindByID", trace.WithAttributes(attribute.String("plan.id", id.String())))
	defer span.End()
	plans, err := r.find(ctx, feedingPlanSelect+" WHERE f.id = $1", id)
	if err != nil {
		return nil, recordError(span, err)
	}
	if len(plans) == 0 {
		return nil, recordError(span, care.ErrPlanNotFound)
	}
	span.SetStatus(codes.Ok, "feeding plan found")
	return plans[0], nil
}

func (r *FeedingPlanRepository) FindByOwner(ctx context.Context, ownerID uuid.UUID) ([]*care.FeedingPlan, error) {
	ctx, span := r.tracer.Start(ctx, "FeedingPlanRepository.FindByOwner", trace.WithAttributes(attribute.String("user.id", ownerID.String())))
	defer span.End()
	plans, err := r.find(ctx, feedingPlanSelect+" WHERE f.owner_id = $1 ORDER BY f.name, f.created_at, f.id", ownerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("plans.count", len(plans)))
	span.SetStatus(codes.Ok, "feeding plans listed")
	return plans, nil
}

func (r *FeedingPlanRepository) FindReminderCandidates(ctx context.Context) ([]*care.FeedingPlan, error) {
	ctx, span := r.tracer.Start(ctx, "FeedingPlanRepository.FindReminderCandidates")
	defer span.End()
	plans, err := r.find(ctx, feedingPlanSelect+` JOIN users u ON u.id = f.owner_id
	WHERE u.ntfy_topic <> '' AND NOT f.paused ORDER BY f.created_at, f.id`)
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("plans.count", len(plans)))
	span.SetStatus(codes.Ok, "feeding plan reminder candidates listed")
	return plans, nil
}

func (r *FeedingPlanRepository) MarkReminded(ctx context.Context, id uuid.UUID, at time.Time) error {
	ctx, span := r.tracer.Start(ctx, "FeedingPlanRepository.MarkReminded", trace.WithAttributes(attribute.String("plan.id", id.String())))
	defer span.End()
	tag, err := r.pool.Exec(ctx, "UPDATE feeding_plans SET reminded_at = $2 WHERE id = $1", id, at)
	if err != nil {
		return recordError(span, fmt.Errorf("failed to mark the feeding plan reminder: %w", err))
	}
	if tag.RowsAffected() == 0 {
		return recordError(span, care.ErrPlanNotFound)
	}
	span.SetStatus(codes.Ok, "feeding plan reminder marked")
	return nil
}

func (r *FeedingPlanRepository) find(ctx context.Context, query string, args ...any) ([]*care.FeedingPlan, error) {
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list feeding plans: %w", err)
	}
	data, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*care.FeedingPlanData, error) { return scanFeedingPlan(row) })
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(data))
	byID := make(map[uuid.UUID]*care.FeedingPlanData, len(data))
	for _, d := range data {
		ids = append(ids, d.ID)
		byID[d.ID] = d
	}
	if err := r.loadBottles(ctx, ids, byID); err != nil {
		return nil, err
	}
	if err := r.loadMarks(ctx, ids, byID); err != nil {
		return nil, err
	}
	plans := make([]*care.FeedingPlan, 0, len(data))
	for _, d := range data {
		plans = append(plans, care.RestoreFeedingPlan(d))
	}
	return plans, nil
}

func (r *FeedingPlanRepository) loadBottles(ctx context.Context, ids []uuid.UUID, byID map[uuid.UUID]*care.FeedingPlanData) error {
	rows, err := r.pool.Query(ctx, feedingBottleSelect, ids)
	if err != nil {
		return fmt.Errorf("failed to list bottles: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			planID     uuid.UUID
			bottle     care.FeedingBottle
			notes      string
			productIDs []uuid.UUID
			doses      []string
			weeks      []int16
		)
		if err := rows.Scan(&planID, &bottle.ID, &notes, &productIDs, &doses, &weeks); err != nil {
			return fmt.Errorf("failed to read bottle: %w", err)
		}
		if bottle.Notes, err = care.ParseNotes(notes); err != nil {
			return fmt.Errorf("invalid stored bottle %s: %w", bottle.ID, err)
		}
		if bottle.Products, err = scanProducts(productIDs, doses); err != nil {
			return fmt.Errorf("invalid stored bottle %s: %w", bottle.ID, err)
		}
		for _, w := range weeks {
			bottle.Weeks = append(bottle.Weeks, int(w))
		}
		if d, found := byID[planID]; found {
			d.Bottles = append(d.Bottles, bottle)
		}
	}
	return rows.Err()
}

func (r *FeedingPlanRepository) loadMarks(ctx context.Context, ids []uuid.UUID, byID map[uuid.UUID]*care.FeedingPlanData) error {
	rows, err := r.pool.Query(ctx, feedingMarkSelect, ids)
	if err != nil {
		return fmt.Errorf("failed to list plan weeks: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			planID        uuid.UUID
			year, week    int16
			state         string
			applicationID *uuid.UUID
		)
		if err := rows.Scan(&planID, &year, &week, &state, &applicationID); err != nil {
			return fmt.Errorf("failed to read plan week: %w", err)
		}
		m := care.WeekMark{YearWeek: care.YearWeek{Year: int(year), Week: int(week)}, State: care.WeekState(state)}
		if applicationID != nil {
			m.ApplicationID = *applicationID
		}
		if d, found := byID[planID]; found {
			d.Marks = append(d.Marks, m)
		}
	}
	return rows.Err()
}

func (r *FeedingPlanRepository) Add(ctx context.Context, p *care.FeedingPlan) error {
	ctx, span := r.tracer.Start(ctx, "FeedingPlanRepository.Add", trace.WithAttributes(attribute.String("plan.id", p.ID().String())))
	defer span.End()
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO feeding_plans (id, owner_id, name, prep_day, start_on, bottle_ml, postponed_to, paused, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			p.ID(), p.OwnerID(), p.Name().String(), int16(p.PrepDay()), p.StartOn().Time(), p.Dosing().BottleMl(), careDateArg(p.PostponedTo()), p.Paused(),
			p.CreatedAt(), p.UpdatedAt(),
		)
		if err != nil {
			return err
		}
		return insertFeedingChildren(ctx, tx, p)
	})
	if err != nil {
		return recordError(span, feedingPlanWriteError(err))
	}
	span.SetStatus(codes.Ok, "feeding plan added")
	return nil
}

func (r *FeedingPlanRepository) Update(ctx context.Context, p *care.FeedingPlan) error {
	ctx, span := r.tracer.Start(ctx, "FeedingPlanRepository.Update", trace.WithAttributes(attribute.String("plan.id", p.ID().String())))
	defer span.End()
	if err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error { return updateFeedingPlan(ctx, tx, p) }); err != nil {
		return recordError(span, feedingPlanWriteError(err))
	}
	span.SetStatus(codes.Ok, "feeding plan updated")
	return nil
}

func (r *FeedingPlanRepository) Complete(ctx context.Context, p *care.FeedingPlan, a *care.Application) error {
	ctx, span := r.tracer.Start(ctx, "FeedingPlanRepository.Complete", trace.WithAttributes(
		attribute.String("plan.id", p.ID().String()), attribute.String("application.id", a.ID().String()),
	))
	defer span.End()
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if err := insertApplication(ctx, tx, a); err != nil {
			return applicationWriteError(err)
		}
		return updateFeedingPlan(ctx, tx, p)
	})
	if err != nil {
		return recordError(span, feedingPlanWriteError(err))
	}
	span.SetStatus(codes.Ok, "feeding plan week done")
	return nil
}

func (r *FeedingPlanRepository) Delete(ctx context.Context, id uuid.UUID) error {
	ctx, span := r.tracer.Start(ctx, "FeedingPlanRepository.Delete", trace.WithAttributes(attribute.String("plan.id", id.String())))
	defer span.End()
	tag, err := r.pool.Exec(ctx, "DELETE FROM feeding_plans WHERE id = $1", id)
	if err != nil {
		return recordError(span, fmt.Errorf("failed to delete feeding plan: %w", err))
	}
	if tag.RowsAffected() == 0 {
		return recordError(span, care.ErrPlanNotFound)
	}
	span.SetStatus(codes.Ok, "feeding plan deleted")
	return nil
}

func updateFeedingPlan(ctx context.Context, tx pgx.Tx, p *care.FeedingPlan) error {
	tag, err := tx.Exec(ctx,
		`UPDATE feeding_plans SET name = $2, prep_day = $3, bottle_ml = $4, postponed_to = $5, paused = $6, updated_at = $7 WHERE id = $1`,
		p.ID(), p.Name().String(), int16(p.PrepDay()), p.Dosing().BottleMl(), careDateArg(p.PostponedTo()), p.Paused(), p.UpdatedAt(),
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return care.ErrPlanNotFound
	}
	for _, table := range []string{"feeding_plan_marks", "feeding_plan_weeks", "feeding_bottles"} {
		if _, err := tx.Exec(ctx, "DELETE FROM "+table+" WHERE plan_id = $1", p.ID()); err != nil {
			return err
		}
	}
	return insertFeedingChildren(ctx, tx, p)
}

func insertFeedingChildren(ctx context.Context, tx pgx.Tx, p *care.FeedingPlan) error {
	for i, b := range p.Bottles() {
		if _, err := tx.Exec(ctx, "INSERT INTO feeding_bottles (id, plan_id, position, notes) VALUES ($1, $2, $3, $4)", b.ID, p.ID(), i, b.Notes.String()); err != nil {
			return err
		}
		if err := insertProducts(ctx, tx, "feeding_bottle_products", "bottle_id", b.ID, b.Products); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO feeding_plan_weeks (plan_id, week, bottle_id) SELECT $1, unnest($2::smallint[]), $3", p.ID(), b.Weeks, b.ID); err != nil {
			return err
		}
	}
	for _, m := range p.Marks() {
		if _, err := tx.Exec(ctx, "INSERT INTO feeding_plan_marks (plan_id, year, week, state, application_id) VALUES ($1, $2, $3, $4, $5)",
			p.ID(), m.Year, m.Week, string(m.State), nullableID(m.ApplicationID),
		); err != nil {
			return err
		}
	}
	return nil
}

var feedingPlanForeignKeys = map[string]error{
	"feeding_bottle_products_product_id_fkey":   care.ErrInvalidProduct,
	"care_application_products_product_id_fkey": care.ErrInvalidProduct,
	"care_application_species_species_id_fkey":  care.ErrInvalidSpecies,
	"care_application_trees_tree_id_fkey":       care.ErrNoTrees,
	"feeding_plan_marks_application_id_fkey":    care.ErrWeekNotPending,
}

func feedingPlanWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation && pgErr.ConstraintName == "feeding_bottle_products_unique" {
		return care.ErrDuplicateProduct
	}
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation && pgErr.ConstraintName == "feeding_plan_weeks_pkey" {
		return care.ErrWeekTaken
	}
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
		if known, found := feedingPlanForeignKeys[pgErr.ConstraintName]; found {
			return known
		}
	}
	if errors.Is(err, care.ErrPlanNotFound) || errors.Is(err, care.ErrInvalidProduct) || errors.Is(err, care.ErrInvalidSpecies) ||
		errors.Is(err, care.ErrNoTrees) || errors.Is(err, care.ErrDuplicateProduct) {
		return err
	}
	return fmt.Errorf("failed to write feeding plan: %w", err)
}

func scanFeedingPlan(row pgx.Row) (*care.FeedingPlanData, error) {
	var (
		data                 care.FeedingPlanData
		name                 string
		prepDay              int16
		startOn              time.Time
		bottleMl             float64
		postponedTo          *time.Time
		remindedAt           *time.Time
		createdAt, updatedAt time.Time
	)
	if err := row.Scan(&data.ID, &data.OwnerID, &name, &prepDay, &startOn, &bottleMl, &postponedTo, &data.Paused, &remindedAt, &createdAt, &updatedAt); err != nil {
		return nil, fmt.Errorf("failed to read feeding plan: %w", err)
	}
	var err error
	if data.Name, err = care.ParsePlanName(name); err != nil {
		return nil, fmt.Errorf("invalid stored feeding plan %s: %w", data.ID, err)
	}
	if data.Dosing, err = care.NewBottle(bottleMl); err != nil {
		return nil, fmt.Errorf("invalid stored feeding plan %s: %w", data.ID, err)
	}
	data.PrepDay, data.StartOn = time.Weekday(prepDay), care.DateOf(startOn)
	if postponedTo != nil {
		data.PostponedTo = care.DateOf(*postponedTo)
	}
	if remindedAt != nil {
		data.RemindedAt = *remindedAt
	}
	data.CreatedAt, data.UpdatedAt = createdAt, updatedAt
	return &data, nil
}
