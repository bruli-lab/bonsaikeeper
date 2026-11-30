package app

import (
	"context"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const FindSpeciesQueryName = "find_species"

type FindSpeciesQuery struct {
	ID     uuid.UUID
	Locale string
}

func (FindSpeciesQuery) Name() string {
	return FindSpeciesQueryName
}

type FindSpecies struct {
	species SpeciesRepository
	tracer  trace.Tracer
}

func (f FindSpecies) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := f.tracer.Start(ctx, "FindSpecies")
	defer span.End()
	q, ok := query.(FindSpeciesQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(FindSpeciesQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("species.id", q.ID.String()))
	s, err := f.species.FindByID(ctx, q.ID)
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "species found")
	return newSpeciesView(s, q.Locale), nil
}

func NewFindSpecies(repo SpeciesRepository, tracer trace.Tracer) *FindSpecies {
	return &FindSpecies{species: repo, tracer: tracer}
}
