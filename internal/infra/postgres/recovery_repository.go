package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/backup"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	selectRecoveries = `SELECT owner_id, copy_day, requested_at, started_at, loaded_at, attempted_at, finished_at, failed_since, failure_reason,
		photos, missing, total FROM recoveries `
	emptyApp = `SELECT (SELECT count(*) FROM users) = 1 AND EXISTS (SELECT 1 FROM users WHERE id = $1) AND NOT EXISTS (
		SELECT 1 FROM trees UNION ALL SELECT 1 FROM photos UNION ALL SELECT 1 FROM care_applications UNION ALL SELECT 1 FROM care_schedules
		UNION ALL SELECT 1 FROM feeding_plans UNION ALL SELECT 1 FROM health_cases UNION ALL SELECT 1 FROM tree_works UNION ALL SELECT 1 FROM planned_works
		UNION ALL SELECT 1 FROM memos UNION ALL SELECT 1 FROM done_memos UNION ALL SELECT 1 FROM care_rules
		UNION ALL SELECT 1 FROM products WHERE owner_id IS NOT NULL UNION ALL SELECT 1 FROM health_problems WHERE owner_id IS NOT NULL)`
	usersTable = "users"
	treesTable = "trees"
	coverPhoto = "cover_photo_id"
)

var (
	recoveredTables = []string{
		usersTable, "species", "products", "user_products", "work_templates", treesTable, "health_problems", "health_cases", "health_case_trees", "health_observations",
		"health_case_suggestions", "diagnosis_requests", "photos", "care_applications", "care_application_products", "care_application_species",
		"care_application_trees", "care_schedules", "care_schedule_products", "care_schedule_species", "care_schedule_trees", "feeding_plans",
		"feeding_bottles", "feeding_bottle_products", "feeding_plan_weeks", "feeding_plan_marks", "tree_works", "planned_works", "planned_work_trees",
		"work_template_declines", "memos", "memo_trees", "done_memos", "done_memo_trees", "care_rules", "care_rule_species", "care_rule_products",
		"dismissed_alerts", "reminder_failures",
	}
	replacedTables  = []string{"dismissed_alerts", "reminder_failures", "user_products", "products", "species", "health_problems", "work_templates"}
	keptUserColumns = []string{"id", "email", "password_hash", "role", "created_at"}
)

type RecoveryRepository struct {
	pool   *pgxpool.Pool
	tracer trace.Tracer
}

func NewRecoveryRepository(pool *pgxpool.Pool, tracer trace.Tracer) *RecoveryRepository {
	return &RecoveryRepository{pool: pool, tracer: tracer}
}

func (r *RecoveryRepository) FindByOwner(ctx context.Context, ownerID uuid.UUID) (*backup.Recovery, error) {
	ctx, span := r.tracer.Start(ctx, "RecoveryRepository.FindByOwner", trace.WithAttributes(attribute.String("user.id", ownerID.String())))
	defer span.End()
	found, err := r.find(ctx, "WHERE owner_id = $1", ownerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "recovery searched")
	if len(found) == 0 {
		return nil, backup.ErrRecoveryNotFound
	}
	return found[0], nil
}

func (r *RecoveryRepository) FindUnfinished(ctx context.Context) ([]*backup.Recovery, error) {
	ctx, span := r.tracer.Start(ctx, "RecoveryRepository.FindUnfinished")
	defer span.End()
	found, err := r.find(ctx, "WHERE finished_at IS NULL ORDER BY owner_id")
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "recoveries listed")
	return found, nil
}

func (r *RecoveryRepository) find(ctx context.Context, where string, args ...any) ([]*backup.Recovery, error) {
	rows, err := r.pool.Query(ctx, selectRecoveries+where, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to find the recoveries: %w", err)
	}
	found, err := pgx.CollectRows(rows, scanRecovery)
	if err != nil {
		return nil, fmt.Errorf("failed to find the recoveries: %w", err)
	}
	return found, nil
}

func (r *RecoveryRepository) Empty(ctx context.Context, ownerID uuid.UUID) (bool, error) {
	ctx, span := r.tracer.Start(ctx, "RecoveryRepository.Empty", trace.WithAttributes(attribute.String("user.id", ownerID.String())))
	defer span.End()
	var empty bool
	if err := r.pool.QueryRow(ctx, emptyApp, ownerID).Scan(&empty); err != nil {
		return false, recordError(span, fmt.Errorf("failed to check if the app is empty: %w", err))
	}
	span.SetStatus(codes.Ok, "app checked")
	return empty, nil
}

func (r *RecoveryRepository) Save(ctx context.Context, rec *backup.Recovery) error {
	ctx, span := r.tracer.Start(ctx, "RecoveryRepository.Save", trace.WithAttributes(attribute.String("user.id", rec.OwnerID().String())))
	defer span.End()
	if err := saveRecovery(ctx, r.pool, rec); err != nil {
		return recordError(span, err)
	}
	span.SetStatus(codes.Ok, "recovery saved")
	return nil
}

func (r *RecoveryRepository) Load(ctx context.Context, rec *backup.Recovery, tables map[string][]json.RawMessage) error {
	ctx, span := r.tracer.Start(ctx, "RecoveryRepository.Load", trace.WithAttributes(attribute.String("user.id", rec.OwnerID().String())))
	defer span.End()
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "LOCK TABLE users, trees IN SHARE ROW EXCLUSIVE MODE"); err != nil {
			return fmt.Errorf("failed to lock the tables: %w", err)
		}
		var empty bool
		if err := tx.QueryRow(ctx, emptyApp, rec.OwnerID()).Scan(&empty); err != nil {
			return fmt.Errorf("failed to check if the app is empty: %w", err)
		}
		if !empty {
			return backup.ErrNotEmpty
		}
		if err := loadTables(ctx, tx, rec.OwnerID(), tables); err != nil {
			return err
		}
		return saveRecovery(ctx, tx, rec)
	})
	if err != nil {
		return recordError(span, err)
	}
	span.SetStatus(codes.Ok, "copy loaded")
	return nil
}

func loadTables(ctx context.Context, tx pgx.Tx, ownerID uuid.UUID, tables map[string][]json.RawMessage) error {
	for name := range tables {
		if !slices.Contains(recoveredTables, name) {
			return fmt.Errorf("unknown table %q: %w", name, backup.ErrInvalidCopy)
		}
	}
	for _, name := range replacedTables {
		if _, err := tx.Exec(ctx, "DELETE FROM "+name); err != nil {
			return fmt.Errorf("failed to empty %s: %w", name, err)
		}
	}
	for _, name := range recoveredTables {
		if err := loadTable(ctx, tx, ownerID, name, tables[name]); err != nil {
			return fmt.Errorf("failed to recover %s: %w", name, err)
		}
	}
	covers, err := json.Marshal(tables[treesTable])
	if err != nil {
		return fmt.Errorf("failed to encode the covers: %w", err)
	}
	if _, err = tx.Exec(ctx, `UPDATE trees t SET cover_photo_id = c.cover_photo_id FROM jsonb_populate_recordset(NULL::trees, $1::jsonb) c
		WHERE c.id = t.id AND c.cover_photo_id IS NOT NULL`, string(covers)); err != nil {
		return fmt.Errorf("failed to recover the covers: %w", err)
	}
	return nil
}

func loadTable(ctx context.Context, tx pgx.Tx, ownerID uuid.UUID, name string, rows []json.RawMessage) error {
	if len(rows) == 0 {
		return nil
	}
	columns, err := copiedColumns(ctx, tx, name, rows[0])
	if err != nil {
		return err
	}
	data, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	switch name {
	case usersTable:
		columns = slices.DeleteFunc(columns, func(c string) bool { return slices.Contains(keptUserColumns, c) })
		sets := make([]string, len(columns))
		for i, c := range columns {
			sets[i] = c + " = c." + c
		}
		_, err = tx.Exec(ctx, "UPDATE users u SET "+strings.Join(sets, ", ")+" FROM jsonb_populate_recordset(NULL::users, $1::jsonb) c WHERE u.id = $2", string(data), ownerID)
		return err
	case treesTable:
		columns = slices.DeleteFunc(columns, func(c string) bool { return c == coverPhoto })
	}
	list := strings.Join(columns, ", ")
	_, err = tx.Exec(ctx, "INSERT INTO "+name+" ("+list+") SELECT "+list+" FROM jsonb_populate_recordset(NULL::"+name+", $1::jsonb)", string(data))
	return err
}

func copiedColumns(ctx context.Context, tx pgx.Tx, table string, row json.RawMessage) ([]string, error) {
	var copied map[string]json.RawMessage
	if err := json.Unmarshal(row, &copied); err != nil {
		return nil, fmt.Errorf("%w: %w", backup.ErrInvalidCopy, err)
	}
	rows, err := tx.Query(ctx, `SELECT column_name::text, is_identity = 'YES' FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = $1 ORDER BY ordinal_position`, table)
	if err != nil {
		return nil, err
	}
	var (
		columns  []string
		name     string
		identity bool
	)
	if _, err = pgx.ForEachRow(rows, []any{&name, &identity}, func() error {
		if _, found := copied[name]; found && !identity {
			columns = append(columns, name)
		}
		delete(copied, name)
		return nil
	}); err != nil {
		return nil, err
	}
	for unknown := range copied {
		return nil, fmt.Errorf("unknown column %q: %w", unknown, backup.ErrInvalidCopy)
	}
	return columns, nil
}

func saveRecovery(ctx context.Context, db execer, rec *backup.Recovery) error {
	d := rec.Data()
	_, err := db.Exec(ctx, `INSERT INTO recoveries (owner_id, copy_day, requested_at, started_at, loaded_at, attempted_at, finished_at, failed_since,
			failure_reason, photos, missing, total) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		ON CONFLICT (owner_id) DO UPDATE SET copy_day = excluded.copy_day, requested_at = excluded.requested_at, started_at = excluded.started_at,
			loaded_at = excluded.loaded_at, attempted_at = excluded.attempted_at, finished_at = excluded.finished_at, failed_since = excluded.failed_since,
			failure_reason = excluded.failure_reason, photos = excluded.photos, missing = excluded.missing, total = excluded.total`,
		d.OwnerID, d.Copy, optionalTime(d.RequestedAt), optionalTime(d.StartedAt), optionalTime(d.LoadedAt), optionalTime(d.AttemptedAt),
		optionalTime(d.FinishedAt), optionalTime(d.FailedSince), string(d.Reason), d.Recovered.Photos, d.Recovered.Missing, d.Recovered.Total)
	if err != nil {
		return fmt.Errorf("failed to save the recovery: %w", err)
	}
	return nil
}

func scanRecovery(row pgx.CollectableRow) (*backup.Recovery, error) {
	var (
		d                                                         backup.RecoveryData
		requested, started, loaded, attempted, finished, failedAt *time.Time
	)
	err := row.Scan(&d.OwnerID, &d.Copy, &requested, &started, &loaded, &attempted, &finished, &failedAt, &d.Reason,
		&d.Recovered.Photos, &d.Recovered.Missing, &d.Recovered.Total)
	if err != nil {
		return nil, err
	}
	d.RequestedAt, d.StartedAt, d.LoadedAt = timeOf(requested), timeOf(started), timeOf(loaded)
	d.AttemptedAt, d.FinishedAt, d.FailedSince = timeOf(attempted), timeOf(finished), timeOf(failedAt)
	return backup.RestoreRecovery(&d), nil
}
