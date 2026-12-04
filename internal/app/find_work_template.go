package app

import (
	"context"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const FindWorkTemplateQueryName = "find_work_template"

type FindWorkTemplateQuery struct {
	ID     uuid.UUID
	Locale string
}

func (FindWorkTemplateQuery) Name() string {
	return FindWorkTemplateQueryName
}

type FindWorkTemplate struct {
	templates WorkTemplateRepository
	tracer    trace.Tracer
}

func (f *FindWorkTemplate) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := f.tracer.Start(ctx, "FindWorkTemplate")
	defer span.End()
	q, ok := query.(FindWorkTemplateQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(FindWorkTemplateQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("work_template.id", q.ID.String()))
	t, err := findTemplate(ctx, f.templates, q.ID)
	if err != nil {
		return nil, recordError(span, err)
	}
	v := workTemplateViewOf(t, q.Locale, care.Date{})
	span.SetStatus(codes.Ok, "work template found")
	return v, nil
}

func NewFindWorkTemplate(templates WorkTemplateRepository, tracer trace.Tracer) *FindWorkTemplate {
	return &FindWorkTemplate{templates: templates, tracer: tracer}
}
