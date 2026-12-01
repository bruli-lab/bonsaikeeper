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

const DeleteLabelCmdName = "delete_label"

type DeleteLabelCmd struct {
	ProductID uuid.UUID
	ActorID   uuid.UUID
}

func (DeleteLabelCmd) Name() string {
	return DeleteLabelCmdName
}

type DeleteLabel struct {
	users    UserRepository
	products ProductRepository
	store    photoStore
	tracer   trace.Tracer
}

func (d *DeleteLabel) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := d.tracer.Start(ctx, "DeleteLabel")
	defer span.End()
	co, ok := cmd.(DeleteLabelCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(DeleteLabelCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("product.id", co.ProductID.String()), attribute.String("user.id", co.ActorID.String()))
	if _, err := findEditableProduct(ctx, d.users, d.products, co.ProductID, co.ActorID); err != nil {
		return nil, recordError(span, err)
	}
	label, err := d.store.photos.FindLabel(ctx, co.ProductID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = d.store.photos.Delete(ctx, label.ID()); err != nil {
		return nil, recordError(span, err)
	}
	d.store.discard(ctx, label.ID())
	span.SetStatus(codes.Ok, "label deleted")
	return nil, nil
}

func NewDeleteLabel(users UserRepository, products ProductRepository, photos PhotoRepository, storage PhotoStorage, tracer trace.Tracer) *DeleteLabel {
	return &DeleteLabel{users: users, products: products, store: photoStore{photos: photos, storage: storage}, tracer: tracer}
}
