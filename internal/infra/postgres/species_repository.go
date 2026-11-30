package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/species"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	foreignKeyViolation = "23503"
	restrictViolation   = "23001"
	speciesColumns      = "id, scientific_name, name_ca, name_en, family, plant_group, foliage, created_at, updated_at"
)

type SpeciesRepository struct {
	pool   *pgxpool.Pool
	tracer trace.Tracer
}

func NewSpeciesRepository(pool *pgxpool.Pool, tracer trace.Tracer) *SpeciesRepository {
	return &SpeciesRepository{pool: pool, tracer: tracer}
}

func (r *SpeciesRepository) FindAll(ctx context.Context) ([]*species.Species, error) {
	ctx, span := r.tracer.Start(ctx, "SpeciesRepository.FindAll")
	defer span.End()
	rows, err := r.pool.Query(ctx, "SELECT "+speciesColumns+" FROM species ORDER BY scientific_name")
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list species: %w", err))
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*species.Species, error) { return scanSpecies(row) })
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetAttributes(attribute.Int("species.count", len(found)))
	span.SetStatus(codes.Ok, "species listed")
	return found, nil
}

func (r *SpeciesRepository) FindByID(ctx context.Context, id uuid.UUID) (*species.Species, error) {
	ctx, span := r.tracer.Start(ctx, "SpeciesRepository.FindByID", trace.WithAttributes(attribute.String("species.id", id.String())))
	defer span.End()
	s, err := scanSpecies(r.pool.QueryRow(ctx, "SELECT "+speciesColumns+" FROM species WHERE id = $1", id))
	if err != nil {
		return nil, recordError(span, err)
	}
	span.SetStatus(codes.Ok, "species found")
	return s, nil
}

func (r *SpeciesRepository) Add(ctx context.Context, s *species.Species) error {
	ctx, span := r.tracer.Start(ctx, "SpeciesRepository.Add", trace.WithAttributes(attribute.String("species.id", s.ID().String())))
	defer span.End()
	d := s.Details()
	_, err := r.pool.Exec(ctx,
		"INSERT INTO species ("+speciesColumns+") VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)",
		s.ID(), d.ScientificName.String(), d.Names.Catalan.String(), d.Names.English.String(), d.Family.String(),
		d.Group.String(), d.Foliage.String(), s.CreatedAt(), s.UpdatedAt(),
	)
	if err != nil {
		return recordError(span, speciesWriteError(err))
	}
	span.SetStatus(codes.Ok, "species added")
	return nil
}

func (r *SpeciesRepository) Update(ctx context.Context, s *species.Species) error {
	ctx, span := r.tracer.Start(ctx, "SpeciesRepository.Update", trace.WithAttributes(attribute.String("species.id", s.ID().String())))
	defer span.End()
	d := s.Details()
	tag, err := r.pool.Exec(ctx,
		`UPDATE species SET scientific_name = $2, name_ca = $3, name_en = $4, family = $5, plant_group = $6, foliage = $7, updated_at = $8
		WHERE id = $1`,
		s.ID(), d.ScientificName.String(), d.Names.Catalan.String(), d.Names.English.String(), d.Family.String(),
		d.Group.String(), d.Foliage.String(), s.UpdatedAt(),
	)
	if err != nil {
		return recordError(span, speciesWriteError(err))
	}
	if tag.RowsAffected() == 0 {
		return recordError(span, species.ErrNotFound)
	}
	span.SetStatus(codes.Ok, "species updated")
	return nil
}

func (r *SpeciesRepository) Delete(ctx context.Context, id uuid.UUID) error {
	ctx, span := r.tracer.Start(ctx, "SpeciesRepository.Delete", trace.WithAttributes(attribute.String("species.id", id.String())))
	defer span.End()
	tag, err := r.pool.Exec(ctx, "DELETE FROM species WHERE id = $1", id)
	if err != nil {
		if isReferenced(err) {
			return recordError(span, species.ErrInUse)
		}
		return recordError(span, fmt.Errorf("failed to delete species: %w", err))
	}
	if tag.RowsAffected() == 0 {
		return recordError(span, species.ErrNotFound)
	}
	span.SetStatus(codes.Ok, "species deleted")
	return nil
}

