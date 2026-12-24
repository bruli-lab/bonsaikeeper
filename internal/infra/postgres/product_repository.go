package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const productColumns = "id, owner_id, name, brand, product_type, composition, description, dose, methods, rotation, yearly_limit, created_at, updated_at"

type ProductRepository struct {
	pool   *pgxpool.Pool
	tracer trace.Tracer
}

func NewProductRepository(pool *pgxpool.Pool, tracer trace.Tracer) *ProductRepository {
	return &ProductRepository{pool: pool, tracer: tracer}
}

func (r *ProductRepository) FindVisible(ctx context.Context, userID uuid.UUID) ([]*product.Product, error) {
	ctx, span := r.tracer.Start(ctx, "ProductRepository.FindVisible", trace.WithAttributes(attribute.String("user.id", userID.String())))
	defer span.End()
	rows, err := r.pool.Query(ctx, "SELECT "+productColumns+" FROM products WHERE owner_id IS NULL OR owner_id = $1 ORDER BY name", userID)
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list products: %w", err))
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*product.Product, error) { return scanProduct(row) })
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("products.count", len(found)))
	span.SetStatus(codes.Ok, "products listed")
	return found, nil
}

func (r *ProductRepository) FindByID(ctx context.Context, id uuid.UUID) (*product.Product, error) {
	ctx, span := r.tracer.Start(ctx, "ProductRepository.FindByID", trace.WithAttributes(attribute.String("product.id", id.String())))
	defer span.End()
	p, err := scanProduct(r.pool.QueryRow(ctx, "SELECT "+productColumns+" FROM products WHERE id = $1", id))
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "product found")
	return p, nil
}

func (r *ProductRepository) Add(ctx context.Context, p *product.Product) error {
	ctx, span := r.tracer.Start(ctx, "ProductRepository.Add", trace.WithAttributes(attribute.String("product.id", p.ID().String())))
	defer span.End()
	d := p.Details()
	_, err := r.pool.Exec(ctx,
		"INSERT INTO products ("+productColumns+") VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)",
		p.ID(), ownerArg(p), d.Name.String(), d.Brand.String(), d.Type.String(), d.Composition.String(), d.Description.String(),
		d.Dose.String(), methodValues(d.Methods), d.Rotation.String(), limitArg(d.YearlyLimit), p.CreatedAt(), p.UpdatedAt(),
	)
	if err != nil {
		return recordError(span, productWriteError(err))
	}
	span.SetStatus(codes.Ok, "product added")
	return nil
}

func (r *ProductRepository) Update(ctx context.Context, p *product.Product) error {
	ctx, span := r.tracer.Start(ctx, "ProductRepository.Update", trace.WithAttributes(attribute.String("product.id", p.ID().String())))
	defer span.End()
	d := p.Details()
	tag, err := r.pool.Exec(ctx,
		`UPDATE products SET name = $2, brand = $3, product_type = $4, composition = $5, description = $6, dose = $7, methods = $8, rotation = $9,
		yearly_limit = $10, updated_at = $11
		WHERE id = $1`,
		p.ID(), d.Name.String(), d.Brand.String(), d.Type.String(), d.Composition.String(), d.Description.String(),
		d.Dose.String(), methodValues(d.Methods), d.Rotation.String(), limitArg(d.YearlyLimit), p.UpdatedAt(),
	)
	if err != nil {
		return recordError(span, productWriteError(err))
	}
	if tag.RowsAffected() == 0 {
		return recordError(span, product.ErrNotFound)
	}
	span.SetStatus(codes.Ok, "product updated")
	return nil
}

func (r *ProductRepository) Delete(ctx context.Context, id uuid.UUID) error {
	ctx, span := r.tracer.Start(ctx, "ProductRepository.Delete", trace.WithAttributes(attribute.String("product.id", id.String())))
	defer span.End()
	tag, err := r.pool.Exec(ctx, "DELETE FROM products WHERE id = $1", id)
	if err != nil {
		if isReferenced(err) {
			return recordError(span, product.ErrInUse)
		}
		return recordError(span, fmt.Errorf("failed to delete product: %w", err))
	}
	if tag.RowsAffected() == 0 {
		return recordError(span, product.ErrNotFound)
	}
	span.SetStatus(codes.Ok, "product deleted")
	return nil
}

func (r *ProductRepository) FindSelected(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	ctx, span := r.tracer.Start(ctx, "ProductRepository.FindSelected", trace.WithAttributes(attribute.String("user.id", userID.String())))
	defer span.End()
	rows, err := r.pool.Query(ctx, "SELECT product_id FROM user_products WHERE user_id = $1", userID)
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list selected products: %w", err))
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to read selected products: %w", err))
	}
	span.SetStatus(codes.Ok, "selected products listed")
	return ids, nil
}

