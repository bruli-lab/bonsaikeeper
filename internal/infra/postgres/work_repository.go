package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	workColumns    = "id, owner_id, tree_id, kind, done_on, notes, created_at, updated_at, case_id"
	plannedColumns = `p.id, p.owner_id, ARRAY(SELECT tree_id FROM planned_work_trees WHERE planned_work_id = p.id ORDER BY tree_id),
		p.kind, p.due_on, p.notes, p.created_at, p.updated_at, p.case_id, p.reminded_at,
		ARRAY(SELECT tree_id FROM planned_work_trees WHERE planned_work_id = p.id AND done ORDER BY tree_id), p.yearly_on, p.template_id,
		p.postponements`
)

type WorkRepository struct {
	pool   *pgxpool.Pool
	tracer trace.Tracer
}

func NewWorkRepository(pool *pgxpool.Pool, tracer trace.Tracer) *WorkRepository {
	return &WorkRepository{pool: pool, tracer: tracer}
}

func (r *WorkRepository) FindByID(ctx context.Context, id uuid.UUID) (*work.Work, error) {
	ctx, span := r.tracer.Start(ctx, "WorkRepository.FindByID", trace.WithAttributes(attribute.String("work.id", id.String())))
	defer span.End()
	w, err := scanWork(r.pool.QueryRow(ctx, "SELECT "+workColumns+" FROM tree_works WHERE id = $1", id))
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "work found")
	return w, nil
}

func (r *WorkRepository) FindByOwner(ctx context.Context, ownerID, treeID uuid.UUID) ([]*work.Work, error) {
	ctx, span := r.tracer.Start(ctx, "WorkRepository.FindByOwner",
		trace.WithAttributes(attribute.String("user.id", ownerID.String()), attribute.String("tree.id", treeID.String())))
	defer span.End()
	rows, err := r.pool.Query(ctx, "SELECT "+workColumns+` FROM tree_works WHERE owner_id = $1 AND ($2::uuid IS NULL OR tree_id = $2)
		ORDER BY done_on DESC, created_at DESC, id`, ownerID, nullableID(treeID))
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list works: %w", err))
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*work.Work, error) { return scanWork(row) })
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("works.count", len(found)))
	span.SetStatus(codes.Ok, "works listed")
	return found, nil
}

func (r *WorkRepository) Add(ctx context.Context, w *work.Work) error {
	ctx, span := r.tracer.Start(ctx, "WorkRepository.Add", trace.WithAttributes(attribute.String("work.id", w.ID().String())))
	defer span.End()
	if err := insertWork(ctx, r.pool, w); err != nil {
		return recordError(span, err)
	}
	span.SetStatus(codes.Ok, "work added")
	return nil
}

func (r *WorkRepository) Update(ctx context.Context, w *work.Work) error {
	ctx, span := r.tracer.Start(ctx, "WorkRepository.Update", trace.WithAttributes(attribute.String("work.id", w.ID().String())))
	defer span.End()
	d := w.Details()
	tag, err := r.pool.Exec(ctx, "UPDATE tree_works SET kind = $2, done_on = $3, notes = $4, updated_at = $5 WHERE id = $1",
		w.ID(), d.Kind.String(), d.On.Time(), d.Notes.String(), w.UpdatedAt())
	if err != nil {
		return recordError(span, workWriteError(err))
	}
	if tag.RowsAffected() == 0 {
		return recordError(span, work.ErrNotFound)
	}
	span.SetStatus(codes.Ok, "work updated")
	return nil
}

func (r *WorkRepository) Delete(ctx context.Context, id uuid.UUID) error {
	ctx, span := r.tracer.Start(ctx, "WorkRepository.Delete", trace.WithAttributes(attribute.String("work.id", id.String())))
	defer span.End()
	tag, err := r.pool.Exec(ctx, "DELETE FROM tree_works WHERE id = $1", id)
	if err != nil {
		return recordError(span, fmt.Errorf("failed to delete work: %w", err))
	}
	if tag.RowsAffected() == 0 {
		return recordError(span, work.ErrNotFound)
	}
	span.SetStatus(codes.Ok, "work deleted")
	return nil
}

