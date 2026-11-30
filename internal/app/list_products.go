package app

import (
	"context"
	"slices"

	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

const ListProductsQueryName = "list_products"

type ListProductsQuery struct {
	UserID uuid.UUID
	Locale string
}

func (ListProductsQuery) Name() string {
	return ListProductsQueryName
}

type ListProducts struct {
	users    UserRepository
	products ProductRepository
	tracer   trace.Tracer
}

func (l ListProducts) Handle(ctx context.Context, query cqs.Query) (any, error) {
	ctx, span := l.tracer.Start(ctx, "ListProducts")
	defer span.End()
	q, ok := query.(ListProductsQuery)
	if !ok {
		return nil, recordError(span, cqs.NewInvalidQueryError(ListProductsQueryName, query.Name()))
	}
	span.SetAttributes(attribute.String("user.id", q.UserID.String()))
	admin, err := isAdmin(ctx, l.users, q.UserID)
	if err != nil {
		return nil, recordError(span, err)
	}
	visible, err := l.products.FindVisible(ctx, q.UserID)
	if err != nil {
		return nil, recordError(span, err)
	}
	selected, err := l.products.FindSelected(ctx, q.UserID)
	if err != nil {
		return nil, recordError(span, err)
	}
	views := make([]ProductView, 0, len(visible))
	for _, p := range visible {
		if p.VisibleTo(q.UserID) {
			views = append(views, newProductView(p, q.UserID, admin, selected))
		}
	}
	collator := collate.New(language.Make(q.Locale), collate.IgnoreCase)
	slices.SortStableFunc(views, func(a, b ProductView) int {
		if byName := collator.CompareString(a.Name, b.Name); byName != 0 {
			return byName
		}
		return collator.CompareString(a.Brand, b.Brand)
	})
	span.SetStatus(codes.Ok, "products listed")
	return views, nil
}

func NewListProducts(users UserRepository, products ProductRepository, tracer trace.Tracer) *ListProducts {
	return &ListProducts{users: users, products: products, tracer: tracer}
}
