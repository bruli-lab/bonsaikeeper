package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const applicationSelect = `SELECT a.id, a.owner_id, a.applied_on, a.method, a.notes, a.created_at, a.updated_at, a.dosing_water_litres, a.dosing_mix_ml,
	ARRAY(SELECT p.product_id FROM care_application_products p WHERE p.application_id = a.id ORDER BY p.position),
	ARRAY(SELECT p.dose FROM care_application_products p WHERE p.application_id = a.id ORDER BY p.position),
	ARRAY(SELECT s.species_id FROM care_application_species s WHERE s.application_id = a.id ORDER BY s.species_id),
	ARRAY(SELECT t.tree_id FROM care_application_trees t WHERE t.application_id = a.id ORDER BY t.tree_id),
	a.case_id
	FROM care_applications a`

type ApplicationRepository struct {
	pool   *pgxpool.Pool
	tracer trace.Tracer
}

func NewApplicationRepository(pool *pgxpool.Pool, tracer trace.Tracer) *ApplicationRepository {
	return &ApplicationRepository{pool: pool, tracer: tracer}
}

func (r *ApplicationRepository) FindByID(ctx context.Context, id uuid.UUID) (*care.Application, error) {
	ctx, span := r.tracer.Start(ctx, "ApplicationRepository.FindByID", trace.WithAttributes(attribute.String("application.id", id.String())))
	defer span.End()
	a, err := scanApplication(r.pool.QueryRow(ctx, applicationSelect+" WHERE a.id = $1", id))
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "application found")
	return a, nil
}

func (r *ApplicationRepository) FindByOwner(ctx context.Context, ownerID uuid.UUID, filter *app.ApplicationFilter) ([]*care.Application, error) {
	ctx, span := r.tracer.Start(ctx, "ApplicationRepository.FindByOwner", trace.WithAttributes(attribute.String("user.id", ownerID.String())))
	defer span.End()
	rows, err := r.pool.Query(ctx, applicationSelect+`
		WHERE a.owner_id = $1
		AND ($2::date IS NULL OR a.applied_on >= $2)
		AND ($3::date IS NULL OR a.applied_on <= $3)
		AND ($4::uuid IS NULL OR EXISTS (SELECT 1 FROM care_application_trees t WHERE t.application_id = a.id AND t.tree_id = $4))
		AND ($5::uuid IS NULL OR a.case_id = $5)
		ORDER BY a.applied_on DESC, a.created_at DESC, a.id`,
		ownerID, careDateArg(filter.From), careDateArg(filter.To), nullableID(filter.TreeID), nullableID(filter.CaseID),
	)
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list applications: %w", err))
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*care.Application, error) { return scanApplication(row) })
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("applications.count", len(found)))
	span.SetStatus(codes.Ok, "applications listed")
	return found, nil
}

func (r *ApplicationRepository) Add(ctx context.Context, a *care.Application, skipped ...app.SkippedSchedule) error {
	ctx, span := r.tracer.Start(ctx, "ApplicationRepository.Add", trace.WithAttributes(attribute.String("application.id", a.ID().String())))
	defer span.End()
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if err := insertApplication(ctx, tx, a); err != nil {
			return applicationWriteError(err)
		}
		for _, s := range skipped {
			if err := moveSchedule(ctx, tx, s.Schedule, s.Finished); err != nil {
				return scheduleWriteError(err)
			}
		}
		return nil
	})
	if err != nil {
		return recordError(span, applicationWriteError(err))
	}
	span.SetStatus(codes.Ok, "application added")
	return nil
}

func (r *ApplicationRepository) Update(ctx context.Context, a *care.Application) error {
	ctx, span := r.tracer.Start(ctx, "ApplicationRepository.Update", trace.WithAttributes(attribute.String("application.id", a.ID().String())))
	defer span.End()
	d := a.Details()
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			`UPDATE care_applications SET applied_on = $2, method = $3, notes = $4, updated_at = $5, dosing_water_litres = $6, dosing_mix_ml = $7
			WHERE id = $1`,
			a.ID(), d.AppliedOn.Time(), d.Method.String(), d.Notes.String(), a.UpdatedAt(), dosingWaterArg(d.Dosing), dosingMixArg(d.Dosing),
		)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return care.ErrNotFound
		}
		if _, err = tx.Exec(ctx, "DELETE FROM care_application_trees WHERE application_id = $1 AND NOT (tree_id = ANY($2))", a.ID(), a.TreeIDs()); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "DELETE FROM care_application_products WHERE application_id = $1", a.ID()); err != nil {
			return err
		}
		return insertProducts(ctx, tx, "care_application_products", "application_id", a.ID(), d.Products)
	})
	if errors.Is(err, care.ErrNotFound) {
		return recordError(span, err)
	}
	if err != nil {
		return recordError(span, applicationWriteError(err))
	}
	span.SetStatus(codes.Ok, "application updated")
	return nil
}

func (r *ApplicationRepository) Delete(ctx context.Context, id uuid.UUID) error {
	ctx, span := r.tracer.Start(ctx, "ApplicationRepository.Delete", trace.WithAttributes(attribute.String("application.id", id.String())))
	defer span.End()
	tag, err := r.pool.Exec(ctx, "DELETE FROM care_applications WHERE id = $1", id)
	if err != nil {
		return recordError(span, fmt.Errorf("failed to delete application: %w", err))
	}
	if tag.RowsAffected() == 0 {
		return recordError(span, care.ErrNotFound)
	}
	span.SetStatus(codes.Ok, "application deleted")
	return nil
}

