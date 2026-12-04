package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

type WorkTemplateRepository struct {
	pool   *pgxpool.Pool
	tracer trace.Tracer
}

func NewWorkTemplateRepository(pool *pgxpool.Pool, tracer trace.Tracer) *WorkTemplateRepository {
	return &WorkTemplateRepository{pool: pool, tracer: tracer}
}

func (r *WorkTemplateRepository) FindAll(ctx context.Context) ([]*work.Template, error) {
	ctx, span := r.tracer.Start(ctx, "WorkTemplateRepository.FindAll")
	defer span.End()
	rows, err := r.pool.Query(ctx, `SELECT id, scope, name_ca, name_en, kind, from_month, from_day, to_month, to_day,
		description_ca, description_en, position FROM work_templates ORDER BY scope, position, id`)
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list work templates: %w", err))
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*work.Template, error) {
		var (
			d                                  work.TemplateData
			kind                               string
			fromMonth, fromDay, toMonth, toDay int16
		)
		if err := row.Scan(&d.ID, &d.Scope, &d.NameCa, &d.NameEn, &kind, &fromMonth, &fromDay, &toMonth, &toDay,
			&d.DescriptionCa, &d.DescriptionEn, &d.Position); err != nil {
			return nil, fmt.Errorf("failed to scan work template: %w", err)
		}
		d.Kind = work.Kind(kind)
		d.From = work.MonthDay{Month: time.Month(fromMonth), Day: int(fromDay)}
		d.To = work.MonthDay{Month: time.Month(toMonth), Day: int(toDay)}
		return work.RestoreTemplate(&d), nil
	})
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("work_templates.count", len(found)))
	span.SetStatus(codes.Ok, "work templates listed")
	return found, nil
}
