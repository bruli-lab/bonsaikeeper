package app

import (
	"context"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const FindTreeQueryName = "find_tree"

type FindTreeQuery struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	Locale  string
}

func (FindTreeQuery) Name() string {
	return FindTreeQueryName
}

type FindTree struct {
	species SpeciesRepository
	trees   TreeRepository
	photos  PhotoRepository
	tracer  trace.Tracer
}

func (f FindTree) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := f.tracer.Start(ctx, "FindTree")
	defer span.End()
	q, ok := query.(FindTreeQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(FindTreeQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("tree.id", q.ID.String()), attribute.String("user.id", q.OwnerID.String()))
	t, err := findOwnTree(ctx, f.trees, q.ID, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	s, err := f.species.FindByID(ctx, t.Details().SpeciesID)
	if err != nil {
		return nil, recordError(span, err)
	}
	covers, err := f.photos.Covers(ctx, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "tree found")
	return newTreeView(t, s, covers[t.ID()], q.Locale), nil
}

func NewFindTree(speciesRepo SpeciesRepository, trees TreeRepository, photos PhotoRepository, tracer trace.Tracer) *FindTree {
	return &FindTree{species: speciesRepo, trees: trees, photos: photos, tracer: tracer}
}
