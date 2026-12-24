package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/memo"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	memoColumns = `m.id, m.owner_id, m.title, m.notes, m.case_id, m.repeat_unit, m.repeat_every, m.repeat_weekdays, m.repeat_month_by,
		m.repeat_ends_on, m.repeat_count, m.repeat_season_end, m.start_on, m.next_on, m.postponed_to, m.postponements, m.reminded_at, m.created_at, m.updated_at,
		ARRAY(SELECT tree_id FROM memo_trees WHERE memo_id = m.id ORDER BY tree_id)`
	doneMemoColumns = `d.id, d.owner_id, d.memo_id, d.title, d.notes, d.case_id, d.due_on, d.done_on, d.created_at,
		ARRAY(SELECT tree_id FROM done_memo_trees WHERE done_memo_id = d.id ORDER BY tree_id)`
)

type MemoRepository struct {
	pool   *pgxpool.Pool
	tracer trace.Tracer
}

func NewMemoRepository(pool *pgxpool.Pool, tracer trace.Tracer) *MemoRepository {
	return &MemoRepository{pool: pool, tracer: tracer}
}

func (r *MemoRepository) FindByID(ctx context.Context, id uuid.UUID) (*memo.Memo, error) {
	ctx, span := r.tracer.Start(ctx, "MemoRepository.FindByID", trace.WithAttributes(attribute.String("memo.id", id.String())))
	defer span.End()
	m, err := scanMemo(r.pool.QueryRow(ctx, "SELECT "+memoColumns+" FROM memos m WHERE m.id = $1", id))
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "memo found")
	return m, nil
}

func (r *MemoRepository) FindByOwner(ctx context.Context, ownerID, treeID, caseID uuid.UUID) ([]*memo.Memo, error) {
	ctx, span := r.tracer.Start(ctx, "MemoRepository.FindByOwner", trace.WithAttributes(
		attribute.String("user.id", ownerID.String()), attribute.String("tree.id", treeID.String()), attribute.String("case.id", caseID.String())))
	defer span.End()
	rows, err := r.pool.Query(ctx, "SELECT "+memoColumns+` FROM memos m WHERE m.owner_id = $1
		AND ($2::uuid IS NULL OR EXISTS (SELECT 1 FROM memo_trees mt WHERE mt.memo_id = m.id AND mt.tree_id = $2))
		AND ($3::uuid IS NULL OR m.case_id = $3)
		ORDER BY COALESCE(m.postponed_to, m.next_on), m.created_at, m.id`, ownerID, nullableID(treeID), nullableID(caseID))
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list memos: %w", err))
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*memo.Memo, error) { return scanMemo(row) })
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("memos.count", len(found)))
	span.SetStatus(codes.Ok, "memos listed")
	return found, nil
}

func (r *MemoRepository) Add(ctx context.Context, m *memo.Memo) error {
	ctx, span := r.tracer.Start(ctx, "MemoRepository.Add", trace.WithAttributes(attribute.String("memo.id", m.ID().String())))
	defer span.End()
	d, rep := m.Details(), m.Repeat()
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO memos (id, owner_id, title, notes, case_id, repeat_unit, repeat_every, repeat_weekdays, repeat_month_by,
			repeat_ends_on, repeat_count, repeat_season_end, start_on, next_on, postponed_to, reminded_at, created_at, updated_at,
			postponements)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)`,
			m.ID(), m.OwnerID(), d.Title.String(), d.Notes.String(), nullableID(m.CaseID()), rep.Unit().String(), rep.Every(),
			repeatWeekdaysArg(&rep, m.StartOn()), rep.MonthBy().String(), careDateArg(rep.EndsOn()), repeatCountArg(&rep), rep.SeasonEnd().String(),
			m.StartOn().Time(), m.NextOn().Time(), careDateArg(m.PostponedTo()), nullableTime(m.RemindedAt()), m.CreatedAt(), m.UpdatedAt(),
			m.Postponements())
		if err != nil {
			return err
		}
		return insertMemoTrees(ctx, tx, m)
	})
	if err != nil {
		return recordError(span, memoWriteError(err))
	}
	span.SetStatus(codes.Ok, "memo added")
	return nil
}

