package app

import (
	"context"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const CreateProductCmdName = "create_product"

type CreateProductCmd struct {
	ID      uuid.UUID
	ActorID uuid.UUID
	Catalog bool
	Input   ProductInput
	At      time.Time
}

func (CreateProductCmd) Name() string {
	return CreateProductCmdName
}

type CreateProduct struct {
	users    UserRepository
	products ProductRepository
	tracer   trace.Tracer
}

func (c CreateProduct) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := c.tracer.Start(ctx, "CreateProduct")
	defer span.End()
	co, ok := cmd.(CreateProductCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(CreateProductCmdName, cmd.Name()))
	}
	span.SetAttributes(
		attribute.String("product.id", co.ID.String()), attribute.String("user.id", co.ActorID.String()), attribute.Bool("product.catalog", co.Catalog),
	)
	if co.Catalog {
		if err := requireAdmin(ctx, c.users, co.ActorID); err != nil {
			return nil, recordError(span, err)
		}
	}
	details, err := co.Input.details()
	if err != nil {
		return nil, recordError(span, err)
	}
	var p *product.Product
	if co.Catalog {
		p, err = product.NewCatalog(co.ID, &details, co.At)
	} else {
		p, err = product.NewPrivate(co.ID, co.ActorID, &details, co.At)
	}
	if err != nil {
		return nil, recordError(span, err)
	}
	if err = c.products.Add(ctx, p); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "product created")
	return nil, nil
}

func NewCreateProduct(users UserRepository, products ProductRepository, tracer trace.Tracer) *CreateProduct {
	return &CreateProduct{users: users, products: products, tracer: tracer}
}
