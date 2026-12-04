package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const treeColumns = "id, owner_id, species_id, name, acquired_on, source, status, notes, cover_photo_id, created_at, updated_at, deleted_at"

type TreeRepository struct {
	pool   *pgxpool.Pool
	tracer trace.Tracer
}

func NewTreeRepository(pool *pgxpool.Pool, tracer trace.Tracer) *TreeRepository {
	return &TreeRepository{pool: pool, tracer: tracer}
}

func (r *TreeRepository) FindByOwner(ctx context.Context, ownerID uuid.UUID) ([]*tree.Tree, error) {
	ctx, span := r.tracer.Start(ctx, "TreeRepository.FindByOwner", trace.WithAttributes(attribute.String("user.id", ownerID.String())))
	defer span.End()
	rows, err := r.pool.Query(ctx, "SELECT "+treeColumns+" FROM trees WHERE owner_id = $1 ORDER BY name", ownerID)
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list trees: %w", err))
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*tree.Tree, error) { return scanTree(row) })
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("trees.count", len(found)))
	span.SetStatus(codes.Ok, "trees listed")
	return found, nil
}

func (r *TreeRepository) CountActiveBySpecies(ctx context.Context, ownerID uuid.UUID) (map[uuid.UUID]int, error) {
	ctx, span := r.tracer.Start(ctx, "TreeRepository.CountActiveBySpecies", trace.WithAttributes(attribute.String("user.id", ownerID.String())))
	defer span.End()
	rows, err := r.pool.Query(ctx,
		"SELECT species_id, count(*) FROM trees WHERE owner_id = $1 AND status = $2 AND deleted_at IS NULL GROUP BY species_id", ownerID, tree.Active.String())
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to count active trees: %w", err))
	}
	counts := map[uuid.UUID]int{}
	var (
		speciesID uuid.UUID
		count     int
	)
	_, err = pgx.ForEachRow(rows, []any{&speciesID, &count}, func() error {
		counts[speciesID] = count
		return nil
	})
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to read active trees: %w", err))
	}
	span.SetStatus(codes.Ok, "active trees counted")
	return counts, nil
}

func (r *TreeRepository) FindByID(ctx context.Context, id uuid.UUID) (*tree.Tree, error) {
	ctx, span := r.tracer.Start(ctx, "TreeRepository.FindByID", trace.WithAttributes(attribute.String("tree.id", id.String())))
	defer span.End()
	t, err := scanTree(r.pool.QueryRow(ctx, "SELECT "+treeColumns+" FROM trees WHERE id = $1", id))
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "tree found")
	return t, nil
}

func (r *TreeRepository) Add(ctx context.Context, t *tree.Tree) error {
	ctx, span := r.tracer.Start(ctx, "TreeRepository.Add", trace.WithAttributes(attribute.String("tree.id", t.ID().String())))
	defer span.End()
	d := t.Details()
	_, err := r.pool.Exec(ctx,
		"INSERT INTO trees ("+treeColumns+") VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)",
		t.ID(), t.OwnerID(), d.SpeciesID, d.Name.String(), dateArg(d.AcquiredOn), d.Source.String(), d.Status.String(), d.Notes.String(),
		nullableID(t.Cover()), t.CreatedAt(), t.UpdatedAt(), nullableTime(t.DeletedAt()),
	)
	if err != nil {
		return recordError(span, treeWriteError(err))
	}
	span.SetStatus(codes.Ok, "tree added")
	return nil
}

func (r *TreeRepository) Update(ctx context.Context, t *tree.Tree) error {
	ctx, span := r.tracer.Start(ctx, "TreeRepository.Update", trace.WithAttributes(attribute.String("tree.id", t.ID().String())))
	defer span.End()
	d := t.Details()
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			`UPDATE trees SET species_id = $2, name = $3, acquired_on = $4, source = $5, status = $6, notes = $7, cover_photo_id = $8, updated_at = $9
			WHERE id = $1`,
			t.ID(), d.SpeciesID, d.Name.String(), dateArg(d.AcquiredOn), d.Source.String(), d.Status.String(), d.Notes.String(), nullableID(t.Cover()),
			t.UpdatedAt(),
		)
		if err != nil {
			return treeWriteError(err)
		}
		if tag.RowsAffected() == 0 {
			return tree.ErrNotFound
		}
		if d.Status == tree.Active {
			return nil
		}
		if _, err := tx.Exec(ctx, "DELETE FROM planned_work_trees WHERE tree_id = $1", t.ID()); err != nil {
			return fmt.Errorf("failed to remove the tree from its planned works: %w", err)
		}
		if err := removeTreeFromMemos(ctx, tx, t.ID()); err != nil {
			return err
		}
		return deleteEmptyPlans(ctx, tx, t.OwnerID())
	})
	if err != nil {
		return recordError(span, err)
	}
	span.SetStatus(codes.Ok, "tree updated")
	return nil
}