func (r *MemoRepository) Update(ctx context.Context, m *memo.Memo) error {
	ctx, span := r.tracer.Start(ctx, "MemoRepository.Update", trace.WithAttributes(attribute.String("memo.id", m.ID().String())))
	defer span.End()
	if err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error { return updateMemo(ctx, tx, m) }); err != nil {
		return recordError(span, memoWriteError(err))
	}
	span.SetStatus(codes.Ok, "memo updated")
	return nil
}

func (r *MemoRepository) Delete(ctx context.Context, id uuid.UUID) error {
	ctx, span := r.tracer.Start(ctx, "MemoRepository.Delete", trace.WithAttributes(attribute.String("memo.id", id.String())))
	defer span.End()
	if err := deleteMemo(ctx, r.pool, id); err != nil {
		return recordError(span, err)
	}
	span.SetStatus(codes.Ok, "memo deleted")
	return nil
}

func (r *MemoRepository) Complete(ctx context.Context, m *memo.Memo, done *memo.Done, finished bool) error {
	ctx, span := r.tracer.Start(ctx, "MemoRepository.Complete", trace.WithAttributes(
		attribute.String("memo.id", m.ID().String()), attribute.String("done_memo.id", done.ID().String()), attribute.Bool("memo.finished", finished)))
	defer span.End()
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if err := insertDoneMemo(ctx, tx, done); err != nil {
			return err
		}
		if finished {
			return deleteMemo(ctx, tx, m.ID())
		}
		return updateMemo(ctx, tx, m)
	})
	if err != nil {
		return recordError(span, memoWriteError(err))
	}
	span.SetStatus(codes.Ok, "memo done")
	return nil
}

func (r *MemoRepository) FindReminderCandidates(ctx context.Context, now time.Time) ([]*memo.Memo, error) {
	ctx, span := r.tracer.Start(ctx, "MemoRepository.FindReminderCandidates")
	defer span.End()
	rows, err := r.pool.Query(ctx, "SELECT "+memoColumns+` FROM memos m JOIN users u ON u.id = m.owner_id
		WHERE u.ntfy_topic <> '' AND COALESCE(m.postponed_to, m.next_on) <= ($1::timestamptz AT TIME ZONE u.timezone)::date
		ORDER BY COALESCE(m.postponed_to, m.next_on), m.created_at, m.id`, now)
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list memo reminder candidates: %w", err))
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*memo.Memo, error) { return scanMemo(row) })
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("memos.count", len(found)))
	span.SetStatus(codes.Ok, "memo reminder candidates listed")
	return found, nil
}

func (r *MemoRepository) MarkReminded(ctx context.Context, id uuid.UUID, at time.Time) error {
	ctx, span := r.tracer.Start(ctx, "MemoRepository.MarkReminded", trace.WithAttributes(attribute.String("memo.id", id.String())))
	defer span.End()
	tag, err := r.pool.Exec(ctx, "UPDATE memos SET reminded_at = $2 WHERE id = $1", id, at)
	if err != nil {
		return recordError(span, fmt.Errorf("failed to mark the memo reminder: %w", err))
	}
	if tag.RowsAffected() == 0 {
		return recordError(span, memo.ErrNotFound)
	}
	span.SetStatus(codes.Ok, "memo reminder marked")
	return nil
}

type DoneMemoRepository struct {
	pool   *pgxpool.Pool
	tracer trace.Tracer
}

func NewDoneMemoRepository(pool *pgxpool.Pool, tracer trace.Tracer) *DoneMemoRepository {
	return &DoneMemoRepository{pool: pool, tracer: tracer}
}

func (r *DoneMemoRepository) FindByID(ctx context.Context, id uuid.UUID) (*memo.Done, error) {
	ctx, span := r.tracer.Start(ctx, "DoneMemoRepository.FindByID", trace.WithAttributes(attribute.String("done_memo.id", id.String())))
	defer span.End()
	d, err := scanDoneMemo(r.pool.QueryRow(ctx, "SELECT "+doneMemoColumns+" FROM done_memos d WHERE d.id = $1", id))
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "done memo found")
	return d, nil
}