func (r *ProductRepository) ReplaceSelection(ctx context.Context, userID uuid.UUID, productIDs []uuid.UUID, at time.Time) error {
	ctx, span := r.tracer.Start(ctx, "ProductRepository.ReplaceSelection",
		trace.WithAttributes(attribute.String("user.id", userID.String()), attribute.Int("products.selected", len(productIDs))))
	defer span.End()
	if productIDs == nil {
		productIDs = []uuid.UUID{}
	}
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var catalog int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM products WHERE id = ANY($1) AND owner_id IS NULL", productIDs).Scan(&catalog); err != nil {
			return fmt.Errorf("failed to check selected products: %w", err)
		}
		if catalog != len(productIDs) {
			return product.ErrNotFound
		}
		if _, err := tx.Exec(ctx, "DELETE FROM user_products WHERE user_id = $1 AND NOT (product_id = ANY($2))", userID, productIDs); err != nil {
			return fmt.Errorf("failed to remove unselected products: %w", err)
		}
		_, err := tx.Exec(ctx,
			`INSERT INTO user_products (user_id, product_id, selected_at) SELECT $1, id, $3 FROM unnest($2::uuid[]) AS id
			ON CONFLICT (user_id, product_id) DO NOTHING`,
			userID, productIDs, at,
		)
		if isReferenced(err) {
			return product.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("failed to add selected products: %w", err)
		}
		return nil
	})
	if err != nil {
		return recordError(span, err)
	}
	span.SetStatus(codes.Ok, "product selection replaced")
	return nil
}

func ownerArg(p *product.Product) any {
	if p.IsCatalog() {
		return nil
	}
	return p.OwnerID()
}

func limitArg(limit product.YearlyLimit) any {
	if limit.Int() == 0 {
		return nil
	}
	return limit.Int()
}

func methodValues(methods []product.Method) []string {
	values := make([]string, 0, len(methods))
	for _, m := range methods {
		values = append(values, m.String())
	}
	return values
}

func isReferenced(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == foreignKeyViolation || pgErr.Code == restrictViolation)
}

func productWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return product.ErrNameInUse
	}
	return fmt.Errorf("failed to write product: %w", err)
}

func scanProduct(row pgx.Row) (*product.Product, error) {
	var (
		id                                                       uuid.UUID
		ownerID                                                  *uuid.UUID
		name, brand, productType, composition, description, dose string
		methods                                                  []string
		rotation                                                 string
		yearlyLimit                                              *int
		createdAt, updatedAt                                     time.Time
	)
	err := row.Scan(&id, &ownerID, &name, &brand, &productType, &composition, &description, &dose, &methods, &rotation, &yearlyLimit, &createdAt, &updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, product.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read product: %w", err)
	}
	limit := 0
	if yearlyLimit != nil {
		limit = *yearlyLimit
	}
	details, err := (&productRow{name, brand, productType, composition, description, dose, methods, rotation, limit}).details()
	if err != nil {
		return nil, fmt.Errorf("invalid stored product %s: %w", id, err)
	}
	owner := uuid.Nil
	if ownerID != nil {
		owner = *ownerID
	}
	return product.Restore(id, owner, &details, createdAt, updatedAt), nil
}

type productRow struct {
	name, brand, productType, composition, description, dose string
	methods                                                  []string
	rotation                                                 string
	yearlyLimit                                              int
}

func (r *productRow) details() (product.Details, error) {
	name, err := product.ParseName(r.name)
	if err != nil {
		return product.Details{}, err
	}
	brand, err := product.ParseBrand(r.brand)
	if err != nil {
		return product.Details{}, err
	}
	productType, err := product.ParseType(r.productType)
	if err != nil {
		return product.Details{}, err
	}
	composition, err := product.ParseComposition(r.composition)
	if err != nil {
		return product.Details{}, err
	}
	description, err := product.ParseDescription(r.description)
	if err != nil {
		return product.Details{}, err
	}
	dose, err := product.ParseDose(r.dose)
	if err != nil {
		return product.Details{}, err
	}
	methods, err := product.ParseMethods(r.methods)
	if err != nil {
		return product.Details{}, err
	}
	rotation, err := product.ParseRotation(r.rotation)
	if err != nil {
		return product.Details{}, err
	}
	limit, err := product.NewYearlyLimit(r.yearlyLimit)
	if err != nil {
		return product.Details{}, err
	}
	return product.Details{
		Name: name, Brand: brand, Type: productType, Composition: composition, Description: description, Dose: dose, Methods: methods,
		Rotation: rotation, YearlyLimit: limit,
	}, nil
}
