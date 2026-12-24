package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/rule"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const ruleSelect = `SELECT r.id, r.owner_id, r.trigger_kind, r.title, r.all_species, r.months, r.method, r.notes, r.created_at, r.updated_at,
	r.replaces_product_id, r.problem_id,
	ARRAY(SELECT s.species_id FROM care_rule_species s WHERE s.rule_id = r.id ORDER BY s.species_id),
	ARRAY(SELECT p.product_id FROM care_rule_products p WHERE p.rule_id = r.id ORDER BY p.position),
	ARRAY(SELECT p.dose FROM care_rule_products p WHERE p.rule_id = r.id ORDER BY p.position)
	FROM care_rules r`

type RuleRepository struct {
	pool   *pgxpool.Pool
	tracer trace.Tracer
}

func NewRuleRepository(pool *pgxpool.Pool, tracer trace.Tracer) *RuleRepository {
	return &RuleRepository{pool: pool, tracer: tracer}
}

func (r *RuleRepository) FindByID(ctx context.Context, id uuid.UUID) (*rule.Rule, error) {
	ctx, span := r.tracer.Start(ctx, "RuleRepository.FindByID", trace.WithAttributes(attribute.String("rule.id", id.String())))
	defer span.End()
	found, err := scanRule(r.pool.QueryRow(ctx, ruleSelect+" WHERE r.id = $1", id))
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "rule found")
	return found, nil
}

func (r *RuleRepository) FindByOwner(ctx context.Context, ownerID uuid.UUID) ([]*rule.Rule, error) {
	ctx, span := r.tracer.Start(ctx, "RuleRepository.FindByOwner", trace.WithAttributes(attribute.String("user.id", ownerID.String())))
	defer span.End()
	rows, err := r.pool.Query(ctx, ruleSelect+" WHERE r.owner_id = $1 ORDER BY r.created_at, r.id", ownerID)
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list rules: %w", err))
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*rule.Rule, error) { return scanRule(row) })
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("rules.count", len(found)))
	span.SetStatus(codes.Ok, "rules listed")
	return found, nil
}

func (r *RuleRepository) Add(ctx context.Context, added *rule.Rule) error {
	ctx, span := r.tracer.Start(ctx, "RuleRepository.Add", trace.WithAttributes(attribute.String("rule.id", added.ID().String())))
	defer span.End()
	d := added.Details()
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO care_rules (id, owner_id, trigger_kind, title, all_species, months, method, notes, created_at, updated_at, replaces_product_id, problem_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
			added.ID(), added.OwnerID(), d.Trigger.String(), d.Title.String(), d.AllSpecies, monthsArg(d.Months), d.Method.String(), d.Notes.String(),
			added.CreatedAt(), added.UpdatedAt(), nullableID(d.ReplacesID), nullableID(d.ProblemID),
		)
		if err != nil {
			return err
		}
		return insertRuleTargets(ctx, tx, added.ID(), &d)
	})
	if err != nil {
		return recordError(span, ruleWriteError(err))
	}
	span.SetStatus(codes.Ok, "rule added")
	return nil
}

func (r *RuleRepository) Update(ctx context.Context, updated *rule.Rule) error {
	ctx, span := r.tracer.Start(ctx, "RuleRepository.Update", trace.WithAttributes(attribute.String("rule.id", updated.ID().String())))
	defer span.End()
	d := updated.Details()
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			`UPDATE care_rules SET trigger_kind = $2, title = $3, all_species = $4, months = $5, method = $6, notes = $7, updated_at = $8,
				replaces_product_id = $9, problem_id = $10 WHERE id = $1`,
			updated.ID(), d.Trigger.String(), d.Title.String(), d.AllSpecies, monthsArg(d.Months), d.Method.String(), d.Notes.String(), updated.UpdatedAt(),
			nullableID(d.ReplacesID), nullableID(d.ProblemID),
		)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return rule.ErrNotFound
		}
		if _, err = tx.Exec(ctx, "DELETE FROM care_rule_species WHERE rule_id = $1", updated.ID()); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "DELETE FROM care_rule_products WHERE rule_id = $1", updated.ID()); err != nil {
			return err
		}
		return insertRuleTargets(ctx, tx, updated.ID(), &d)
	})
	if err != nil {
		return recordError(span, ruleWriteError(err))
	}
	span.SetStatus(codes.Ok, "rule updated")
	return nil
}

func (r *RuleRepository) Delete(ctx context.Context, id uuid.UUID) error {
	ctx, span := r.tracer.Start(ctx, "RuleRepository.Delete", trace.WithAttributes(attribute.String("rule.id", id.String())))
	defer span.End()
	tag, err := r.pool.Exec(ctx, "DELETE FROM care_rules WHERE id = $1", id)
	if err != nil {
		return recordError(span, fmt.Errorf("failed to delete rule: %w", err))
	}
	if tag.RowsAffected() == 0 {
		return recordError(span, rule.ErrNotFound)
	}
	span.SetStatus(codes.Ok, "rule deleted")
	return nil
}

func insertRuleTargets(ctx context.Context, tx pgx.Tx, id uuid.UUID, d *rule.Details) error {
	if _, err := tx.Exec(ctx, "INSERT INTO care_rule_species (rule_id, species_id) SELECT $1, unnest($2::uuid[])", id, d.SpeciesIDs); err != nil {
		return err
	}
	return insertProducts(ctx, tx, "care_rule_products", "rule_id", id, d.Products)
}

func ruleWriteError(err error) error {
	if errors.Is(err, rule.ErrNotFound) {
		return err
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
		switch pgErr.ConstraintName {
		case "care_rules_problem_id_fkey":
			return health.ErrProblemNotFound
		case "care_rule_products_product_id_fkey", "care_rules_replaces_product_id_fkey":
			return care.ErrInvalidProduct
		case "care_rule_species_species_id_fkey":
			return care.ErrInvalidSpecies
		}
	}
	return fmt.Errorf("failed to write rule: %w", err)
}

func monthsArg(months rule.Months) []int16 {
	list := months.List()
	out := make([]int16, 0, len(list))
	for _, m := range list {
		out = append(out, int16(m))
	}
	return out
}

func scanRule(row pgx.Row) (*rule.Rule, error) {
	var (
		data                          rule.Data
		trigger, title, method, notes string
		months                        []int16
		productIDs                    []uuid.UUID
		doses                         []string
		createdAt, updatedAt          time.Time
		replaces, problem             *uuid.UUID
	)
	d := &data.Details
	err := row.Scan(
		&data.ID, &data.OwnerID, &trigger, &title, &d.AllSpecies, &months, &method, &notes, &createdAt, &updatedAt, &replaces, &problem,
		&d.SpeciesIDs, &productIDs, &doses,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, rule.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read rule: %w", err)
	}
	invalid := func(err error) error { return fmt.Errorf("invalid stored rule %s: %w", data.ID, err) }
	if replaces != nil {
		d.ReplacesID = *replaces
	}
	if problem != nil {
		d.ProblemID = *problem
	}
	if d.Trigger, err = rule.ParseTrigger(trigger); err != nil {
		return nil, invalid(err)
	}
	if d.Title, err = rule.ParseTitle(title); err != nil {
		return nil, invalid(err)
	}
	stored := make([]int, 0, len(months))
	for _, m := range months {
		stored = append(stored, int(m))
	}
	if d.Months, err = rule.NewMonths(stored...); err != nil {
		return nil, invalid(err)
	}
	if d.Notes, err = care.ParseNotes(notes); err != nil {
		return nil, invalid(err)
	}
	if d.Products, err = scanProducts(productIDs, doses); err != nil {
		return nil, invalid(err)
	}
	if method != "" {
		var parsed product.Method
		if parsed, err = care.ParseMethod(method); err != nil {
			return nil, invalid(err)
		}
		d.Method = parsed
	}
	data.CreatedAt, data.UpdatedAt = createdAt, updatedAt
	return rule.Restore(&data), nil
}
