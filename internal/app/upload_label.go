package app

import (
	"context"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const UploadLabelCmdName = "upload_label"

type UploadLabelCmd struct {
	ID        uuid.UUID
	ProductID uuid.UUID
	ActorID   uuid.UUID
	Data      []byte
	At        time.Time
}

func (UploadLabelCmd) Name() string {
	return UploadLabelCmdName
}

type UploadLabel struct {
	users    UserRepository
	products ProductRepository
	store    photoStore
	tracer   trace.Tracer
}

func (u *UploadLabel) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := u.tracer.Start(ctx, "UploadLabel")
	defer span.End()
	co, ok := cmd.(UploadLabelCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(UploadLabelCmdName, cmd.Name()))
	}
	span.SetAttributes(
		attribute.String("photo.id", co.ID.String()), attribute.String("product.id", co.ProductID.String()),
		attribute.String("user.id", co.ActorID.String()), attribute.Int("photo.bytes", len(co.Data)),
	)
	if _, err := findEditableProduct(ctx, u.users, u.products, co.ProductID, co.ActorID); err != nil {
		return nil, recordError(span, err)
	}
	img, err := u.store.upload(ctx, co.ID, co.Data)
	if err != nil {
		return nil, recordError(span, err)
	}
	var previous uuid.UUID
	p, err := photo.NewLabel(co.ID, co.ActorID, co.ProductID, img.File, co.At)
	if err == nil {
		previous, err = u.store.photos.ReplaceLabel(ctx, p)
	}
	if err != nil {
		u.store.discard(ctx, co.ID)
		return nil, recordError(span, err)
	}
	if previous != uuid.Nil {
		u.store.discard(ctx, previous)
	}
	span.SetStatus(codes.Ok, "label uploaded")
	return nil, nil
}

func NewUploadLabel(
	users UserRepository, products ProductRepository, photos PhotoRepository, storage PhotoStorage, images ImageProcessor, tracer trace.Tracer,
) *UploadLabel {
	return &UploadLabel{users: users, products: products, store: photoStore{photos: photos, storage: storage, images: images}, tracer: tracer}
}
