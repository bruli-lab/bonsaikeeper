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

const ListApplicationsQueryName = "list_applications"

type ListApplicationsQuery struct {
	OwnerID   uuid.UUID
	Locale    string
	From      string
	To        string
	Type      string
	ProductID uuid.UUID
	TreeID    uuid.UUID
	CaseID    uuid.UUID
}

func (ListApplicationsQuery) Name() string {
	return ListApplicationsQueryName
}

type ListApplications struct {
	reader applicationReader
	tracer trace.Tracer
}

func (l *ListApplications) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := l.tracer.Start(ctx, "ListApplications")
	defer span.End()
	q, ok := query.(ListApplicationsQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(ListApplicationsQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("user.id", q.OwnerID.String()), attribute.String("locale", q.Locale))
	filter := ApplicationFilter{TreeID: q.TreeID, CaseID: q.CaseID}
	filter.From, _ = care.ParseDate(q.From)
	filter.To, _ = care.ParseDate(q.To)
	applications, err := l.reader.applications.FindByOwner(ctx, q.OwnerID, &filter)
	if err != nil {
		return nil, recordError(span, err)
	}
	names, err := l.reader.names(ctx, q.OwnerID, q.Locale)
	if err != nil {
		return nil, recordError(span, err)
	}
	views := make([]ApplicationView, 0, len(applications))
	for _, a := range applications {
		v := names.view(a)
		if (q.ProductID != uuid.Nil && !v.Products.Has(func(p *ProductDoseView) bool { return p.ID == q.ProductID })) ||
			(q.Type != "" && !v.Products.Has(func(p *ProductDoseView) bool { return p.Type == q.Type })) {
			continue
		}
		views = append(views, v)
	}
	span.SetAttributes(attribute.Int("applications.count", len(views)))
	span.SetStatus(codes.Ok, "applications listed")
	return views, nil
}

func NewListApplications(
	speciesRepo SpeciesRepository, products ProductRepository, trees TreeRepository, applications ApplicationRepository, tracer trace.Tracer,
) *ListApplications {
	return &ListApplications{
		reader: applicationReader{species: speciesRepo, products: products, trees: trees, applications: applications}, tracer: tracer,
	}
}
