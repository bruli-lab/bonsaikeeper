package app

import (
	"context"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const DeletePhotoCmdName = "delete_photo"

type DeletePhotoCmd struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
}

func (DeletePhotoCmd) Name() string {
	return DeletePhotoCmdName
}

type DeletePhoto struct {
	store  photoStore
	tracer trace.Tracer
}

func (d DeletePhoto) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := d.tracer.Start(ctx, "DeletePhoto")
	defer span.End()
	co, ok := cmd.(DeletePhotoCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(DeletePhotoCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("photo.id", co.ID.String()), attribute.String("user.id", co.OwnerID.String()))
	if _, err := findOwnTreePhoto(ctx, d.store.photos, co.ID, co.OwnerID); err != nil {
		return nil, recordError(span, err)
	}
	if err := d.store.photos.Delete(ctx, co.ID); err != nil {
		return nil, recordError(span, err)
	}
	d.store.discard(ctx, co.ID)
	span.SetStatus(codes.Ok, "photo deleted")
	return nil, nil
}

func NewDeletePhoto(photos PhotoRepository, storage PhotoStorage, tracer trace.Tracer) *DeletePhoto {
	return &DeletePhoto{store: photoStore{photos: photos, storage: storage}, tracer: tracer}
}
