package app

import (
	"context"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const ListFeedingPlansQueryName = "list_feeding_plans"

type ListFeedingPlansQuery struct {
	OwnerID   uuid.UUID
	Locale    string
	ProductID uuid.UUID
}

func (ListFeedingPlansQuery) Name() string {
	return ListFeedingPlansQueryName
}

type ListFeedingPlans struct {
	reader planReader
	tracer trace.Tracer
}

func (l *ListFeedingPlans) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := l.tracer.Start(ctx, "ListFeedingPlans")
	defer span.End()
	q, ok := query.(ListFeedingPlansQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(ListFeedingPlansQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("user.id", q.OwnerID.String()), attribute.String("locale", q.Locale))
	plans, err := l.reader.plans.FindByOwner(ctx, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	names, err := l.reader.names.names(ctx, q.OwnerID, q.Locale)
	if err != nil {
		return nil, recordError(span, err)
	}
	views := make([]FeedingPlanView, 0, len(plans))
	for _, p := range plans {
		v := names.planView(p, 0)
		if q.ProductID != uuid.Nil && (v.Agenda == nil || !v.Agenda.Products.Has(func(pd *ProductDoseView) bool { return pd.ID == q.ProductID })) {
			continue
		}
		views = append(views, v)
	}
	span.SetAttributes(attribute.Int("plans.count", len(views)))
	span.SetStatus(codes.Ok, "feeding plans listed")
	return views, nil
}

func NewListFeedingPlans(
	speciesRepo SpeciesRepository, products ProductRepository, trees TreeRepository, plans FeedingPlanRepository, tracer trace.Tracer,
) *ListFeedingPlans {
	return &ListFeedingPlans{reader: planReader{names: applicationReader{species: speciesRepo, products: products, trees: trees}, plans: plans}, tracer: tracer}
}