type PlannedWorkRepository struct {
	pool   *pgxpool.Pool
	tracer trace.Tracer
}

func NewPlannedWorkRepository(pool *pgxpool.Pool, tracer trace.Tracer) *PlannedWorkRepository {
	return &PlannedWorkRepository{pool: pool, tracer: tracer}
}

func (r *PlannedWorkRepository) FindByID(ctx context.Context, id uuid.UUID) (*work.Planned, error) {
	ctx, span := r.tracer.Start(ctx, "PlannedWorkRepository.FindByID", trace.WithAttributes(attribute.String("planned_work.id", id.String())))
	defer span.End()
	p, err := scanPlanned(r.pool.QueryRow(ctx, "SELECT "+plannedColumns+" FROM planned_works p WHERE p.id = $1", id))
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "planned work found")
	return p, nil
}

func (r *PlannedWorkRepository) FindByOwner(ctx context.Context, ownerID, treeID uuid.UUID) ([]*work.Planned, error) {
	ctx, span := r.tracer.Start(ctx, "PlannedWorkRepository.FindByOwner",
		trace.WithAttributes(attribute.String("user.id", ownerID.String()), attribute.String("tree.id", treeID.String())))
	defer span.End()
	rows, err := r.pool.Query(ctx, "SELECT "+plannedColumns+` FROM planned_works p WHERE p.owner_id = $1
		AND ($2::uuid IS NULL OR EXISTS (SELECT 1 FROM planned_work_trees pt WHERE pt.planned_work_id = p.id AND pt.tree_id = $2 AND NOT pt.done))
		ORDER BY p.due_on, p.created_at, p.id`, ownerID, nullableID(treeID))
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list planned works: %w", err))
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*work.Planned, error) { return scanPlanned(row) })
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("planned_works.count", len(found)))
	span.SetStatus(codes.Ok, "planned works listed")
	return found, nil
}

func (r *PlannedWorkRepository) FindReminderCandidates(ctx context.Context, now time.Time) ([]*work.Planned, error) {
	ctx, span := r.tracer.Start(ctx, "PlannedWorkRepository.FindReminderCandidates")
	defer span.End()
	rows, err := r.pool.Query(ctx, "SELECT "+plannedColumns+` FROM planned_works p JOIN users u ON u.id = p.owner_id
		WHERE u.ntfy_topic <> '' AND p.due_on <= ($1::timestamptz AT TIME ZONE u.timezone)::date
		ORDER BY p.due_on, p.created_at, p.id`, now)
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list work reminder candidates: %w", err))
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*work.Planned, error) { return scanPlanned(row) })
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("planned_works.count", len(found)))
	span.SetStatus(codes.Ok, "work reminder candidates listed")
	return found, nil
}

func (r *PlannedWorkRepository) MarkReminded(ctx context.Context, id uuid.UUID, at time.Time) error {
	ctx, span := r.tracer.Start(ctx, "PlannedWorkRepository.MarkReminded", trace.WithAttributes(attribute.String("planned_work.id", id.String())))
	defer span.End()
	tag, err := r.pool.Exec(ctx, "UPDATE planned_works SET reminded_at = $2 WHERE id = $1", id, at)
	if err != nil {
		return recordError(span, fmt.Errorf("failed to mark the work reminder: %w", err))
	}
	if tag.RowsAffected() == 0 {
		return recordError(span, work.ErrPlannedNotFound)
	}
	span.SetStatus(codes.Ok, "work reminder marked")
	return nil
}

