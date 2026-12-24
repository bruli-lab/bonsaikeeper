package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/alert"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	alertScheduleTasks = `SELECT s.id, COALESCE(s.postponed_to, s.next_on),
		COALESCE((SELECT string_agg(p.name, ' + ' ORDER BY sp.position) FROM care_schedule_products sp JOIN products p ON p.id = sp.product_id
			WHERE sp.schedule_id = s.id), ''),
		COALESCE(
			(SELECT string_agg(t.name, ', ' ORDER BY t.name) FROM care_schedule_trees st JOIN trees t ON t.id = st.tree_id WHERE st.schedule_id = s.id),
			(SELECT string_agg(CASE WHEN $3 = 'en' THEN sp.name_en ELSE sp.name_ca END, ', ' ORDER BY 1)
				FROM care_schedule_species ss JOIN species sp ON sp.id = ss.species_id WHERE ss.schedule_id = s.id),
			''), s.postponements
		FROM care_schedules s
		WHERE s.owner_id = $1 AND NOT s.paused AND (COALESCE(s.postponed_to, s.next_on) <= $2 OR s.postponements > 0)`
	alertWorkTasks = `SELECT p.id, p.due_on, p.kind,
		COALESCE((SELECT string_agg(t.name, ', ' ORDER BY t.name) FROM planned_work_trees pt JOIN trees t ON t.id = pt.tree_id AND t.deleted_at IS NULL
			WHERE pt.planned_work_id = p.id AND NOT pt.done), ''), p.postponements
		FROM planned_works p WHERE p.owner_id = $1 AND (p.due_on <= $2 OR p.postponements > 0)`
	alertMemoTasks = `SELECT m.id, COALESCE(m.postponed_to, m.next_on), m.title,
		COALESCE((SELECT string_agg(t.name, ', ' ORDER BY t.name) FROM memo_trees mt JOIN trees t ON t.id = mt.tree_id AND t.deleted_at IS NULL
			WHERE mt.memo_id = m.id), ''), m.postponements
		FROM memos m WHERE m.owner_id = $1 AND (COALESCE(m.postponed_to, m.next_on) <= $2 OR m.postponements > 0)`
	alertWirings = `SELECT t.id, t.name, w.on
		FROM trees t
		JOIN LATERAL (SELECT max(done_on) AS on FROM tree_works WHERE tree_id = t.id AND kind = 'wiring_on') w ON w.on IS NOT NULL
		WHERE t.owner_id = $1 AND t.status = 'active' AND t.deleted_at IS NULL
			AND NOT EXISTS (SELECT 1 FROM tree_works o WHERE o.tree_id = t.id AND o.kind = 'wiring_off' AND o.done_on >= w.on)`
	alertCases = `SELECT c.id,
		COALESCE(CASE WHEN $2 = 'en' THEN hp.name_en ELSE hp.name_ca END, c.problem_name),
		COALESCE((SELECT string_agg(t.name, ', ' ORDER BY ct.position) FROM health_case_trees ct JOIN trees t ON t.id = ct.tree_id
			WHERE ct.case_id = c.id), ''),
		GREATEST(c.noticed_on, (SELECT max(observed_on) FROM health_observations WHERE case_id = c.id)),
		EXISTS (SELECT 1 FROM care_schedules WHERE case_id = c.id) OR EXISTS (SELECT 1 FROM planned_works WHERE case_id = c.id),
		GREATEST((SELECT max(applied_on) FROM care_applications WHERE case_id = c.id), (SELECT max(done_on) FROM tree_works WHERE case_id = c.id))
		FROM health_cases c LEFT JOIN health_problems hp ON hp.id = c.problem_id
		WHERE c.owner_id = $1 AND c.closed_on IS NULL`
	alertTrees = `SELECT t.id, t.name, (t.created_at AT TIME ZONE u.timezone)::date,
		GREATEST(
			(SELECT max(a.applied_on) FROM care_application_trees at JOIN care_applications a ON a.id = at.application_id
				WHERE at.tree_id = t.id AND a.applied_on <= $2),
			(SELECT max(done_on) FROM tree_works WHERE tree_id = t.id)),
		(SELECT max(taken_on) FROM photos WHERE tree_id = t.id)
		FROM trees t JOIN users u ON u.id = t.owner_id
		WHERE t.owner_id = $1 AND t.status = 'active' AND t.deleted_at IS NULL`
	alertUsualWorks = `SELECT t.id, t.name, (t.created_at AT TIME ZONE u.timezone)::date, count(*)
		FROM trees t JOIN users u ON u.id = t.owner_id JOIN species sp ON sp.id = t.species_id
		JOIN work_templates wt ON lower(sp.scientific_name) = lower(wt.scope) OR lower(sp.scientific_name) LIKE lower(wt.scope) || ' %'
		WHERE t.owner_id = $1 AND t.status = 'active' AND t.deleted_at IS NULL
			AND NOT EXISTS (SELECT 1 FROM planned_works p JOIN planned_work_trees pt ON pt.planned_work_id = p.id
				WHERE p.template_id = wt.id AND pt.tree_id = t.id)
			AND NOT EXISTS (SELECT 1 FROM work_template_declines d WHERE d.owner_id = t.owner_id AND d.tree_id = t.id AND d.template_id = wt.id)
		GROUP BY t.id, t.name, t.created_at, u.timezone
		ORDER BY t.name, t.id`
	alertReminderFailures = `SELECT f.owner_id, f.reason, (f.failed_since AT TIME ZONE u.timezone)::date
		FROM reminder_failures f JOIN users u ON u.id = f.owner_id
		WHERE f.owner_id = $1 AND f.topic = u.ntfy_topic`
	alertBackupFailures = `SELECT b.owner_id, b.failure_reason, (b.failed_since AT TIME ZONE u.timezone)::date
		FROM backups b JOIN users u ON u.id = b.owner_id
		WHERE b.owner_id = $1 AND b.failed_since IS NOT NULL`
)

type AlertRepository struct {
	pool   *pgxpool.Pool
	tracer trace.Tracer
}

func NewAlertRepository(pool *pgxpool.Pool, tracer trace.Tracer) *AlertRepository {
	return &AlertRepository{pool: pool, tracer: tracer}
}

func (r *AlertRepository) Facts(ctx context.Context, ownerID uuid.UUID, today care.Date, locale string) (*alert.Facts, error) {
	ctx, span := r.tracer.Start(ctx, "AlertRepository.Facts", trace.WithAttributes(attribute.String("user.id", ownerID.String())))
	defer span.End()
	day := today.Time()
	facts := &alert.Facts{}
	var err error
	if facts.Tasks, err = collect(ctx, r.pool, alertScheduleTasks, scanScheduleTask, ownerID, day, locale); err != nil {
		return nil, recordError(span, err)
	}
	works, err := collect(ctx, r.pool, alertWorkTasks, scanWorkTask, ownerID, day)
	if err != nil {
		return nil, recordError(span, err)
	}
	facts.Tasks = append(facts.Tasks, works...)
	memos, err := collect(ctx, r.pool, alertMemoTasks, scanMemoTask, ownerID, day)
	if err != nil {
		return nil, recordError(span, err)
	}
	facts.Tasks = append(facts.Tasks, memos...)
	if facts.Wirings, err = collect(ctx, r.pool, alertWirings, scanWiring, ownerID); err != nil {
		return nil, recordError(span, err)
	}
	if facts.Cases, err = collect(ctx, r.pool, alertCases, scanOpenCase, ownerID, locale); err != nil {
		return nil, recordError(span, err)
	}
	if facts.Trees, err = collect(ctx, r.pool, alertTrees, scanTreeActivity, ownerID, day); err != nil {
		return nil, recordError(span, err)
	}
	if facts.UsualWorks, err = collect(ctx, r.pool, alertUsualWorks, scanUsualWorks, ownerID); err != nil {
		return nil, recordError(span, err)
	}
	if facts.Failures, err = collect(ctx, r.pool, alertReminderFailures, scanReminderFailure, ownerID); err != nil {
		return nil, recordError(span, err)
	}
	if facts.Backups, err = collect(ctx, r.pool, alertBackupFailures, scanBackupFailure, ownerID); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "alert facts read")
	return facts, nil
}

func collect[T any](ctx context.Context, pool *pgxpool.Pool, sql string, scan func(pgx.CollectableRow) (T, error), args ...any) ([]T, error) {
	rows, err := pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to read alert facts: %w", err)
	}
	found, err := pgx.CollectRows(rows, scan)
	if err != nil {
		return nil, fmt.Errorf("failed to read alert facts: %w", err)
	}
	return found, nil
}

func scanScheduleTask(row pgx.CollectableRow) (alert.Task, error) {
	var (
		t   alert.Task
		due time.Time
	)
	err := row.Scan(&t.ID, &due, &t.Label, &t.Trees, &t.Postponements)
	t.DueOn = care.DateOf(due)
	return t, err
}

func scanWorkTask(row pgx.CollectableRow) (alert.Task, error) {
	var (
		t   alert.Task
		due time.Time
	)
	err := row.Scan(&t.ID, &due, &t.Label, &t.Trees, &t.Postponements)
	t.DueOn, t.Work = care.DateOf(due), true
	return t, err
}

func scanMemoTask(row pgx.CollectableRow) (alert.Task, error) {
	var (
		t   alert.Task
		due time.Time
	)
	err := row.Scan(&t.ID, &due, &t.Label, &t.Trees, &t.Postponements)
	t.DueOn, t.Memo = care.DateOf(due), true
	return t, err
}

func scanWiring(row pgx.CollectableRow) (alert.Wiring, error) {
	var (
		w  alert.Wiring
		on time.Time
	)
	err := row.Scan(&w.TreeID, &w.Tree, &on)
	w.On = care.DateOf(on)
	return w, err
}

func scanOpenCase(row pgx.CollectableRow) (alert.OpenCase, error) {
	var (
		c         alert.OpenCase
		news      time.Time
		treatment *time.Time
	)
	err := row.Scan(&c.ID, &c.Name, &c.Trees, &news, &c.Pending, &treatment)
	c.LastNews = care.DateOf(news)
	c.LastTreatment = optionalDate(treatment)
	return c, err
}

func scanTreeActivity(row pgx.CollectableRow) (alert.TreeActivity, error) {
	var (
		a               alert.TreeActivity
		since           time.Time
		lastCare, photo *time.Time
	)
	err := row.Scan(&a.ID, &a.Name, &since, &lastCare, &photo)
	a.Since = care.DateOf(since)
	a.LastCare, a.LastPhoto = optionalDate(lastCare), optionalDate(photo)
	return a, err
}

func scanUsualWorks(row pgx.CollectableRow) (alert.UsualWorksToPlan, error) {
	var (
		u     alert.UsualWorksToPlan
		since time.Time
	)
	err := row.Scan(&u.TreeID, &u.Tree, &since, &u.Count)
	u.Since = care.DateOf(since)
	return u, err
}

func scanReminderFailure(row pgx.CollectableRow) (alert.ReminderFailure, error) {
	var (
		f     alert.ReminderFailure
		since time.Time
	)
	err := row.Scan(&f.OwnerID, &f.Reason, &since)
	f.Since = care.DateOf(since)
	return f, err
}

func scanBackupFailure(row pgx.CollectableRow) (alert.BackupFailure, error) {
	var (
		f     alert.BackupFailure
		since time.Time
	)
	err := row.Scan(&f.OwnerID, &f.Reason, &since)
	f.Since = care.DateOf(since)
	return f, err
}

func optionalDate(t *time.Time) care.Date {
	if t == nil {
		return care.Date{}
	}
	return care.DateOf(*t)
}

type DismissedAlertRepository struct {
	pool   *pgxpool.Pool
	tracer trace.Tracer
}

func NewDismissedAlertRepository(pool *pgxpool.Pool, tracer trace.Tracer) *DismissedAlertRepository {
	return &DismissedAlertRepository{pool: pool, tracer: tracer}
}

func (r *DismissedAlertRepository) FindByOwner(ctx context.Context, ownerID uuid.UUID) ([]string, error) {
	ctx, span := r.tracer.Start(ctx, "DismissedAlertRepository.FindByOwner", trace.WithAttributes(attribute.String("user.id", ownerID.String())))
	defer span.End()
	rows, err := r.pool.Query(ctx, "SELECT fingerprint FROM dismissed_alerts WHERE owner_id = $1 ORDER BY fingerprint", ownerID)
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list dismissed alerts: %w", err))
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list dismissed alerts: %w", err))
	}
	span.SetStatus(codes.Ok, "dismissed alerts listed")
	return found, nil
}

func (r *DismissedAlertRepository) Add(ctx context.Context, ownerID uuid.UUID, fingerprint string, at time.Time) error {
	ctx, span := r.tracer.Start(ctx, "DismissedAlertRepository.Add", trace.WithAttributes(attribute.String("user.id", ownerID.String())))
	defer span.End()
	_, err := r.pool.Exec(ctx, `INSERT INTO dismissed_alerts (owner_id, fingerprint, dismissed_at) VALUES ($1, $2, $3)
		ON CONFLICT (owner_id, fingerprint) DO NOTHING`, ownerID, fingerprint, at)
	if err != nil {
		return recordError(span, fmt.Errorf("failed to dismiss the alert: %w", err))
	}
	span.SetStatus(codes.Ok, "alert dismissed")
	return nil
}

func (r *DismissedAlertRepository) Delete(ctx context.Context, ownerID uuid.UUID, fingerprint string) error {
	ctx, span := r.tracer.Start(ctx, "DismissedAlertRepository.Delete", trace.WithAttributes(attribute.String("user.id", ownerID.String())))
	defer span.End()
	if _, err := r.pool.Exec(ctx, "DELETE FROM dismissed_alerts WHERE owner_id = $1 AND fingerprint = $2", ownerID, fingerprint); err != nil {
		return recordError(span, fmt.Errorf("failed to restore the alert: %w", err))
	}
	span.SetStatus(codes.Ok, "alert restored")
	return nil
}

func (r *DismissedAlertRepository) Prune(ctx context.Context, ownerID uuid.UUID, keep []string) error {
	ctx, span := r.tracer.Start(ctx, "DismissedAlertRepository.Prune", trace.WithAttributes(attribute.String("user.id", ownerID.String())))
	defer span.End()
	if _, err := r.pool.Exec(ctx, "DELETE FROM dismissed_alerts WHERE owner_id = $1 AND NOT (fingerprint = ANY($2))", ownerID, keep); err != nil {
		return recordError(span, fmt.Errorf("failed to prune dismissed alerts: %w", err))
	}
	span.SetStatus(codes.Ok, "dismissed alerts pruned")
	return nil
}
