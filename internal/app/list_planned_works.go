package app

import (
	"context"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const ListPlannedWorksQueryName = "list_planned_works"

type ListPlannedWorksQuery struct {
	OwnerID uuid.UUID
	TreeID  uuid.UUID
	CaseID  uuid.UUID
}

func (ListPlannedWorksQuery) Name() string {
	return ListPlannedWorksQueryName
}

type ListPlannedWorks struct {
	trees   TreeRepository
	planned PlannedWorkRepository
	tracer  trace.Tracer
}

func (l *ListPlannedWorks) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := l.tracer.Start(ctx, "ListPlannedWorks")
	defer span.End()
	q, ok := query.(ListPlannedWorksQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(ListPlannedWorksQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("user.id", q.OwnerID.String()), attribute.String("tree.id", q.TreeID.String()))
	planned, err := l.planned.FindByOwner(ctx, q.OwnerID, q.TreeID)
	if err != nil {
		return nil, recordError(span, err)
	}
	names, err := treeNames(ctx, l.trees, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	views := make([]WorkView, 0, len(planned))
	for _, p := range planned {
		if q.CaseID != uuid.Nil && p.CaseID() != q.CaseID {
			continue
		}
		views = append(views, plannedViewOf(p, names))
	}
	span.SetAttributes(attribute.Int("planned_works.count", len(views)))
	span.SetStatus(codes.Ok, "planned works listed")
	return views, nil
}

func NewListPlannedWorks(trees TreeRepository, planned PlannedWorkRepository, tracer trace.Tracer) *ListPlannedWorks {
	return &ListPlannedWorks{trees: trees, planned: planned, tracer: tracer}
}