func (r *PlannedWorkRepository) Add(ctx context.Context, p *work.Planned) error {
	ctx, span := r.tracer.Start(ctx, "PlannedWorkRepository.Add", trace.WithAttributes(attribute.String("planned_work.id", p.ID().String())))
	defer span.End()
	d := p.Details()
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO planned_works (id, owner_id, kind, due_on, notes, created_at, updated_at, case_id, yearly_on, template_id,
			postponements)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
			p.ID(), p.OwnerID(), d.Kind.String(), d.On.Time(), d.Notes.String(), p.CreatedAt(), p.UpdatedAt(), nullableID(p.CaseID()),
			nullableDate(p.Yearly()), nullableID(p.TemplateID()), p.Postponements())
		if err != nil {
			return workWriteError(err)
		}
		return insertPlannedTrees(ctx, tx, p)
	})
	if err != nil {
		return recordError(span, err)
	}
	span.SetStatus(codes.Ok, "planned work added")
	return nil
}

func (r *PlannedWorkRepository) Update(ctx context.Context, p *work.Planned) error {
	ctx, span := r.tracer.Start(ctx, "PlannedWorkRepository.Update", trace.WithAttributes(attribute.String("planned_work.id", p.ID().String())))
	defer span.End()
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error { return updatePlanned(ctx, tx, p) })
	if err != nil {
		return recordError(span, err)
	}
	span.SetStatus(codes.Ok, "planned work updated")
	return nil
}

func (r *PlannedWorkRepository) Delete(ctx context.Context, id uuid.UUID) error {
	ctx, span := r.tracer.Start(ctx, "PlannedWorkRepository.Delete", trace.WithAttributes(attribute.String("planned_work.id", id.String())))
	defer span.End()
	if err := deletePlanned(ctx, r.pool, id); err != nil {
		return recordError(span, err)
	}
	span.SetStatus(codes.Ok, "planned work deleted")
	return nil
}

func (r *PlannedWorkRepository) Complete(ctx context.Context, p *work.Planned, works []*work.Work) error {
	ctx, span := r.tracer.Start(ctx, "PlannedWorkRepository.Complete",
		trace.WithAttributes(attribute.String("planned_work.id", p.ID().String()), attribute.Int("works.count", len(works))))
	defer span.End()
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if p.Finished() {
			if err := deletePlanned(ctx, tx, p.ID()); err != nil {
				return err
			}
		} else if err := updatePlanned(ctx, tx, p); err != nil {
			return err
		}
		for _, w := range works {
			if err := insertWork(ctx, tx, w); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return recordError(span, err)
	}
	span.SetStatus(codes.Ok, "planned work done")
	return nil
}

func updatePlanned(ctx context.Context, tx pgx.Tx, p *work.Planned) error {
	d := p.Details()
	tag, err := tx.Exec(ctx, "UPDATE planned_works SET kind = $2, due_on = $3, notes = $4, updated_at = $5, yearly_on = $6, postponements = $7 WHERE id = $1",
		p.ID(), d.Kind.String(), d.On.Time(), d.Notes.String(), p.UpdatedAt(), nullableDate(p.Yearly()), p.Postponements())
	if err != nil {
		return workWriteError(err)
	}
	if tag.RowsAffected() == 0 {
		return work.ErrPlannedNotFound
	}
	if _, err := tx.Exec(ctx, "DELETE FROM planned_work_trees WHERE planned_work_id = $1", p.ID()); err != nil {
		return fmt.Errorf("failed to replace the trees of the planned work: %w", err)
	}
	return insertPlannedTrees(ctx, tx, p)
}

func insertPlannedTrees(ctx context.Context, tx pgx.Tx, p *work.Planned) error {
	done := p.DoneTreeIDs()
	for _, treeID := range p.TreeIDs() {
		_, err := tx.Exec(ctx, "INSERT INTO planned_work_trees (planned_work_id, tree_id, done) VALUES ($1, $2, $3)", p.ID(), treeID, slices.Contains(done, treeID))
		if err != nil {
			return workWriteError(err)
		}
	}
	return nil
}

