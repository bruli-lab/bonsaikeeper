package app

import (
	"context"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const ListWorksQueryName = "list_works"

type ListWorksQuery struct {
	OwnerID uuid.UUID
	TreeID  uuid.UUID
	CaseID  uuid.UUID
	Kind    string
}

func (ListWorksQuery) Name() string {
	return ListWorksQueryName
}

type ListWorks struct {
	trees  TreeRepository
	works  WorkRepository
	tracer trace.Tracer
}

func (l *ListWorks) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := l.tracer.Start(ctx, "ListWorks")
	defer span.End()
	q, ok := query.(ListWorksQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(ListWorksQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("user.id", q.OwnerID.String()), attribute.String("tree.id", q.TreeID.String()), attribute.String("work.kind", q.Kind))
	works, err := l.works.FindByOwner(ctx, q.OwnerID, q.TreeID)
	if err != nil {
		return nil, recordError(span, err)
	}
	names, err := treeNames(ctx, l.trees, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	views := make([]WorkView, 0, len(works))
	for _, w := range works {
		if (q.Kind != "" && w.Details().Kind.String() != q.Kind) || (q.CaseID != uuid.Nil && w.CaseID() != q.CaseID) {
			continue
		}
		views = append(views, workViewOf(w, names))
	}
	span.SetAttributes(attribute.Int("works.count", len(views)))
	span.SetStatus(codes.Ok, "works listed")
	return views, nil
}

func NewListWorks(trees TreeRepository, works WorkRepository, tracer trace.Tracer) *ListWorks {
	return &ListWorks{trees: trees, works: works, tracer: tracer}
}
