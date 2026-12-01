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

const scheduleSelect = `SELECT s.id, s.owner_id, s.product_id, s.method, s.dose, s.notes, s.repeat_unit, s.repeat_every,
	s.start_on, s.next_on, s.postponed_to, s.paused, s.created_at, s.updated_at,
	ARRAY(SELECT sp.species_id FROM care_schedule_species sp WHERE sp.schedule_id = s.id ORDER BY sp.species_id)
	FROM care_schedules s`

type ScheduleRepository struct {
	pool   *pgxpool.Pool
	tracer trace.Tracer
}

func NewScheduleRepository(pool *pgxpool.Pool, tracer trace.Tracer) *ScheduleRepository {
	return &ScheduleRepository{pool: pool, tracer: tracer}
}

func (r *ScheduleRepository) FindByID(ctx context.Context, id uuid.UUID) (*care.Schedule, error) {
	ctx, span := r.tracer.Start(ctx, "ScheduleRepository.FindByID", trace.WithAttributes(attribute.String("schedule.id", id.String())))
	defer span.End()
	s, err := scanSchedule(r.pool.QueryRow(ctx, scheduleSelect+" WHERE s.id = $1", id))
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "schedule found")
	return s, nil
}

func (r *ScheduleRepository) FindByOwner(ctx context.Context, ownerID uuid.UUID) ([]*care.Schedule, error) {
	ctx, span := r.tracer.Start(ctx, "ScheduleRepository.FindByOwner", trace.WithAttributes(attribute.String("user.id", ownerID.String())))
	defer span.End()
	rows, err := r.pool.Query(ctx, scheduleSelect+" WHERE s.owner_id = $1 ORDER BY COALESCE(s.postponed_to, s.next_on), s.id", ownerID)
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list schedules: %w", err))
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*care.Schedule, error) { return scanSchedule(row) })
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("schedules.count", len(found)))
	span.SetStatus(codes.Ok, "schedules listed")
	return found, nil
}

func (r *ScheduleRepository) Add(ctx context.Context, s *care.Schedule) error {
	ctx, span := r.tracer.Start(ctx, "ScheduleRepository.Add", trace.WithAttributes(attribute.String("schedule.id", s.ID().String())))
	defer span.End()
	p, rep := s.Plan(), s.Repeat()
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO care_schedules (id, owner_id, product_id, method, dose, notes, repeat_unit, repeat_every, start_on, next_on, postponed_to,
			paused, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
			s.ID(), s.OwnerID(), p.ProductID, p.Method.String(), p.Dose.String(), p.Notes.String(), rep.Unit().String(), rep.Every(),
			s.StartOn().Time(), s.NextOn().Time(), careDateArg(s.PostponedTo()), s.Paused(), s.CreatedAt(), s.UpdatedAt(),
		)
		if err != nil {
			return err
		}
		return insertScheduleSpecies(ctx, tx, s)
	})
	if err != nil {
		return recordError(span, scheduleWriteError(err))
	}
	span.SetStatus(codes.Ok, "schedule added")
	return nil
}

func (r *ScheduleRepository) Update(ctx context.Context, s *care.Schedule) error {
	ctx, span := r.tracer.Start(ctx, "ScheduleRepository.Update", trace.WithAttributes(attribute.String("schedule.id", s.ID().String())))
	defer span.End()
	if err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error { return updateSchedule(ctx, tx, s) }); err != nil {
		return recordError(span, scheduleWriteError(err))
	}
	span.SetStatus(codes.Ok, "schedule updated")
	return nil
}

func (r *ScheduleRepository) Delete(ctx context.Context, id uuid.UUID) error {
	ctx, span := r.tracer.Start(ctx, "ScheduleRepository.Delete", trace.WithAttributes(attribute.String("schedule.id", id.String())))
	defer span.End()
	tag, err := r.pool.Exec(ctx, "DELETE FROM care_schedules WHERE id = $1", id)
	if err != nil {
		return recordError(span, fmt.Errorf("failed to delete schedule: %w", err))
	}
	if tag.RowsAffected() == 0 {
		return recordError(span, care.ErrScheduleNotFound)
	}
	span.SetStatus(codes.Ok, "schedule deleted")
	return nil
}

