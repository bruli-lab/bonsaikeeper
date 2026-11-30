package app

import (
	"context"
	"time"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const UpdateProductCmdName = "update_product"

type UpdateProductCmd struct {
	ID      uuid.UUID
	ActorID uuid.UUID
	Input   ProductInput
	At      time.Time
}

func (UpdateProductCmd) Name() string {
	return UpdateProductCmdName
}

type UpdateProduct struct {
	users    UserRepository
	products ProductRepository
	tracer   trace.Tracer
}

func (u UpdateProduct) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := u.tracer.Start(ctx, "UpdateProduct")
	defer span.End()
	co, ok := cmd.(UpdateProductCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(UpdateProductCmdName, cmd.Name()))
	}
	span.SetAttributes(attribute.String("product.id", co.ID.String()), attribute.String("user.id", co.ActorID.String()))
	p, err := findEditableProduct(ctx, u.users, u.products, co.ID, co.ActorID)
	if err != nil {
		return nil, recordError(span, err)
	}
	details, err := co.Input.details()
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = p.Update(&details, co.At); err != nil {
		return nil, recordError(span, err)
	}
	if err = u.products.Update(ctx, p); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "product updated")
	return nil, nil
}

func NewUpdateProduct(users UserRepository, products ProductRepository, tracer trace.Tracer) *UpdateProduct {
	return &UpdateProduct{users: users, products: products, tracer: tracer}
}
