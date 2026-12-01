package app

import (
	"context"
	"slices"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

const ListSpeciesQueryName = "list_species"

type ListSpeciesQuery struct {
	UserID uuid.UUID
	Locale string
}

func (ListSpeciesQuery) Name() string {
	return ListSpeciesQueryName
}

type ListSpecies struct {
	species SpeciesRepository
	trees   TreeRepository
	tracer  trace.Tracer
}

func (l ListSpecies) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := l.tracer.Start(ctx, "ListSpecies")
	defer span.End()
	q, ok := query.(ListSpeciesQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(ListSpeciesQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("user.id", q.UserID.String()), attribute.String("locale", q.Locale))
	all, err := l.species.FindAll(ctx)
	if err != nil {
		return nil, recordError(span, err)
	}
	active, err := l.trees.CountActiveBySpecies(ctx, q.UserID)
	if err != nil {
		return nil, recordError(span, err)
	}
	views := make([]SpeciesView, 0, len(all))
	for _, s := range all {
		view := newSpeciesView(s, q.Locale)
		view.ActiveTrees = active[s.ID()]
		view.Mine = view.ActiveTrees > 0
		views = append(views, view)
	}
	collator := collate.New(language.Make(q.Locale), collate.IgnoreCase)
	slices.SortStableFunc(views, func(a, b SpeciesView) int {
		if byName := collator.CompareString(a.Name, b.Name); byName != 0 {
			return byName
		}
		return collator.CompareString(a.ScientificName, b.ScientificName)
	})
	span.SetStatus(codes.Ok, "species listed")
	return views, nil
}

func NewListSpecies(repo SpeciesRepository, trees TreeRepository, tracer trace.Tracer) *ListSpecies {
	return &ListSpecies{species: repo, trees: trees, tracer: tracer}
}