func (r *SpeciesRepository) FindSelected(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	ctx, span := r.tracer.Start(ctx, "SpeciesRepository.FindSelected", trace.WithAttributes(attribute.String("user.id", userID.String())))
	defer span.End()
	rows, err := r.pool.Query(ctx, "SELECT species_id FROM user_species WHERE user_id = $1", userID)
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to list selected species: %w", err))
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to read selected species: %w", err))
	}
	span.SetStatus(codes.Ok, "selected species listed")
	return ids, nil
}

func (r *SpeciesRepository) ReplaceSelection(ctx context.Context, userID uuid.UUID, speciesIDs []uuid.UUID, at time.Time) error {
	ctx, span := r.tracer.Start(ctx, "SpeciesRepository.ReplaceSelection",
		trace.WithAttributes(attribute.String("user.id", userID.String()), attribute.Int("species.selected", len(speciesIDs))))
	defer span.End()
	if speciesIDs == nil {
		speciesIDs = []uuid.UUID{}
	}
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "DELETE FROM user_species WHERE user_id = $1 AND NOT (species_id = ANY($2))", userID, speciesIDs); err != nil {
			return fmt.Errorf("failed to remove unselected species: %w", err)
		}
		_, err := tx.Exec(ctx,
			`INSERT INTO user_species (user_id, species_id, selected_at) SELECT $1, id, $3 FROM unnest($2::uuid[]) AS id
			ON CONFLICT (user_id, species_id) DO NOTHING`,
			userID, speciesIDs, at,
		)
		if isReferenced(err) {
			return species.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("failed to add selected species: %w", err)
		}
		return nil
	})
	if err != nil {
		return recordError(span, err)
	}
	span.SetStatus(codes.Ok, "species selection replaced")
	return nil
}

func (r *SpeciesRepository) AddToSelection(ctx context.Context, userID, speciesID uuid.UUID, at time.Time) error {
	ctx, span := r.tracer.Start(ctx, "SpeciesRepository.AddToSelection",
		trace.WithAttributes(attribute.String("user.id", userID.String()), attribute.String("species.id", speciesID.String())))
	defer span.End()
	_, err := r.pool.Exec(ctx,
		"INSERT INTO user_species (user_id, species_id, selected_at) VALUES ($1, $2, $3) ON CONFLICT (user_id, species_id) DO NOTHING",
		userID, speciesID, at,
	)
	if isReferenced(err) {
		return recordError(span, species.ErrNotFound)
	}
	if err != nil {
		return recordError(span, fmt.Errorf("failed to add species to the selection: %w", err))
	}
	span.SetStatus(codes.Ok, "species added to the selection")
	return nil
}

func speciesWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return species.ErrScientificNameInUse
	}
	return fmt.Errorf("failed to write species: %w", err)
}

func scanSpecies(row pgx.Row) (*species.Species, error) {
	var (
		id                                                       uuid.UUID
		scientificName, catalan, english, family, group, foliage string
		createdAt, updatedAt                                     time.Time
	)
	err := row.Scan(&id, &scientificName, &catalan, &english, &family, &group, &foliage, &createdAt, &updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, species.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read species: %w", err)
	}
	details, err := speciesDetails(scientificName, catalan, english, family, group, foliage)
	if err != nil {
		return nil, fmt.Errorf("invalid stored species %s: %w", id, err)
	}
	return species.Restore(id, &details, createdAt, updatedAt), nil
}

func speciesDetails(scientificName, catalan, english, family, group, foliage string) (species.Details, error) {
	parsedScientificName, err := species.ParseScientificName(scientificName)
	if err != nil {
		return species.Details{}, err
	}
	parsedCatalan, err := species.ParseName(catalan)
	if err != nil {
		return species.Details{}, err
	}
	parsedEnglish, err := species.ParseName(english)
	if err != nil {
		return species.Details{}, err
	}
	parsedFamily, err := species.ParseFamily(family)
	if err != nil {
		return species.Details{}, err
	}
	parsedGroup, err := species.ParseGroup(group)
	if err != nil {
		return species.Details{}, err
	}
	parsedFoliage, err := species.ParseFoliage(foliage)
	if err != nil {
		return species.Details{}, err
	}
	return species.Details{
		ScientificName: parsedScientificName,
		Names:          species.Names{Catalan: parsedCatalan, English: parsedEnglish},
		Family:         parsedFamily,
		Group:          parsedGroup,
		Foliage:        parsedFoliage,
	}, nil
}