func (r *TreeRepository) MarkDeleted(ctx context.Context, t *tree.Tree) error {
	ctx, span := r.tracer.Start(ctx, "TreeRepository.MarkDeleted", trace.WithAttributes(attribute.String("tree.id", t.ID().String())))
	defer span.End()
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "UPDATE trees SET deleted_at = $2, updated_at = $3 WHERE id = $1 AND deleted_at IS NULL", t.ID(), t.DeletedAt(), t.UpdatedAt())
		if err != nil {
			return fmt.Errorf("failed to mark tree as deleted: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return tree.ErrNotFound
		}
		if _, err := tx.Exec(ctx, "DELETE FROM planned_work_trees WHERE tree_id = $1", t.ID()); err != nil {
			return fmt.Errorf("failed to remove the tree from its planned works: %w", err)
		}
		if err := removeTreeFromMemos(ctx, tx, t.ID()); err != nil {
			return err
		}
		return deleteEmptyPlans(ctx, tx, t.OwnerID())
	})
	if err != nil {
		return recordError(span, err)
	}
	span.SetStatus(codes.Ok, "tree marked as deleted")
	return nil
}

func (r *TreeRepository) Delete(ctx context.Context, id uuid.UUID) error {
	ctx, span := r.tracer.Start(ctx, "TreeRepository.Delete", trace.WithAttributes(attribute.String("tree.id", id.String())))
	defer span.End()
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if err := removeTreeFromMemos(ctx, tx, id); err != nil {
			return err
		}
		var ownerID uuid.UUID
		err := tx.QueryRow(ctx, "DELETE FROM trees WHERE id = $1 RETURNING owner_id", id).Scan(&ownerID)
		if errors.Is(err, pgx.ErrNoRows) {
			return tree.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("failed to delete tree: %w", err)
		}
		return deleteEmptyPlans(ctx, tx, ownerID)
	})
	if err != nil {
		return recordError(span, err)
	}
	span.SetStatus(codes.Ok, "tree deleted")
	return nil
}

func (r *TreeRepository) Recover(ctx context.Context, t *tree.Tree) error {
	ctx, span := r.tracer.Start(ctx, "TreeRepository.Recover", trace.WithAttributes(attribute.String("tree.id", t.ID().String())))
	defer span.End()
	tag, err := r.pool.Exec(ctx, "UPDATE trees SET deleted_at = NULL, updated_at = $2 WHERE id = $1 AND deleted_at IS NOT NULL", t.ID(), t.UpdatedAt())
	if err != nil {
		return recordError(span, fmt.Errorf("failed to recover tree: %w", err))
	}
	if tag.RowsAffected() == 0 {
		return recordError(span, tree.ErrNotFound)
	}
	span.SetStatus(codes.Ok, "tree recovered")
	return nil
}

func nullableTime(at time.Time) any {
	if at.IsZero() {
		return nil
	}
	return at
}

func dateArg(d tree.Date) any {
	if d.IsZero() {
		return nil
	}
	return d.Time()
}

func treeWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "trees_cover_photo_id_fkey" {
		return photo.ErrNotFound
	}
	if isReferenced(err) {
		return tree.ErrInvalidSpecies
	}
	return fmt.Errorf("failed to write tree: %w", err)
}

func scanTree(row pgx.Row) (*tree.Tree, error) {
	var (
		id, ownerID, speciesID     uuid.UUID
		name, source, status, note string
		acquiredOn                 *time.Time
		cover                      *uuid.UUID
		createdAt, updatedAt       time.Time
		deletedAt                  *time.Time
	)
	err := row.Scan(&id, &ownerID, &speciesID, &name, &acquiredOn, &source, &status, &note, &cover, &createdAt, &updatedAt, &deletedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, tree.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read tree: %w", err)
	}
	details, err := treeDetails(name, speciesID, acquiredOn, source, status, note)
	if err != nil {
		return nil, fmt.Errorf("invalid stored tree %s: %w", id, err)
	}
	coverID := uuid.Nil
	if cover != nil {
		coverID = *cover
	}
	var deleted time.Time
	if deletedAt != nil {
		deleted = *deletedAt
	}
	return tree.Restore(id, ownerID, &details, coverID, createdAt, updatedAt, deleted), nil
}

func treeDetails(name string, speciesID uuid.UUID, acquiredOn *time.Time, source, status, notes string) (tree.Details, error) {
	d := tree.Details{SpeciesID: speciesID}
	var err error
	if d.Name, err = tree.ParseName(name); err != nil {
		return tree.Details{}, err
	}
	if acquiredOn != nil {
		d.AcquiredOn = tree.DateOf(*acquiredOn)
	}
	if d.Source, err = tree.ParseSource(source); err != nil {
		return tree.Details{}, err
	}
	if d.Status, err = tree.ParseStatus(status); err != nil {
		return tree.Details{}, err
	}
	if d.Notes, err = tree.ParseNotes(notes); err != nil {
		return tree.Details{}, err
	}
	return d, nil
}
