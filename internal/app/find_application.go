package app

import (
	"context"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const FindApplicationQueryName = "find_application"

type FindApplicationQuery struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	Locale  string
}

func (FindApplicationQuery) Name() string {
	return FindApplicationQueryName
}

type FindApplication struct {
	reader applicationReader
	tracer trace.Tracer
}

func (f *FindApplication) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := f.tracer.Start(ctx, "FindApplication")
	defer span.End()
	q, ok := query.(FindApplicationQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(FindApplicationQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("application.id", q.ID.String()), attribute.String("user.id", q.OwnerID.String()))
	a, err := findOwnApplication(ctx, f.reader.applications, q.ID, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	names, err := f.reader.names(ctx, q.OwnerID, q.Locale)
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "application found")
	return names.view(a), nil
}

func NewFindApplication(
	speciesRepo SpeciesRepository, products ProductRepository, trees TreeRepository, applications ApplicationRepository, tracer trace.Tracer,
) *FindApplication {
	return &FindApplication{
		reader: applicationReader{species: speciesRepo, products: products, trees: trees, applications: applications}, tracer: tracer,
	}
}
