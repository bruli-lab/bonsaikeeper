package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	photoColumns = "id, owner_id, tree_id, product_id, format, width, height, size_bytes, taken_on, caption, created_at, updated_at, case_id"
	photoInsert  = "INSERT INTO photos (" + photoColumns + ") VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)"
	photoOrder   = " ORDER BY taken_on DESC, created_at DESC, id"
)

type PhotoRepository struct {
	pool   *pgxpool.Pool
	tracer trace.Tracer
}

func NewPhotoRepository(pool *pgxpool.Pool, tracer trace.Tracer) *PhotoRepository {
	return &PhotoRepository{pool: pool, tracer: tracer}
}

func (r *PhotoRepository) FindByID(ctx context.Context, id uuid.UUID) (*photo.Photo, error) {
	ctx, span := r.tracer.Start(ctx, "PhotoRepository.FindByID", trace.WithAttributes(attribute.String("photo.id", id.String())))
	defer span.End()
	p, err := scanPhoto(r.pool.QueryRow(ctx, "SELECT "+photoColumns+" FROM photos WHERE id = $1", id))
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "photo found")
	return p, nil
}

func (r *PhotoRepository) FindByTree(ctx context.Context, treeID uuid.UUID) ([]*photo.Photo, error) {
	ctx, span := r.tracer.Start(ctx, "PhotoRepository.FindByTree", trace.WithAttributes(attribute.String("tree.id", treeID.String())))
	defer span.End()
	rows, err := r.pool.Query(ctx, "SELECT "+photoColumns+" FROM photos WHERE tree_id = $1"+photoOrder, treeID)
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list photos: %w", err))
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*photo.Photo, error) { return scanPhoto(row) })
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("photos.count", len(found)))
	span.SetStatus(codes.Ok, "photos listed")
	return found, nil
}

func (r *PhotoRepository) FindByCase(ctx context.Context, caseID uuid.UUID) ([]*photo.Photo, error) {
	ctx, span := r.tracer.Start(ctx, "PhotoRepository.FindByCase", trace.WithAttributes(attribute.String("case.id", caseID.String())))
	defer span.End()
	rows, err := r.pool.Query(ctx, "SELECT "+photoColumns+" FROM photos WHERE case_id = $1"+photoOrder, caseID)
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list case photos: %w", err))
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*photo.Photo, error) { return scanPhoto(row) })
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "case photos listed")
	return found, nil
}

func (r *PhotoRepository) FindLabel(ctx context.Context, productID uuid.UUID) (*photo.Photo, error) {
	ctx, span := r.tracer.Start(ctx, "PhotoRepository.FindLabel", trace.WithAttributes(attribute.String("product.id", productID.String())))
	defer span.End()
	p, err := scanPhoto(r.pool.QueryRow(ctx, "SELECT "+photoColumns+" FROM photos WHERE product_id = $1", productID))
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "label found")
	return p, nil
}

func (r *PhotoRepository) FindLatest(ctx context.Context, ownerID uuid.UUID, limit int) ([]*photo.Photo, error) {
	ctx, span := r.tracer.Start(ctx, "PhotoRepository.FindLatest", trace.WithAttributes(attribute.String("user.id", ownerID.String())))
	defer span.End()
	rows, err := r.pool.Query(ctx, "SELECT "+photoColumns+" FROM photos WHERE owner_id = $1 AND tree_id IS NOT NULL"+photoOrder+" LIMIT $2", ownerID, limit)
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list latest photos: %w", err))
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*photo.Photo, error) { return scanPhoto(row) })
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("photos.count", len(found)))
	span.SetStatus(codes.Ok, "latest photos listed")
	return found, nil
}

func (r *PhotoRepository) FindByOwner(ctx context.Context, ownerID uuid.UUID) ([]*photo.Photo, error) {
	ctx, span := r.tracer.Start(ctx, "PhotoRepository.FindByOwner", trace.WithAttributes(attribute.String("user.id", ownerID.String())))
	defer span.End()
	rows, err := r.pool.Query(ctx, "SELECT "+photoColumns+" FROM photos WHERE owner_id = $1"+photoOrder, ownerID)
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list the photos of the owner: %w", err))
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*photo.Photo, error) { return scanPhoto(row) })
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("photos.count", len(found)))
	span.SetStatus(codes.Ok, "photos of the owner listed")
	return found, nil
}

func (r *PhotoRepository) Covers(ctx context.Context, ownerID uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
	ctx, span := r.tracer.Start(ctx, "PhotoRepository.Covers", trace.WithAttributes(attribute.String("user.id", ownerID.String())))
	defer span.End()
	rows, err := r.pool.Query(ctx, `SELECT t.id, COALESCE(t.cover_photo_id, latest.id)
		FROM trees t
		LEFT JOIN LATERAL (SELECT id FROM photos p WHERE p.tree_id = t.id`+photoOrder+` LIMIT 1) latest ON true
		WHERE t.owner_id = $1 AND COALESCE(t.cover_photo_id, latest.id) IS NOT NULL`, ownerID)
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list covers: %w", err))
	}
	covers := map[uuid.UUID]uuid.UUID{}
	var treeID, photoID uuid.UUID
	if _, err = pgx.ForEachRow(rows, []any{&treeID, &photoID}, func() error {
		covers[treeID] = photoID
		return nil
	}); err != nil {
		return nil, recordError(span, fmt.Errorf("failed to read covers: %w", err))
	}
	span.SetStatus(codes.Ok, "covers listed")
	return covers, nil
}

