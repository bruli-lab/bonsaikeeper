package app

import (
	"context"
	"slices"
	"time"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const SelectProductsCmdName = "select_products"

type SelectProductsCmd struct {
	UserID     uuid.UUID
	ProductIDs []uuid.UUID
	At         time.Time
}

func (SelectProductsCmd) Name() string {
	return SelectProductsCmdName
}

type SelectProducts struct {
	products ProductRepository
	tracer   trace.Tracer
}

func (s SelectProducts) Handle(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
	ctx, span := s.tracer.Start(ctx, "SelectProducts")
	defer span.End()
	co, ok := cmd.(SelectProductsCmd)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidCommandError(SelectProductsCmdName, cmd.Name()))
	}
	ids := uniqueIDs(co.ProductIDs)
	span.SetAttributes(attribute.String("user.id", co.UserID.String()), attribute.Int("products.selected", len(ids)))
	if err := s.products.ReplaceSelection(ctx, co.UserID, ids, co.At); err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "products selected")
	return nil, nil
}

func NewSelectProducts(products ProductRepository, tracer trace.Tracer) *SelectProducts {
	return &SelectProducts{products: products, tracer: tracer}
}

func uniqueIDs(ids []uuid.UUID) []uuid.UUID {
	unique := slices.Clone(ids)
	slices.SortFunc(unique, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	return slices.Compact(unique)
}
