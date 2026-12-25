package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

type exportTable struct {
	name  string
	query string
}

var exportTables = []exportTable{
	{name: "users", query: "SELECT to_jsonb(t) - 'password_hash' FROM users t WHERE t.id = $1"},
	{name: "species", query: "SELECT to_jsonb(t) FROM species t WHERE $1::uuid IS NOT NULL ORDER BY 1"},
	{name: "products", query: "SELECT to_jsonb(t) FROM products t WHERE t.owner_id IS NULL OR t.owner_id = $1 ORDER BY 1"},
	{name: "user_products", query: "SELECT to_jsonb(t) FROM user_products t WHERE t.user_id = $1 ORDER BY 1"},
	{name: "trees", query: "SELECT to_jsonb(t) FROM trees t WHERE t.owner_id = $1 ORDER BY 1"},
	{name: "photos", query: "SELECT to_jsonb(t) FROM photos t WHERE t.owner_id = $1 ORDER BY 1"},
	{name: "care_applications", query: "SELECT to_jsonb(t) FROM care_applications t WHERE t.owner_id = $1 ORDER BY 1"},
	{name: "care_application_products", query: `SELECT to_jsonb(t) FROM care_application_products t
		JOIN care_applications p ON p.id = t.application_id WHERE p.owner_id = $1 ORDER BY 1`},
	{name: "care_application_species", query: `SELECT to_jsonb(t) FROM care_application_species t
		JOIN care_applications p ON p.id = t.application_id WHERE p.owner_id = $1 ORDER BY 1`},
	{name: "care_application_trees", query: `SELECT to_jsonb(t) FROM care_application_trees t
		JOIN care_applications p ON p.id = t.application_id WHERE p.owner_id = $1 ORDER BY 1`},
	{name: "care_schedules", query: "SELECT to_jsonb(t) FROM care_schedules t WHERE t.owner_id = $1 ORDER BY 1"},
	{name: "care_schedule_products", query: `SELECT to_jsonb(t) FROM care_schedule_products t
		JOIN care_schedules p ON p.id = t.schedule_id WHERE p.owner_id = $1 ORDER BY 1`},
	{name: "care_schedule_species", query: `SELECT to_jsonb(t) FROM care_schedule_species t
		JOIN care_schedules p ON p.id = t.schedule_id WHERE p.owner_id = $1 ORDER BY 1`},
	{name: "care_schedule_trees", query: `SELECT to_jsonb(t) FROM care_schedule_trees t
		JOIN care_schedules p ON p.id = t.schedule_id WHERE p.owner_id = $1 ORDER BY 1`},
	{name: "feeding_plans", query: "SELECT to_jsonb(t) FROM feeding_plans t WHERE t.owner_id = $1 ORDER BY 1"},
	{name: "feeding_bottles", query: "SELECT to_jsonb(t) FROM feeding_bottles t JOIN feeding_plans p ON p.id = t.plan_id WHERE p.owner_id = $1 ORDER BY 1"},
	{name: "feeding_bottle_products", query: `SELECT to_jsonb(t) FROM feeding_bottle_products t
		JOIN feeding_bottles b ON b.id = t.bottle_id
		JOIN feeding_plans p ON p.id = b.plan_id WHERE p.owner_id = $1 ORDER BY 1`},
	{name: "feeding_plan_weeks", query: "SELECT to_jsonb(t) FROM feeding_plan_weeks t JOIN feeding_plans p ON p.id = t.plan_id WHERE p.owner_id = $1 ORDER BY 1"},
	{name: "feeding_plan_marks", query: "SELECT to_jsonb(t) FROM feeding_plan_marks t JOIN feeding_plans p ON p.id = t.plan_id WHERE p.owner_id = $1 ORDER BY 1"},
	{name: "health_problems", query: "SELECT to_jsonb(t) FROM health_problems t WHERE t.owner_id IS NULL OR t.owner_id = $1 ORDER BY 1"},
	{name: "health_cases", query: "SELECT to_jsonb(t) FROM health_cases t WHERE t.owner_id = $1 ORDER BY 1"},
	{name: "health_case_trees", query: "SELECT to_jsonb(t) FROM health_case_trees t JOIN health_cases p ON p.id = t.case_id WHERE p.owner_id = $1 ORDER BY 1"},
	{name: "health_observations", query: "SELECT to_jsonb(t) FROM health_observations t JOIN health_cases p ON p.id = t.case_id WHERE p.owner_id = $1 ORDER BY 1"},
	{name: "health_case_suggestions", query: "SELECT to_jsonb(t) FROM health_case_suggestions t WHERE t.owner_id = $1 ORDER BY 1"},
	{name: "diagnosis_requests", query: "SELECT to_jsonb(t) FROM diagnosis_requests t WHERE t.owner_id = $1 ORDER BY 1"},
	{name: "tree_works", query: "SELECT to_jsonb(t) FROM tree_works t WHERE t.owner_id = $1 ORDER BY 1"},
	{name: "planned_works", query: "SELECT to_jsonb(t) FROM planned_works t WHERE t.owner_id = $1 ORDER BY 1"},
	{name: "planned_work_trees", query: `SELECT to_jsonb(t) FROM planned_work_trees t
		JOIN planned_works p ON p.id = t.planned_work_id WHERE p.owner_id = $1 ORDER BY 1`},
	{name: "work_templates", query: "SELECT to_jsonb(t) FROM work_templates t WHERE $1::uuid IS NOT NULL ORDER BY 1"},
	{name: "work_template_declines", query: "SELECT to_jsonb(t) FROM work_template_declines t WHERE t.owner_id = $1 ORDER BY 1"},
	{name: "memos", query: "SELECT to_jsonb(t) FROM memos t WHERE t.owner_id = $1 ORDER BY 1"},
	{name: "memo_trees", query: "SELECT to_jsonb(t) FROM memo_trees t JOIN memos p ON p.id = t.memo_id WHERE p.owner_id = $1 ORDER BY 1"},
	{name: "done_memos", query: "SELECT to_jsonb(t) FROM done_memos t WHERE t.owner_id = $1 ORDER BY 1"},
	{name: "done_memo_trees", query: "SELECT to_jsonb(t) FROM done_memo_trees t JOIN done_memos p ON p.id = t.done_memo_id WHERE p.owner_id = $1 ORDER BY 1"},
	{name: "care_rules", query: "SELECT to_jsonb(t) FROM care_rules t WHERE t.owner_id = $1 ORDER BY 1"},
	{name: "care_rule_species", query: "SELECT to_jsonb(t) FROM care_rule_species t JOIN care_rules p ON p.id = t.rule_id WHERE p.owner_id = $1 ORDER BY 1"},
	{name: "care_rule_products", query: "SELECT to_jsonb(t) FROM care_rule_products t JOIN care_rules p ON p.id = t.rule_id WHERE p.owner_id = $1 ORDER BY 1"},
	{name: "dismissed_alerts", query: "SELECT to_jsonb(t) FROM dismissed_alerts t WHERE t.owner_id = $1 ORDER BY 1"},
	{name: "reminder_failures", query: "SELECT to_jsonb(t) FROM reminder_failures t WHERE t.owner_id = $1 ORDER BY 1"},
}

