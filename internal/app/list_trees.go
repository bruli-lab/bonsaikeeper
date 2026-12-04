package app

import (
	"context"
	"slices"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/species"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

const ListTreesQueryName = "list_trees"

type ListTreesQuery struct {
	OwnerID uuid.UUID
	Locale  string
	Deleted bool
}

func (ListTreesQuery) Name() string {
	return ListTreesQueryName
}

type ListTrees struct {
	species SpeciesRepository
	trees   TreeRepository
	photos  PhotoRepository
	tracer  trace.Tracer
}

func (l ListTrees) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := l.tracer.Start(ctx, "ListTrees")
	defer span.End()
	q, ok := query.(ListTreesQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(ListTreesQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("user.id", q.OwnerID.String()), attribute.String("locale", q.Locale))
	trees, err := l.trees.FindByOwner(ctx, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	covers, err := l.photos.Covers(ctx, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	all, err := l.species.FindAll(ctx)
	if err != nil {
		return nil, recordError(span, err)
	}
	byID := make(map[uuid.UUID]*species.Species, len(all))
	for _, s := range all {
		byID[s.ID()] = s
	}
	views := make([]TreeView, 0, len(trees))
	for _, t := range trees {
		if t.Deleted() != q.Deleted {
			continue
		}
		views = append(views, newTreeView(t, byID[t.Details().SpeciesID], covers[t.ID()], q.Locale))
	}
	collator := collate.New(language.Make(q.Locale), collate.IgnoreCase)
	slices.SortStableFunc(views, func(a, b TreeView) int {
		if byName := collator.CompareString(a.Name, b.Name); byName != 0 {
			return byName
		}
		return collator.CompareString(a.Species, b.Species)
	})
	span.SetStatus(codes.Ok, "trees listed")
	return views, nil
}

func NewListTrees(speciesRepo SpeciesRepository, trees TreeRepository, photos PhotoRepository, tracer trace.Tracer) *ListTrees {
	return &ListTrees{species: speciesRepo, trees: trees, photos: photos, tracer: tracer}
}