func (r *DoneMemoRepository) FindByOwner(ctx context.Context, ownerID, caseID uuid.UUID, limit int) ([]*memo.Done, error) {
	ctx, span := r.tracer.Start(ctx, "DoneMemoRepository.FindByOwner", trace.WithAttributes(
		attribute.String("user.id", ownerID.String()), attribute.String("case.id", caseID.String()), attribute.Int("limit", limit)))
	defer span.End()
	var limitArg any
	if limit > 0 {
		limitArg = limit
	}
	rows, err := r.pool.Query(ctx, "SELECT "+doneMemoColumns+` FROM done_memos d WHERE d.owner_id = $1 AND ($2::uuid IS NULL OR d.case_id = $2)
		ORDER BY d.done_on DESC, d.created_at DESC, d.id LIMIT $3`, ownerID, nullableID(caseID), limitArg)
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list done memos: %w", err))
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*memo.Done, error) { return scanDoneMemo(row) })
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("done_memos.count", len(found)))
	span.SetStatus(codes.Ok, "done memos listed")
	return found, nil
}

func (r *DoneMemoRepository) Delete(ctx context.Context, id uuid.UUID) error {
	ctx, span := r.tracer.Start(ctx, "DoneMemoRepository.Delete", trace.WithAttributes(attribute.String("done_memo.id", id.String())))
	defer span.End()
	tag, err := r.pool.Exec(ctx, "DELETE FROM done_memos WHERE id = $1", id)
	if err != nil {
		return recordError(span, fmt.Errorf("failed to delete done memo: %w", err))
	}
	if tag.RowsAffected() == 0 {
		return recordError(span, memo.ErrDoneNotFound)
	}
	span.SetStatus(codes.Ok, "done memo deleted")
	return nil
}

func updateMemo(ctx context.Context, tx pgx.Tx, m *memo.Memo) error {
	d, rep := m.Details(), m.Repeat()
	tag, err := tx.Exec(ctx, `UPDATE memos SET title = $2, notes = $3, repeat_unit = $4, repeat_every = $5, repeat_weekdays = $6, repeat_month_by = $7,
		repeat_ends_on = $8, repeat_count = $9, repeat_season_end = $10, start_on = $11, next_on = $12, postponed_to = $13, updated_at = $14,
		postponements = $15 WHERE id = $1`,
		m.ID(), d.Title.String(), d.Notes.String(), rep.Unit().String(), rep.Every(), repeatWeekdaysArg(&rep, m.StartOn()), rep.MonthBy().String(),
		careDateArg(rep.EndsOn()), repeatCountArg(&rep), rep.SeasonEnd().String(), m.StartOn().Time(), m.NextOn().Time(), careDateArg(m.PostponedTo()),
		m.UpdatedAt(), m.Postponements())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return memo.ErrNotFound
	}
	if _, err := tx.Exec(ctx, "DELETE FROM memo_trees WHERE memo_id = $1", m.ID()); err != nil {
		return err
	}
	return insertMemoTrees(ctx, tx, m)
}

func insertMemoTrees(ctx context.Context, tx pgx.Tx, m *memo.Memo) error {
	_, err := tx.Exec(ctx, "INSERT INTO memo_trees (memo_id, tree_id) SELECT $1, unnest($2::uuid[])", m.ID(), m.TreeIDs())
	return err
}