type ExportReader struct {
	pool   *pgxpool.Pool
	tracer trace.Tracer
}

func NewExportReader(pool *pgxpool.Pool, tracer trace.Tracer) *ExportReader {
	return &ExportReader{pool: pool, tracer: tracer}
}

func (r *ExportReader) Schema(ctx context.Context) (int64, error) {
	ctx, span := r.tracer.Start(ctx, "ExportReader.Schema")
	defer span.End()
	var version int64
	if err := r.pool.QueryRow(ctx, "SELECT version FROM schema_migrations").Scan(&version); err != nil {
		return 0, recordError(span, fmt.Errorf("failed to read the version of the database: %w", err))
	}
	span.SetStatus(codes.Ok, "version read")
	return version, nil
}

func (r *ExportReader) Tables(ctx context.Context, ownerID uuid.UUID) (map[string][]json.RawMessage, error) {
	ctx, span := r.tracer.Start(ctx, "ExportReader.Tables", trace.WithAttributes(attribute.String("user.id", ownerID.String())))
	defer span.End()
	tables := make(map[string][]json.RawMessage, len(exportTables))
	snapshot := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, r.pool, snapshot, func(tx pgx.Tx) error {
		for _, t := range exportTables {
			rows, err := tx.Query(ctx, t.query, ownerID)
			if err != nil {
				return fmt.Errorf("failed to export %s: %w", t.name, err)
			}
			found, err := pgx.CollectRows(rows, pgx.RowTo[json.RawMessage])
			if err != nil {
				return fmt.Errorf("failed to export %s: %w", t.name, err)
			}
			tables[t.name] = found
		}
		return nil
	})
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "tables exported")
	return tables, nil
}
