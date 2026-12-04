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

const (
	caseColumns        = "id, owner_id, noticed_on, symptoms, parts, kind, problem_id, problem_name, certainty, closed_on, lessons, created_at, updated_at"
	caseOrder          = " ORDER BY closed_on IS NOT NULL, coalesce(closed_on, noticed_on) DESC, created_at DESC, id"
	observationColumns = "id, case_id, observed_on, trend, notes, diagnosis_kind, diagnosis_problem_id, diagnosis_problem_name, " +
		"diagnosis_certainty, created_at"
)

type CaseRepository struct {
	pool   *pgxpool.Pool
	tracer trace.Tracer
}

func NewCaseRepository(pool *pgxpool.Pool, tracer trace.Tracer) *CaseRepository {
	return &CaseRepository{pool: pool, tracer: tracer}
}

func (r *CaseRepository) FindByID(ctx context.Context, id uuid.UUID) (*health.Case, error) {
	ctx, span := r.tracer.Start(ctx, "CaseRepository.FindByID", trace.WithAttributes(attribute.String("case.id", id.String())))
	defer span.End()
	found, err := r.find(ctx, "SELECT "+caseColumns+" FROM health_cases WHERE id = $1", id)
	if err != nil {
		return nil, recordError(span, err)
	}
	if len(found) == 0 {
		return nil, recordError(span, health.ErrCaseNotFound)
	}
	span.SetStatus(codes.Ok, "case found")
	return found[0], nil
}

func (r *CaseRepository) FindByOwner(ctx context.Context, ownerID, treeID uuid.UUID) ([]*health.Case, error) {
	ctx, span := r.tracer.Start(ctx, "CaseRepository.FindByOwner",
		trace.WithAttributes(attribute.String("user.id", ownerID.String()), attribute.String("tree.id", treeID.String())))
	defer span.End()
	var (
		found []*health.Case
		err   error
	)
	if treeID == uuid.Nil {
		found, err = r.find(ctx, "SELECT "+caseColumns+" FROM health_cases WHERE owner_id = $1"+caseOrder, ownerID)
	} else {
		found, err = r.find(ctx, "SELECT "+caseColumns+` FROM health_cases WHERE owner_id = $1
			AND id IN (SELECT case_id FROM health_case_trees WHERE tree_id = $2)`+caseOrder, ownerID, treeID)
	}
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("cases.count", len(found)))
	span.SetStatus(codes.Ok, "cases listed")
	return found, nil
}

func (r *CaseRepository) find(ctx context.Context, query string, args ...any) ([]*health.Case, error) {
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list cases: %w", err)
	}
	data, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*health.CaseData, error) { return scanCase(row) })
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, nil
	}
	ids := make([]uuid.UUID, 0, len(data))
	byID := make(map[uuid.UUID]*health.CaseData, len(data))
	for _, d := range data {
		ids = append(ids, d.ID)
		byID[d.ID] = d
	}
	treeRows, err := r.pool.Query(ctx, "SELECT case_id, tree_id, result FROM health_case_trees WHERE case_id = ANY($1) ORDER BY case_id, position", ids)
	if err != nil {
		return nil, fmt.Errorf("failed to list case trees: %w", err)
	}
	defer treeRows.Close()
	for treeRows.Next() {
		var (
			caseID, treeID uuid.UUID
			result         *string
		)
		if err := treeRows.Scan(&caseID, &treeID, &result); err != nil {
			return nil, fmt.Errorf("failed to read case tree: %w", err)
		}
		t := health.CaseTree{TreeID: treeID}
		if result != nil {
			if t.Result, err = health.ParseResult(*result); err != nil {
				return nil, fmt.Errorf("invalid stored case %s: %w", caseID, err)
			}
		}
		byID[caseID].Trees = append(byID[caseID].Trees, t)
	}
	if err := treeRows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read case trees: %w", err)
	}
	out := make([]*health.Case, 0, len(data))
	for _, d := range data {
		out = append(out, health.RestoreCase(d))
	}
	return out, nil
}

