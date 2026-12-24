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

const scheduleSelect = `SELECT s.id, s.owner_id, s.method, s.notes, s.dosing_water_litres, s.dosing_mix_ml, s.repeat_unit, s.repeat_every,
	s.repeat_weekdays, s.repeat_month_by, s.repeat_ends_on, s.repeat_count, s.repeat_season_end, s.start_on, s.next_on, s.postponed_to, s.paused,
	s.postponements, s.reminded_at, s.created_at, s.updated_at,
	ARRAY(SELECT sp.species_id FROM care_schedule_species sp WHERE sp.schedule_id = s.id ORDER BY sp.species_id),
	ARRAY(SELECT p.product_id FROM care_schedule_products p WHERE p.schedule_id = s.id ORDER BY p.position),
	ARRAY(SELECT p.dose FROM care_schedule_products p WHERE p.schedule_id = s.id ORDER BY p.position),
	s.case_id, ARRAY(SELECT t.tree_id FROM care_schedule_trees t WHERE t.schedule_id = s.id ORDER BY t.tree_id)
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
			`INSERT INTO care_schedules (id, owner_id, method, notes, repeat_unit, repeat_every, repeat_weekdays,
			repeat_month_by, repeat_ends_on, repeat_count, start_on, next_on, postponed_to, paused, created_at, updated_at, dosing_water_litres, dosing_mix_ml,
			repeat_season_end, case_id, postponements)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21)`,
			s.ID(), s.OwnerID(), p.Method.String(), p.Notes.String(), rep.Unit().String(), rep.Every(),
			repeatWeekdaysArg(&rep, s.StartOn()), rep.MonthBy().String(), careDateArg(rep.EndsOn()), repeatCountArg(&rep),
			s.StartOn().Time(), s.NextOn().Time(), careDateArg(s.PostponedTo()), s.Paused(), s.CreatedAt(), s.UpdatedAt(),
			dosingWaterArg(p.Dosing), dosingMixArg(p.Dosing), rep.SeasonEnd().String(), nullableID(s.CaseID()), s.Postponements(),
		)
		if err != nil {
			return err
		}
		if err := insertProducts(ctx, tx, "care_schedule_products", "schedule_id", s.ID(), p.Products); err != nil {
			return err
		}
		return insertScheduleTargets(ctx, tx, s)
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
		return moveSchedule(ctx, tx, s, finished)
	})
	if err != nil {
		return recordError(span, scheduleWriteError(err))
	}
	span.SetStatus(codes.Ok, "schedule completed")
	return nil
}

func moveSchedule(ctx context.Context, tx pgx.Tx, s *care.Schedule, finished bool) error {
	if !finished {
		return updateSchedule(ctx, tx, s)
	}
	tag, err := tx.Exec(ctx, "DELETE FROM care_schedules WHERE id = $1", s.ID())
	if err == nil && tag.RowsAffected() == 0 {
		return care.ErrScheduleNotFound
	}
	return err
}

func (r *ScheduleRepository) FindReminderCandidates(ctx context.Context, now time.Time) ([]*care.Schedule, error) {
	ctx, span := r.tracer.Start(ctx, "ScheduleRepository.FindReminderCandidates")
	defer span.End()
	rows, err := r.pool.Query(ctx, scheduleSelect+` JOIN users u ON u.id = s.owner_id
		WHERE u.ntfy_topic <> '' AND NOT s.paused AND COALESCE(s.postponed_to, s.next_on) <= ($1::timestamptz AT TIME ZONE u.timezone)::date
		ORDER BY COALESCE(s.postponed_to, s.next_on), s.id`, now)
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list reminder candidates: %w", err))
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*care.Schedule, error) { return scanSchedule(row) })
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("schedules.count", len(found)))
	span.SetStatus(codes.Ok, "reminder candidates listed")
	return found, nil
}

func (r *ScheduleRepository) MarkReminded(ctx context.Context, id uuid.UUID, at time.Time) error {
	ctx, span := r.tracer.Start(ctx, "ScheduleRepository.MarkReminded", trace.WithAttributes(attribute.String("schedule.id", id.String())))
	defer span.End()
	tag, err := r.pool.Exec(ctx, "UPDATE care_schedules SET reminded_at = $2 WHERE id = $1", id, at)
	if err != nil {
		return recordError(span, fmt.Errorf("failed to mark the reminder: %w", err))
	}
	if tag.RowsAffected() == 0 {
		return recordError(span, care.ErrScheduleNotFound)
	}
	span.SetStatus(codes.Ok, "reminder marked")
	return nil
}

func updateSchedule(ctx context.Context, tx pgx.Tx, s *care.Schedule) error {
	p, rep := s.Plan(), s.Repeat()
	tag, err := tx.Exec(ctx,
		`UPDATE care_schedules SET method = $2, notes = $3, repeat_unit = $4, repeat_every = $5, repeat_weekdays = $6,
		repeat_month_by = $7, repeat_ends_on = $8, repeat_count = $9, start_on = $10, next_on = $11, postponed_to = $12, paused = $13,
		updated_at = $14, dosing_water_litres = $15, dosing_mix_ml = $16, repeat_season_end = $17, postponements = $18 WHERE id = $1`,
		s.ID(), p.Method.String(), p.Notes.String(), rep.Unit().String(), rep.Every(),
		repeatWeekdaysArg(&rep, s.StartOn()), rep.MonthBy().String(), careDateArg(rep.EndsOn()), repeatCountArg(&rep),
		s.StartOn().Time(), s.NextOn().Time(), careDateArg(s.PostponedTo()), s.Paused(), s.UpdatedAt(), dosingWaterArg(p.Dosing), dosingMixArg(p.Dosing),
		rep.SeasonEnd().String(), s.Postponements(),
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return care.ErrScheduleNotFound
	}
	if _, err = tx.Exec(ctx, "DELETE FROM care_schedule_products WHERE schedule_id = $1", s.ID()); err != nil {
		return err
	}
	if err := insertProducts(ctx, tx, "care_schedule_products", "schedule_id", s.ID(), p.Products); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "DELETE FROM care_schedule_species WHERE schedule_id = $1", s.ID()); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "DELETE FROM care_schedule_trees WHERE schedule_id = $1", s.ID()); err != nil {
		return err
	}
	return insertScheduleTargets(ctx, tx, s)
}

func insertScheduleTargets(ctx context.Context, tx pgx.Tx, s *care.Schedule) error {
	if _, err := tx.Exec(ctx, "INSERT INTO care_schedule_species (schedule_id, species_id) SELECT $1, unnest($2::uuid[])", s.ID(), s.SpeciesIDs()); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "INSERT INTO care_schedule_trees (schedule_id, tree_id) SELECT $1, unnest($2::uuid[])", s.ID(), s.TreeIDs())
	return err
}

var scheduleForeignKeys = map[string]error{
	"care_schedule_products_product_id_fkey":    care.ErrInvalidProduct,
	"care_application_products_product_id_fkey": care.ErrInvalidProduct,
	"care_schedule_species_species_id_fkey":     care.ErrInvalidSpecies,
	"care_schedule_trees_tree_id_fkey":          care.ErrInvalidTrees,
	"care_schedules_case_id_fkey":               care.ErrInvalidCase,
	"care_applications_case_id_fkey":            care.ErrInvalidCase,
}

func scheduleWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation && pgErr.ConstraintName == "care_schedule_products_unique" {
		return care.ErrDuplicateProduct
	}
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
		if known, found := scheduleForeignKeys[pgErr.ConstraintName]; found {
			return known
		}
	}
	if errors.Is(err, care.ErrScheduleNotFound) || errors.Is(err, care.ErrInvalidProduct) || errors.Is(err, care.ErrInvalidSpecies) ||
		errors.Is(err, care.ErrNoTrees) || errors.Is(err, care.ErrInvalidTrees) || errors.Is(err, care.ErrInvalidCase) {
		return err
	}
	return fmt.Errorf("failed to write schedule: %w", err)
}

func scanSchedule(row pgx.Row) (*care.Schedule, error) {
	var (
		data                 care.ScheduleData
		method, notes, unit  string
		productIDs           []uuid.UUID
		doses                []string
		water, mix           *float64
		monthBy, seasonEnd   string
		every                int
		weekdays             int16
		count                *int
		startOn, nextOn      time.Time
		postponedTo, endsOn  *time.Time
		remindedAt           *time.Time
		caseID               *uuid.UUID
		createdAt, updatedAt time.Time
	)
	err := row.Scan(&data.ID, &data.OwnerID, &method, &notes, &water, &mix, &unit, &every, &weekdays, &monthBy, &endsOn, &count, &seasonEnd, &startOn, &nextOn,
		&postponedTo, &data.Paused, &data.Postponements, &remindedAt, &createdAt, &updatedAt, &data.SpeciesIDs, &productIDs, &doses, &caseID, &data.TreeIDs)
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
	if data.Plan.Dosing, err = scanDosing(water, mix); err != nil {
		return nil, invalid(err)
	}
	if data.Plan.Products, err = scanProducts(productIDs, doses); err != nil {
		return nil, invalid(err)
	}
	if data.Plan.Notes, err = care.ParseNotes(notes); err != nil {
		return nil, invalid(err)
	}
	spec := care.RepeatSpec{Unit: unit, Every: every, MonthBy: monthBy}
	if data.Repeat, err = scanRepeat(&spec, weekdays, endsOn, count, seasonEnd); err != nil {
		return nil, invalid(err)
	}
	data.StartOn, data.NextOn = care.DateOf(startOn), care.DateOf(nextOn)
	if postponedTo != nil {
		data.PostponedTo = care.DateOf(*postponedTo)
	}
	if remindedAt != nil {
		data.RemindedAt = *remindedAt
	}
	if caseID != nil {
		data.CaseID = *caseID
	}
	if len(data.TreeIDs) == 0 {
		data.TreeIDs = nil
	}
	data.CreatedAt, data.UpdatedAt = createdAt, updatedAt
	return care.RestoreSchedule(&data), nil
}

func scanRepeat(spec *care.RepeatSpec, weekdays int16, endsOn *time.Time, count *int, seasonEnd string) (care.Repeat, error) {
	for wd := time.Sunday; wd <= time.Saturday; wd++ {
		if weekdays&(1<<wd) != 0 {
			spec.Weekdays = append(spec.Weekdays, wd)
		}
	}
	if endsOn != nil {
		spec.EndsOn = care.DateOf(*endsOn)
	}
	if count != nil {
		spec.Count = *count
	}
	if seasonEnd != "" {
		end, err := care.ParseMonthDay(seasonEnd)
		if err != nil {
			return care.Repeat{}, err
		}
		spec.SeasonEnd = end
	}
	return care.NewRepeat(spec)
}

func repeatWeekdaysArg(rep *care.Repeat, start care.Date) int16 {
	var mask int16
	for _, wd := range rep.Weekdays(start) {
		mask |= 1 << wd
	}
	return mask
}

func repeatCountArg(rep *care.Repeat) *int {
	if rep.Count() == 0 {
		return nil
	}
	n := rep.Count()
	return &n
}
