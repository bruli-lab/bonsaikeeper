package app

import (
	"context"
	"slices"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const ListWorkTemplatesQueryName = "list_work_templates"

type ListWorkTemplatesQuery struct {
	OwnerID uuid.UUID
	TreeID  uuid.UUID
	Locale  string
	At      time.Time
}

func (ListWorkTemplatesQuery) Name() string {
	return ListWorkTemplatesQueryName
}

type ListWorkTemplates struct {
	users     UserRepository
	trees     TreeRepository
	species   SpeciesRepository
	planned   PlannedWorkRepository
	templates WorkTemplateRepository
	tracer    trace.Tracer
}

func (l *ListWorkTemplates) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := l.tracer.Start(ctx, "ListWorkTemplates")
	defer span.End()
	q, ok := query.(ListWorkTemplatesQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(ListWorkTemplatesQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("user.id", q.OwnerID.String()), attribute.String("tree.id", q.TreeID.String()))
	t, err := findOwnTree(ctx, l.trees, q.TreeID, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if !t.IsActive() {
		span.SetStatus(codes.Ok, "inactive tree")
		return []WorkTemplateView{}, nil
	}
	s, err := l.species.FindByID(ctx, t.Details().SpeciesID)
	if err != nil {
		return nil, recordError(span, err)
	}
	all, err := l.templates.FindAll(ctx)
	if err != nil {
		return nil, recordError(span, err)
	}
	now, err := ownerNow(ctx, l.users, q.OwnerID, q.At)
	if err != nil {
		return nil, recordError(span, err)
	}
	planned, err := l.planned.FindByOwner(ctx, q.OwnerID, uuid.Nil)
	if err != nil {
		return nil, recordError(span, err)
	}
	declined, err := l.templates.FindDeclined(ctx, q.OwnerID, t.ID())
	if err != nil {
		return nil, recordError(span, err)
	}
	views := make([]WorkTemplateView, 0, len(all))
	for _, tmpl := range all {
		if !tmpl.Matches(s.Details().ScientificName.String()) {
			continue
		}
		v := workTemplateViewOf(tmpl, q.Locale, care.DateOf(now))
		v.Declined = slices.Contains(declined, tmpl.ID())
		v.withPlan(templatePlan(planned, tmpl.ID()), t.ID())
		views = append(views, v)
	}
	span.SetAttributes(attribute.Int("work_templates.count", len(views)))
	span.SetStatus(codes.Ok, "work templates listed")
	return views, nil
}

func NewListWorkTemplates(
	users UserRepository, trees TreeRepository, species SpeciesRepository, planned PlannedWorkRepository, templates WorkTemplateRepository,
	tracer trace.Tracer,
) *ListWorkTemplates {
	return &ListWorkTemplates{users: users, trees: trees, species: species, planned: planned, templates: templates, tracer: tracer}
}

func (v *WorkTemplateView) withPlan(p *work.Planned, treeID uuid.UUID) {
	switch {
	case p == nil:
	case !p.Includes(treeID):
		v.JoinOn = p.DueOn().String()
	case p.IsPending(treeID):
		v.PlanID, v.PlannedOn = p.ID(), p.DueOn().String()
	default:
		v.PlanID, v.PlannedOn, v.Done = p.ID(), p.Yearly().AddYears(1).String(), true
	}
}