func (r *CaseRepository) Add(ctx context.Context, c *health.Case) error {
	ctx, span := r.tracer.Start(ctx, "CaseRepository.Add", trace.WithAttributes(attribute.String("case.id", c.ID().String())))
	defer span.End()
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		d := c.Data()
		_, err := tx.Exec(ctx, "INSERT INTO health_cases ("+caseColumns+") VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)",
			caseArgs(&d)...)
		if err != nil {
			return caseWriteError(err)
		}
		return writeCaseTrees(ctx, tx, &d)
	})
	if err != nil {
		return recordError(span, err)
	}
	span.SetStatus(codes.Ok, "case added")
	return nil
}

func (r *CaseRepository) Update(ctx context.Context, c *health.Case, o *health.Observation) error {
	ctx, span := r.tracer.Start(ctx, "CaseRepository.Update", trace.WithAttributes(attribute.String("case.id", c.ID().String())))
	defer span.End()
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		d := c.Data()
		args := caseArgs(&d)
		args = append(args[:11], args[12])
		tag, err := tx.Exec(ctx, `UPDATE health_cases SET noticed_on = $3, symptoms = $4, parts = $5, kind = $6, problem_id = $7, problem_name = $8,
			certainty = $9, closed_on = $10, lessons = $11, updated_at = $12 WHERE id = $1 AND owner_id = $2`, args...)
		if err != nil {
			return caseWriteError(err)
		}
		if tag.RowsAffected() == 0 {
			return health.ErrCaseNotFound
		}
		if _, err := tx.Exec(ctx, "DELETE FROM health_case_trees WHERE case_id = $1", d.ID); err != nil {
			return fmt.Errorf("failed to replace case trees: %w", err)
		}
		if err := writeCaseTrees(ctx, tx, &d); err != nil {
			return err
		}
		if err := syncCaseSteps(ctx, tx, c); err != nil {
			return err
		}
		if o == nil {
			return nil
		}
		return insertObservation(ctx, tx, o)
	})
	if err != nil {
		return recordError(span, err)
	}
	span.SetStatus(codes.Ok, "case updated")
	return nil
}

func (r *CaseRepository) Delete(ctx context.Context, id uuid.UUID) error {
	ctx, span := r.tracer.Start(ctx, "CaseRepository.Delete", trace.WithAttributes(attribute.String("case.id", id.String())))
	defer span.End()
	tag, err := r.pool.Exec(ctx, "DELETE FROM health_cases WHERE id = $1", id)
	if err != nil {
		return recordError(span, fmt.Errorf("failed to delete case: %w", err))
	}
	if tag.RowsAffected() == 0 {
		return recordError(span, health.ErrCaseNotFound)
	}
	span.SetStatus(codes.Ok, "case deleted")
	return nil
}

func (r *CaseRepository) FindObservations(ctx context.Context, caseID uuid.UUID) ([]*health.Observation, error) {
	ctx, span := r.tracer.Start(ctx, "CaseRepository.FindObservations", trace.WithAttributes(attribute.String("case.id", caseID.String())))
	defer span.End()
	rows, err := r.pool.Query(ctx, "SELECT "+observationColumns+" FROM health_observations WHERE case_id = $1 ORDER BY observed_on, created_at, id", caseID)
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list follow-ups: %w", err))
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*health.Observation, error) { return scanObservation(row) })
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "follow-ups listed")
	return found, nil
}

func (r *CaseRepository) FindObservation(ctx context.Context, id uuid.UUID) (*health.Observation, error) {
	ctx, span := r.tracer.Start(ctx, "CaseRepository.FindObservation", trace.WithAttributes(attribute.String("observation.id", id.String())))
	defer span.End()
	o, err := scanObservation(r.pool.QueryRow(ctx, "SELECT "+observationColumns+" FROM health_observations WHERE id = $1", id))
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "follow-up found")
	return o, nil
}

func (r *CaseRepository) AddObservation(ctx context.Context, o *health.Observation) error {
	ctx, span := r.tracer.Start(ctx, "CaseRepository.AddObservation", trace.WithAttributes(attribute.String("observation.id", o.ID().String())))
	defer span.End()
	if err := insertObservation(ctx, r.pool, o); err != nil {
		return recordError(span, err)
	}
	span.SetStatus(codes.Ok, "follow-up added")
	return nil
}

