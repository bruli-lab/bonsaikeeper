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

const DeleteProductCmdName = "delete_product"

type DeleteProductCmd struct {
	ID      uuid.UUID
	ActorID uuid.UUID
}

func (DeleteProductCmd) Name() string {
	return DeleteProductCmdName
}

type DeleteProduct struct {
	users    UserRepository
	products ProductRepository
	store    photoStore
	tracer   trace.Tracer
}

func (d *DeleteProduct) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := d.tracer.Start(ctx, "DeleteProduct")
	defer span.End()
	co, ok := cmd.(DeleteProductCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(DeleteProductCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("product.id", co.ID.String()), attribute.String("user.id", co.ActorID.String()))
	if _, err := findEditableProduct(ctx, d.users, d.products, co.ID, co.ActorID); err != nil {
		return nil, recordError(span, err)
	}
	labelID, err := findLabelID(ctx, d.store.photos, co.ID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = d.products.Delete(ctx, co.ID); err != nil {
		return nil, recordError(span, err)
	}
	if labelID != uuid.Nil {
		d.store.discard(ctx, labelID)
	}
	span.SetStatus(codes.Ok, "product deleted")
	return nil, nil
}

func NewDeleteProduct(users UserRepository, products ProductRepository, photos PhotoRepository, storage PhotoStorage, tracer trace.Tracer) *DeleteProduct {
	return &DeleteProduct{users: users, products: products, store: photoStore{photos: photos, storage: storage}, tracer: tracer}
}