func (r *PhotoRepository) Add(ctx context.Context, p *photo.Photo) error {
	ctx, span := r.tracer.Start(ctx, "PhotoRepository.Add", trace.WithAttributes(attribute.String("photo.id", p.ID().String())))
	defer span.End()
	if _, err := r.pool.Exec(ctx, photoInsert, photoArgs(p)...); err != nil {
		return recordError(span, photoWriteError(err))
	}
	span.SetStatus(codes.Ok, "photo added")
	return nil
}

func (r *PhotoRepository) ReplaceLabel(ctx context.Context, p *photo.Photo) (uuid.UUID, error) {
	ctx, span := r.tracer.Start(ctx, "PhotoRepository.ReplaceLabel", trace.WithAttributes(
		attribute.String("photo.id", p.ID().String()), attribute.String("product.id", p.ProductID().String()),
	))
	defer span.End()
	previous := uuid.Nil
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, "DELETE FROM photos WHERE product_id = $1 RETURNING id", p.ProductID()).Scan(&previous)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("failed to remove the previous label: %w", err)
		}
		if _, err = tx.Exec(ctx, photoInsert, photoArgs(p)...); err != nil {
			return photoWriteError(err)
		}
		return nil
	})
	if err != nil {
		return uuid.Nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "label replaced")
	return previous, nil
}

func (r *PhotoRepository) Update(ctx context.Context, p *photo.Photo) error {
	ctx, span := r.tracer.Start(ctx, "PhotoRepository.Update", trace.WithAttributes(attribute.String("photo.id", p.ID().String())))
	defer span.End()
	tag, err := r.pool.Exec(ctx, "UPDATE photos SET taken_on = $2, caption = $3, updated_at = $4 WHERE id = $1",
		p.ID(), p.TakenOn().Time(), p.Caption().String(), p.UpdatedAt())
	if err != nil {
		return recordError(span, photoWriteError(err))
	}
	if tag.RowsAffected() == 0 {
		return recordError(span, photo.ErrNotFound)
	}
	span.SetStatus(codes.Ok, "photo updated")
	return nil
}

func (r *PhotoRepository) Delete(ctx context.Context, id uuid.UUID) error {
	ctx, span := r.tracer.Start(ctx, "PhotoRepository.Delete", trace.WithAttributes(attribute.String("photo.id", id.String())))
	defer span.End()
	tag, err := r.pool.Exec(ctx, "DELETE FROM photos WHERE id = $1", id)
	if err != nil {
		return recordError(span, fmt.Errorf("failed to delete photo: %w", err))
	}
	if tag.RowsAffected() == 0 {
		return recordError(span, photo.ErrNotFound)
	}
	span.SetStatus(codes.Ok, "photo deleted")
	return nil
}

func photoArgs(p *photo.Photo) []any {
	f := p.File()
	return []any{
		p.ID(), p.OwnerID(), nullableID(p.TreeID()), nullableID(p.ProductID()), f.Format.String(), f.Width, f.Height, f.Bytes,
		p.TakenOn().Time(), p.Caption().String(), p.CreatedAt(), p.UpdatedAt(), nullableID(p.CaseID()),
	}
}

func nullableID(id uuid.UUID) any {
	if id == uuid.Nil {
		return nil
	}
	return id
}

func photoWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
		return photo.ErrInvalidSubject
	}
	return fmt.Errorf("failed to write photo: %w", err)
}

func scanPhoto(row pgx.Row) (*photo.Photo, error) {
	var (
		d                 photo.Data
		treeID, productID *uuid.UUID
		caseID            *uuid.UUID
		format, caption   string
		takenOn           time.Time
	)
	err := row.Scan(&d.ID, &d.OwnerID, &treeID, &productID, &format, &d.File.Width, &d.File.Height, &d.File.Bytes,
		&takenOn, &caption, &d.CreatedAt, &d.UpdatedAt, &caseID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, photo.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read photo: %w", err)
	}
	if treeID != nil {
		d.TreeID = *treeID
	}
	if productID != nil {
		d.ProductID = *productID
	}
	if caseID != nil {
		d.CaseID = *caseID
	}
	if d.File.Format, err = photo.ParseFormat(format); err != nil {
		return nil, fmt.Errorf("invalid stored photo %s: %w", d.ID, err)
	}
	if d.Caption, err = photo.ParseCaption(caption); err != nil {
		return nil, fmt.Errorf("invalid stored photo %s: %w", d.ID, err)
	}
	d.TakenOn = photo.DateOf(takenOn)
	return photo.Restore(&d), nil
}
