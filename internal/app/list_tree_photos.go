package app

import (
	"context"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const ListTreePhotosQueryName = "list_tree_photos"

type ListTreePhotosQuery struct {
	TreeID  uuid.UUID
	OwnerID uuid.UUID
}

func (ListTreePhotosQuery) Name() string {
	return ListTreePhotosQueryName
}

type ListTreePhotos struct {
	trees  TreeRepository
	photos PhotoRepository
	tracer trace.Tracer
}

func (l ListTreePhotos) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := l.tracer.Start(ctx, "ListTreePhotos")
	defer span.End()
	q, ok := query.(ListTreePhotosQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(ListTreePhotosQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("tree.id", q.TreeID.String()), attribute.String("user.id", q.OwnerID.String()))
	t, err := findOwnTree(ctx, l.trees, q.TreeID, q.OwnerID)
	if err != nil {
		return nil, recordError(span, err)
	}
	photos, err := l.photos.FindByTree(ctx, t.ID())
	if err != nil {
		return nil, recordError(span, err)
	}
	cover := uuid.Nil
	for _, p := range photos {
		if p.ID() == t.Cover() {
			cover = p.ID()
		}
	}
	if cover == uuid.Nil && len(photos) > 0 {
		cover = photos[0].ID()
	}
	views := make([]PhotoView, 0, len(photos))
	for _, p := range photos {
		views = append(views, newPhotoView(p, p.ID() == cover))
	}
	span.SetAttributes(attribute.Int("photos.count", len(views)))
	span.SetStatus(codes.Ok, "tree photos listed")
	return views, nil
}

func NewListTreePhotos(trees TreeRepository, photos PhotoRepository, tracer trace.Tracer) *ListTreePhotos {
	return &ListTreePhotos{trees: trees, photos: photos, tracer: tracer}
}