func (r *CaseRepository) DeleteObservation(ctx context.Context, id uuid.UUID) error {
	ctx, span := r.tracer.Start(ctx, "CaseRepository.DeleteObservation", trace.WithAttributes(attribute.String("observation.id", id.String())))
	defer span.End()
	tag, err := r.pool.Exec(ctx, "DELETE FROM health_observations WHERE id = $1", id)
	if err != nil {
		return recordError(span, fmt.Errorf("failed to delete follow-up: %w", err))
	}
	if tag.RowsAffected() == 0 {
		return recordError(span, health.ErrObservationNotFound)
	}
	span.SetStatus(codes.Ok, "follow-up deleted")
	return nil
}

type execer interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

func insertObservation(ctx context.Context, db execer, o *health.Observation) error {
	d := o.Data()
	var kind, certainty any
	if !d.Diagnosis.IsZero() {
		kind, certainty = d.Diagnosis.Kind.String(), d.Diagnosis.Certainty.String()
	}
	_, err := db.Exec(ctx, "INSERT INTO health_observations ("+observationColumns+") VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)",
		d.ID, d.CaseID, d.On.Time(), d.Trend.String(), d.Notes.String(), kind, nullableID(d.Diagnosis.ProblemID), d.Diagnosis.ProblemName,
		certainty, d.CreatedAt)
	if err != nil {
		return caseWriteError(err)
	}
	return nil
}

func writeCaseTrees(ctx context.Context, tx pgx.Tx, d *health.CaseData) error {
	for i, t := range d.Trees {
		var result any
		if t.Result != health.NoResult {
			result = t.Result.String()
		}
		if _, err := tx.Exec(ctx, "INSERT INTO health_case_trees (case_id, tree_id, position, result) VALUES ($1, $2, $3, $4)",
			d.ID, t.TreeID, i, result); err != nil {
			return caseWriteError(err)
		}
	}
	return nil
}

func caseArgs(d *health.CaseData) []any {
	var closedOn any
	if !d.ClosedOn.IsZero() {
		closedOn = d.ClosedOn.Time()
	}
	return []any{
		d.ID, d.OwnerID, d.Details.NoticedOn.Time(), d.Details.Symptoms.String(), d.Details.Parts.Mask(), d.Diagnosis.Kind.String(),
		nullableID(d.Diagnosis.ProblemID), d.Diagnosis.ProblemName, d.Diagnosis.Certainty.String(), closedOn, d.Lessons.String(),
		d.CreatedAt, d.UpdatedAt,
	}
}

func caseWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
		switch pgErr.ConstraintName {
		case "health_case_trees_tree_id_fkey":
			return health.ErrInvalidTrees
		case "health_cases_problem_id_fkey", "health_observations_diagnosis_problem_id_fkey":
			return health.ErrProblemNotFound
		case "health_observations_case_id_fkey":
			return health.ErrCaseNotFound
		}
	}
	return fmt.Errorf("failed to write case: %w", err)
}

func scanCase(row pgx.Row) (*health.CaseData, error) {
	var (
		d                               health.CaseData
		noticedOn, createdAt, updatedAt time.Time
		closedOn                        *time.Time
		symptoms, kind, name, certainty string
		lessons                         string
		parts                           int
		problemID                       *uuid.UUID
	)
	err := row.Scan(&d.ID, &d.OwnerID, &noticedOn, &symptoms, &parts, &kind, &problemID, &name, &certainty, &closedOn, &lessons, &createdAt, &updatedAt)
	if err != nil {
		return nil, fmt.Errorf("failed to read case: %w", err)
	}
	invalid := func(err error) error { return fmt.Errorf("invalid stored case %s: %w", d.ID, err) }
	d.Details.NoticedOn = health.DateOf(noticedOn)
	if d.Details.Symptoms, err = health.ParseText(symptoms, health.MaxSymptomsLength, health.ErrInvalidSymptoms); err != nil {
		return nil, invalid(err)
	}
	if d.Details.Parts, err = health.PartsFromMask(parts); err != nil {
		return nil, invalid(err)
	}
	if d.Diagnosis, err = diagnosisOf(kind, problemID, name, certainty); err != nil {
		return nil, invalid(err)
	}
	if closedOn != nil {
		d.ClosedOn = health.DateOf(*closedOn)
	}
	if d.Lessons, err = health.ParseText(lessons, health.MaxLessonsLength, health.ErrInvalidLessons); err != nil {
		return nil, invalid(err)
	}
	d.CreatedAt, d.UpdatedAt = createdAt, updatedAt
	return &d, nil
}