func (r *ScheduleRepository) Complete(ctx context.Context, s *care.Schedule, a *care.Application, finished bool) error {
	ctx, span := r.tracer.Start(ctx, "ScheduleRepository.Complete", trace.WithAttributes(
		attribute.String("schedule.id", s.ID().String()), attribute.String("application.id", a.ID().String()), attribute.Bool("schedule.finished", finished),
	))
	defer span.End()
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if err := insertApplication(ctx, tx, a); err != nil {
			return applicationWriteError(err)
		}
		if !finished {
			return updateSchedule(ctx, tx, s)
		}
		tag, err := tx.Exec(ctx, "DELETE FROM care_schedules WHERE id = $1", s.ID())
		if err == nil && tag.RowsAffected() == 0 {
			return care.ErrScheduleNotFound
		}
		return err
	})
	if err != nil {
		return recordError(span, scheduleWriteError(err))
	}
	span.SetStatus(codes.Ok, "schedule completed")
	return nil
}

func updateSchedule(ctx context.Context, tx pgx.Tx, s *care.Schedule) error {
	p, rep := s.Plan(), s.Repeat()
	tag, err := tx.Exec(ctx,
		`UPDATE care_schedules SET product_id = $2, method = $3, dose = $4, notes = $5, repeat_unit = $6, repeat_every = $7, start_on = $8,
		next_on = $9, postponed_to = $10, paused = $11, updated_at = $12 WHERE id = $1`,
		s.ID(), p.ProductID, p.Method.String(), p.Dose.String(), p.Notes.String(), rep.Unit().String(), rep.Every(),
		s.StartOn().Time(), s.NextOn().Time(), careDateArg(s.PostponedTo()), s.Paused(), s.UpdatedAt(),
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return care.ErrScheduleNotFound
	}
	if _, err = tx.Exec(ctx, "DELETE FROM care_schedule_species WHERE schedule_id = $1", s.ID()); err != nil {
		return err
	}
	return insertScheduleSpecies(ctx, tx, s)
}

func insertScheduleSpecies(ctx context.Context, tx pgx.Tx, s *care.Schedule) error {
	_, err := tx.Exec(ctx, "INSERT INTO care_schedule_species (schedule_id, species_id) SELECT $1, unnest($2::uuid[])", s.ID(), s.SpeciesIDs())
	return err
}

func scheduleWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
		switch pgErr.ConstraintName {
		case "care_schedules_product_id_fkey":
			return care.ErrInvalidProduct
		case "care_schedule_species_species_id_fkey":
			return care.ErrInvalidSpecies
		}
	}
	if errors.Is(err, care.ErrScheduleNotFound) || errors.Is(err, care.ErrInvalidProduct) || errors.Is(err, care.ErrInvalidSpecies) ||
		errors.Is(err, care.ErrNoTrees) {
		return err
	}
	return fmt.Errorf("failed to write schedule: %w", err)
}

func scanSchedule(row pgx.Row) (*care.Schedule, error) {
	var (
		data                      care.ScheduleData
		method, dose, notes, unit string
		every                     int
		startOn, nextOn           time.Time
		postponedTo               *time.Time
		createdAt, updatedAt      time.Time
	)
	err := row.Scan(&data.ID, &data.OwnerID, &data.Plan.ProductID, &method, &dose, &notes, &unit, &every,
		&startOn, &nextOn, &postponedTo, &data.Paused, &createdAt, &updatedAt, &data.SpeciesIDs)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, care.ErrScheduleNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read schedule: %w", err)
	}
	invalid := func(err error) error { return fmt.Errorf("invalid stored schedule %s: %w", data.ID, err) }
	if data.Plan.Method, err = care.ParseMethod(method); err != nil {
		return nil, invalid(err)
	}
	if data.Plan.Dose, err = care.ParseDose(dose); err != nil {
		return nil, invalid(err)
	}
	if data.Plan.Notes, err = care.ParseNotes(notes); err != nil {
		return nil, invalid(err)
	}
	if data.Repeat, err = care.NewRepeat(unit, every); err != nil {
		return nil, invalid(err)
	}
	data.StartOn, data.NextOn = care.DateOf(startOn), care.DateOf(nextOn)
	if postponedTo != nil {
		data.PostponedTo = care.DateOf(*postponedTo)
	}
	data.CreatedAt, data.UpdatedAt = createdAt, updatedAt
	return care.RestoreSchedule(&data), nil
}