func insertApplication(ctx context.Context, tx pgx.Tx, a *care.Application) error {
	d := a.Details()
	_, err := tx.Exec(ctx,
		`INSERT INTO care_applications (id, owner_id, applied_on, method, notes, created_at, updated_at, dosing_water_litres, dosing_mix_ml, case_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		a.ID(), a.OwnerID(), d.AppliedOn.Time(), d.Method.String(), d.Notes.String(), a.CreatedAt(), a.UpdatedAt(),
		dosingWaterArg(d.Dosing), dosingMixArg(d.Dosing), nullableID(a.CaseID()),
	)
	if err != nil {
		return err
	}
	if err := insertProducts(ctx, tx, "care_application_products", "application_id", a.ID(), d.Products); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx,
		"INSERT INTO care_application_species (application_id, species_id) SELECT $1, unnest($2::uuid[])", a.ID(), a.SpeciesIDs(),
	); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "INSERT INTO care_application_trees (application_id, tree_id) SELECT $1, unnest($2::uuid[])", a.ID(), a.TreeIDs())
	return err
}

func insertProducts(ctx context.Context, tx pgx.Tx, table, column string, id uuid.UUID, products []care.ProductDose) error {
	ids := make([]uuid.UUID, 0, len(products))
	doses := make([]string, 0, len(products))
	for _, p := range products {
		ids = append(ids, p.ProductID)
		doses = append(doses, p.Dose.String())
	}
	_, err := tx.Exec(ctx,
		"INSERT INTO "+table+" ("+column+", position, product_id, dose) SELECT $1, p.ord - 1, p.product_id, p.dose "+
			"FROM unnest($2::uuid[], $3::text[]) WITH ORDINALITY AS p(product_id, dose, ord)",
		id, ids, doses,
	)
	return err
}

func scanProducts(ids []uuid.UUID, doses []string) ([]care.ProductDose, error) {
	if len(ids) != len(doses) {
		return nil, care.ErrInvalidProduct
	}
	products := make([]care.ProductDose, 0, len(ids))
	for i, id := range ids {
		dose, err := care.ParseDose(doses[i])
		if err != nil {
			return nil, err
		}
		products = append(products, care.ProductDose{ProductID: id, Dose: dose})
	}
	return products, nil
}

func dosingWaterArg(d care.Dosing) any {
	if d.IsZero() || d.IsBottle() {
		return nil
	}
	return d.WaterLitres()
}

func dosingMixArg(d care.Dosing) any {
	if d.IsZero() {
		return nil
	}
	return d.MixMl()
}

func scanDosing(water, mix *float64) (care.Dosing, error) {
	if mix == nil {
		return care.Dosing{}, nil
	}
	if water == nil {
		return care.NewBottle(*mix)
	}
	return care.NewDosing(*water, *mix)
}

func careDateArg(d care.Date) any {
	if d.IsZero() {
		return nil
	}
	return d.Time()
}

func applicationWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation && pgErr.ConstraintName == "care_application_products_unique" {
		return care.ErrDuplicateProduct
	}
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
		switch pgErr.ConstraintName {
		case "care_application_products_product_id_fkey":
			return care.ErrInvalidProduct
		case "care_application_species_species_id_fkey":
			return care.ErrInvalidSpecies
		case "care_application_trees_tree_id_fkey":
			return care.ErrNoTrees
		}
	}
	return fmt.Errorf("failed to write application: %w", err)
}

func scanApplication(row pgx.Row) (*care.Application, error) {
	var (
		data                 care.Data
		appliedOn            time.Time
		method, notes        string
		productIDs           []uuid.UUID
		water, mix           *float64
		doses                []string
		speciesIDs, treeIDs  []uuid.UUID
		caseID               *uuid.UUID
		createdAt, updatedAt time.Time
	)
	err := row.Scan(&data.ID, &data.OwnerID, &appliedOn, &method, &notes, &createdAt, &updatedAt, &water, &mix, &productIDs, &doses, &speciesIDs, &treeIDs,
		&caseID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, care.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read application: %w", err)
	}
	data.Details.AppliedOn = care.DateOf(appliedOn)
	if data.Details.Method, err = care.ParseMethod(method); err != nil {
		return nil, fmt.Errorf("invalid stored application %s: %w", data.ID, err)
	}
	if data.Details.Dosing, err = scanDosing(water, mix); err != nil {
		return nil, fmt.Errorf("invalid stored application %s: %w", data.ID, err)
	}
	if data.Details.Products, err = scanProducts(productIDs, doses); err != nil {
		return nil, fmt.Errorf("invalid stored application %s: %w", data.ID, err)
	}
	if data.Details.Notes, err = care.ParseNotes(notes); err != nil {
		return nil, fmt.Errorf("invalid stored application %s: %w", data.ID, err)
	}
	if caseID != nil {
		data.CaseID = *caseID
	}
	data.SpeciesIDs, data.TreeIDs, data.CreatedAt, data.UpdatedAt = speciesIDs, treeIDs, createdAt, updatedAt
	return care.Restore(&data), nil
}
