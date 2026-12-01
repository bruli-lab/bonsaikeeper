package app

import (
	"context"
	"errors"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const ReadPhotoQueryName = "read_photo"

type ReadPhotoQuery struct {
	ID     uuid.UUID
	UserID uuid.UUID
	Size   string
}

func (ReadPhotoQuery) Name() string {
	return ReadPhotoQueryName
}

type ReadPhoto struct {
	products ProductRepository
	photos   PhotoRepository
	storage  PhotoStorage
	tracer   trace.Tracer
}

func (r ReadPhoto) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := r.tracer.Start(ctx, "ReadPhoto")
	defer span.End()
	q, ok := query.(ReadPhotoQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(ReadPhotoQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("photo.id", q.ID.String()), attribute.String("user.id", q.UserID.String()), attribute.String("photo.size", q.Size))
	size, err := photo.ParseSize(q.Size)
	if err != nil {
		return nil, recordError(span, photo.ErrNotFound)
	}
	p, err := r.photos.FindByID(ctx, q.ID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = r.authorize(ctx, p, q.UserID); err != nil {
		return nil, recordError(span, err)
	}
	body, err := r.storage.Get(ctx, p.ID(), size)
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "photo read")
	return PhotoFile{Body: body, ContentType: p.ContentType(size)}, nil
}

func (r ReadPhoto) authorize(ctx context.Context, p *photo.Photo, userID uuid.UUID) error {
	if !p.IsLabel() {
		if !p.OwnedBy(userID) {
			return photo.ErrNotFound
		}
		return nil
	}
	prod, err := r.products.FindByID(ctx, p.ProductID())
	switch {
	case errors.Is(err, product.ErrNotFound):
		return photo.ErrNotFound
	case err != nil:
		return err
	}
	if !prod.VisibleTo(userID) {
		return photo.ErrNotFound
	}
	return nil
}

func NewReadPhoto(products ProductRepository, photos PhotoRepository, storage PhotoStorage, tracer trace.Tracer) *ReadPhoto {
	return &ReadPhoto{products: products, photos: photos, storage: storage, tracer: tracer}
}