func insertDoneMemo(ctx context.Context, tx pgx.Tx, d *memo.Done) error {
	details := d.Details()
	_, err := tx.Exec(ctx, `INSERT INTO done_memos (id, owner_id, memo_id, title, notes, case_id, due_on, done_on, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		d.ID(), d.OwnerID(), nullableID(d.MemoID()), details.Title.String(), details.Notes.String(), nullableID(d.CaseID()), d.DueOn().Time(),
		d.DoneOn().Time(), d.CreatedAt())
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "INSERT INTO done_memo_trees (done_memo_id, tree_id) SELECT $1, unnest($2::uuid[])", d.ID(), d.TreeIDs())
	return err
}

func deleteMemo(ctx context.Context, db execer, id uuid.UUID) error {
	tag, err := db.Exec(ctx, "DELETE FROM memos WHERE id = $1", id)
	if err != nil {
		return fmt.Errorf("failed to delete memo: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return memo.ErrNotFound
	}
	return nil
}

func removeTreesFromMemos(ctx context.Context, tx pgx.Tx, query string, args ...any) error {
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to remove trees from their memos: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return fmt.Errorf("failed to remove trees from their memos: %w", err)
	}
	_, err = tx.Exec(ctx, `DELETE FROM memos m WHERE m.id = ANY($1::uuid[])
		AND NOT EXISTS (SELECT 1 FROM memo_trees mt WHERE mt.memo_id = m.id)`, ids)
	if err != nil {
		return fmt.Errorf("failed to delete the memos without trees: %w", err)
	}
	return nil
}

func removeTreeFromMemos(ctx context.Context, tx pgx.Tx, treeID uuid.UUID) error {
	return removeTreesFromMemos(ctx, tx, "DELETE FROM memo_trees WHERE tree_id = $1 RETURNING memo_id", treeID)
}

func memoWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
		switch pgErr.ConstraintName {
		case "memo_trees_tree_id_fkey", "done_memo_trees_tree_id_fkey":
			return memo.ErrInvalidTree
		case "memos_case_id_fkey", "done_memos_case_id_fkey":
			return health.ErrCaseNotFound
		}
	}
	if errors.Is(err, memo.ErrNotFound) {
		return err
	}
	return fmt.Errorf("failed to write memo: %w", err)
}

func scanMemo(row pgx.Row) (*memo.Memo, error) {
	var (
		data                memo.Data
		title, notes, unit  string
		monthBy, seasonEnd  string
		every               int
		weekdays            int16
		count               *int
		startOn, nextOn     time.Time
		postponedTo, endsOn *time.Time
		remindedAt          *time.Time
		caseID              *uuid.UUID
	)
	err := row.Scan(&data.ID, &data.OwnerID, &title, &notes, &caseID, &unit, &every, &weekdays, &monthBy, &endsOn, &count, &seasonEnd,
		&startOn, &nextOn, &postponedTo, &data.Postponements, &remindedAt, &data.CreatedAt, &data.UpdatedAt, &data.TreeIDs)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, memo.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read memo: %w", err)
	}
	invalid := func(err error) error { return fmt.Errorf("invalid stored memo %s: %w", data.ID, err) }
	if data.Details, err = scanMemoDetails(title, notes); err != nil {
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
	return memo.Restore(&data), nil
}

func scanDoneMemo(row pgx.Row) (*memo.Done, error) {
	var (
		data          memo.DoneData
		title, notes  string
		memoID        *uuid.UUID
		caseID        *uuid.UUID
		dueOn, doneOn time.Time
	)
	err := row.Scan(&data.ID, &data.OwnerID, &memoID, &title, &notes, &caseID, &dueOn, &doneOn, &data.CreatedAt, &data.TreeIDs)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, memo.ErrDoneNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read done memo: %w", err)
	}
	if data.Details, err = scanMemoDetails(title, notes); err != nil {
		return nil, fmt.Errorf("invalid stored done memo %s: %w", data.ID, err)
	}
	if memoID != nil {
		data.MemoID = *memoID
	}
	if caseID != nil {
		data.CaseID = *caseID
	}
	if len(data.TreeIDs) == 0 {
		data.TreeIDs = nil
	}
	data.DueOn, data.DoneOn = care.DateOf(dueOn), care.DateOf(doneOn)
	return memo.RestoreDone(&data), nil
}

func scanMemoDetails(title, notes string) (memo.Details, error) {
	t, err := memo.ParseTitle(title)
	if err != nil {
		return memo.Details{}, err
	}
	n, err := care.ParseNotes(notes)
	if err != nil {
		return memo.Details{}, err
	}
	return memo.Details{Title: t, Notes: n}, nil
}