func nullableDate(d care.Date) any {
	if d.IsZero() {
		return nil
	}
	return d.Time()
}

func deleteEmptyPlans(ctx context.Context, tx pgx.Tx, ownerID uuid.UUID) error {
	_, err := tx.Exec(ctx, `DELETE FROM planned_works p WHERE p.owner_id = $1
		AND NOT EXISTS (SELECT 1 FROM planned_work_trees pt WHERE pt.planned_work_id = p.id)`, ownerID)
	if err != nil {
		return fmt.Errorf("failed to delete the planned works without trees: %w", err)
	}
	return nil
}

func insertWork(ctx context.Context, db execer, w *work.Work) error {
	d := w.Details()
	_, err := db.Exec(ctx, "INSERT INTO tree_works ("+workColumns+") VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)",
		w.ID(), w.OwnerID(), w.TreeID(), d.Kind.String(), d.On.Time(), d.Notes.String(), w.CreatedAt(), w.UpdatedAt(), nullableID(w.CaseID()))
	if err != nil {
		return workWriteError(err)
	}
	return nil
}

func deletePlanned(ctx context.Context, db execer, id uuid.UUID) error {
	tag, err := db.Exec(ctx, "DELETE FROM planned_works WHERE id = $1", id)
	if err != nil {
		return fmt.Errorf("failed to delete planned work: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return work.ErrPlannedNotFound
	}
	return nil
}

func workWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
		switch pgErr.ConstraintName {
		case "tree_works_tree_id_fkey", "planned_work_trees_tree_id_fkey":
			return work.ErrInvalidTree
		case "tree_works_case_id_fkey", "planned_works_case_id_fkey":
			return health.ErrCaseNotFound
		}
	}
	return fmt.Errorf("failed to write work: %w", err)
}

func scanWorkData(row pgx.Row, notFound error, trees any, extra ...any) (*work.WorkData, error) {
	var (
		d          work.WorkData
		kind, text string
		on         time.Time
		caseID     *uuid.UUID
	)
	if trees == nil {
		trees = &d.TreeID
	}
	err := row.Scan(append([]any{&d.ID, &d.OwnerID, trees, &kind, &on, &text, &d.CreatedAt, &d.UpdatedAt, &caseID}, extra...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read work: %w", err)
	}
	if d.Details.Kind, err = work.ParseKind(kind); err != nil {
		return nil, fmt.Errorf("invalid stored work %s: %w", d.ID, err)
	}
	if d.Details.Notes, err = work.ParseNotes(text); err != nil {
		return nil, fmt.Errorf("invalid stored work %s: %w", d.ID, err)
	}
	d.Details.On = care.DateOf(on)
	if caseID != nil {
		d.CaseID = *caseID
	}
	return &d, nil
}

func scanWork(row pgx.Row) (*work.Work, error) {
	d, err := scanWorkData(row, work.ErrNotFound, nil)
	if err != nil {
		return nil, err
	}
	return work.RestoreWork(d), nil
}

func scanPlanned(row pgx.Row) (*work.Planned, error) {
	var (
		trees, done   []uuid.UUID
		remindedAt    *time.Time
		yearlyOn      *time.Time
		templateID    *uuid.UUID
		postponements int
	)
	d, err := scanWorkData(row, work.ErrPlannedNotFound, &trees, &remindedAt, &done, &yearlyOn, &templateID, &postponements)
	if err != nil {
		return nil, err
	}
	data := work.PlannedData{
		ID: d.ID, OwnerID: d.OwnerID, TreeIDs: trees, DoneTreeIDs: done, CaseID: d.CaseID, Details: d.Details,
		CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt, Postponements: postponements,
	}
	if remindedAt != nil {
		data.RemindedAt = *remindedAt
	}
	if yearlyOn != nil {
		data.Yearly = care.DateOf(*yearlyOn)
	}
	if templateID != nil {
		data.TemplateID = *templateID
	}
	return work.RestorePlanned(&data), nil
}