func diagnosisOf(kind string, problemID *uuid.UUID, name, certainty string) (health.Diagnosis, error) {
	id := uuid.Nil
	if problemID != nil {
		id = *problemID
	}
	return health.NewDiagnosis(health.Kind(kind), id, name, health.Certainty(certainty))
}

func scanObservation(row pgx.Row) (*health.Observation, error) {
	var (
		d                  health.ObservationData
		on                 time.Time
		trend, notes, name string
		kind, certainty    *string
		problemID          *uuid.UUID
	)
	err := row.Scan(&d.ID, &d.CaseID, &on, &trend, &notes, &kind, &problemID, &name, &certainty, &d.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, health.ErrObservationNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read follow-up: %w", err)
	}
	invalid := func(err error) error { return fmt.Errorf("invalid stored follow-up %s: %w", d.ID, err) }
	d.On = health.DateOf(on)
	if d.Trend, err = health.ParseTrend(trend); err != nil {
		return nil, invalid(err)
	}
	if d.Notes, err = health.ParseText(notes, health.MaxNotesLength, health.ErrInvalidNotes); err != nil {
		return nil, invalid(err)
	}
	if kind != nil && certainty != nil {
		if d.Diagnosis, err = diagnosisOf(*kind, problemID, name, *certainty); err != nil {
			return nil, invalid(err)
		}
	}
	return health.RestoreObservation(&d), nil
}

func syncCaseSteps(ctx context.Context, tx pgx.Tx, c *health.Case) error {
	if !c.IsOpen() {
		if _, err := tx.Exec(ctx, "DELETE FROM care_schedules WHERE case_id = $1", c.ID()); err != nil {
			return fmt.Errorf("failed to delete the treatment steps: %w", err)
		}
		if _, err := tx.Exec(ctx, "DELETE FROM planned_works WHERE case_id = $1", c.ID()); err != nil {
			return fmt.Errorf("failed to delete the planned works of the case: %w", err)
		}
		if _, err := tx.Exec(ctx, "DELETE FROM memos WHERE case_id = $1", c.ID()); err != nil {
			return fmt.Errorf("failed to delete the memos of the case: %w", err)
		}
		return nil
	}
	err := removeTreesFromMemos(ctx, tx, `DELETE FROM memo_trees mt USING memos m
		WHERE mt.memo_id = m.id AND m.case_id = $1 AND mt.tree_id <> ALL($2::uuid[]) RETURNING mt.memo_id`, c.ID(), c.TreeIDs())
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `DELETE FROM planned_work_trees pt USING planned_works p
		WHERE pt.planned_work_id = p.id AND p.case_id = $1 AND pt.tree_id <> ALL($2::uuid[])`, c.ID(), c.TreeIDs())
	if err != nil {
		return fmt.Errorf("failed to update the planned works of the case: %w", err)
	}
	if cleanErr := deleteEmptyPlans(ctx, tx, c.OwnerID()); cleanErr != nil {
		return cleanErr
	}
	_, err = tx.Exec(ctx, `DELETE FROM care_schedule_trees st USING care_schedules s
		WHERE st.schedule_id = s.id AND s.case_id = $1 AND st.tree_id <> ALL($2::uuid[])`, c.ID(), c.TreeIDs())
	if err != nil {
		return fmt.Errorf("failed to update the trees of the treatment steps: %w", err)
	}
	statements := []string{
		`DELETE FROM care_schedules s WHERE s.case_id = $1 AND NOT EXISTS (SELECT 1 FROM care_schedule_trees st WHERE st.schedule_id = s.id)`,
		`DELETE FROM care_schedule_species ss USING care_schedules s
		WHERE ss.schedule_id = s.id AND s.case_id = $1 AND NOT EXISTS (
			SELECT 1 FROM care_schedule_trees st JOIN trees t ON t.id = st.tree_id WHERE st.schedule_id = s.id AND t.species_id = ss.species_id)`,
	}
	for _, statement := range statements {
		if _, err = tx.Exec(ctx, statement, c.ID()); err != nil {
			return fmt.Errorf("failed to update the treatment steps: %w", err)
		}
	}
	return nil
}
