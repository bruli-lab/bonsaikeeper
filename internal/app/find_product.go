package app

import (
	"context"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const FindProductQueryName = "find_product"

type FindProductQuery struct {
	ID     uuid.UUID
	UserID uuid.UUID
}

func (FindProductQuery) Name() string {
	return FindProductQueryName
}

type FindProduct struct {
	users    UserRepository
	products ProductRepository
	photos   PhotoRepository
	tracer   trace.Tracer
}

func (f FindProduct) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := f.tracer.Start(ctx, "FindProduct")
	defer span.End()
	q, ok := query.(FindProductQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(FindProductQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("product.id", q.ID.String()), attribute.String("user.id", q.UserID.String()))
	p, err := f.products.FindByID(ctx, q.ID)
	if err != nil {
		return nil, recordError(span, err)
	}
	if !p.VisibleTo(q.UserID) {
		return nil, recordError(span, product.ErrNotFound)
	}
	admin, err := isAdmin(ctx, f.users, q.UserID)
	if err != nil {
		return nil, recordError(span, err)
	}
	selected, err := f.products.FindSelected(ctx, q.UserID)
	if err != nil {
		return nil, recordError(span, err)
	}
	labelID, err := findLabelID(ctx, f.photos, p.ID())
	if err != nil {
		return nil, recordError(span, err)
	}
	view := newProductView(p, q.UserID, admin, selected)
	view.LabelID = labelID
	span.SetStatus(codes.Ok, "product found")
	return view, nil
}

func NewFindProduct(users UserRepository, products ProductRepository, photos PhotoRepository, tracer trace.Tracer) *FindProduct {
	return &FindProduct{users: users, products: products, photos: photos, tracer: tracer}
}
