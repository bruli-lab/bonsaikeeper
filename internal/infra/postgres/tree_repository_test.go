//go:build infra

package postgres_test

import (
	"slices"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/species"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestTreeRepository(t *testing.T) {
	t.Parallel()
	t.Run(`Given two users and the seeded species,
	when trees are added, found, updated and deleted,
	then every operation sees the stored data and each user only lists own trees`, func(t *testing.T) {
		t.Parallel()
		pool := newPool(t)
		repo := postgres.NewTreeRepository(pool, tracer())
		all, err := postgres.NewSpeciesRepository(pool, tracer()).FindAll(t.Context())
		require.NoError(t, err)
		nejikan := findByScientificName(t, all, "Punica granatum 'Nejikan'").ID()
		kotobuki := findByScientificName(t, all, "Pinus thunbergii 'Kotobuki'").ID()
		owner, other := addUsers(t, pool)
		pomegranate := fixtures.TreeBuilder{ID: new(uuid.New()), OwnerID: &owner, SpeciesID: &nejikan}.Build()
		pine := fixtures.TreeBuilder{ID: new(uuid.New()), OwnerID: &owner, SpeciesID: &kotobuki, Name: new("Pi negre"), AcquiredOn: new("")}.Build()

		require.NoError(t, repo.Add(t.Context(), pomegranate))
		require.NoError(t, repo.Add(t.Context(), pine))
		found, err := repo.FindByID(t.Context(), pomegranate.ID())
		require.NoError(t, err)
		require.Equal(t, pomegranate.Details(), found.Details())
		require.Equal(t, owner, found.OwnerID())
		require.True(t, pomegranate.CreatedAt().Equal(found.CreatedAt()))
		found, err = repo.FindByID(t.Context(), pine.ID())
		require.NoError(t, err)
		require.True(t, found.Details().AcquiredOn.IsZero())

		trees, err := repo.FindByOwner(t.Context(), owner)
		require.NoError(t, err)
		require.Len(t, trees, 2)
		trees, err = repo.FindByOwner(t.Context(), other)
		require.NoError(t, err)
		require.Empty(t, trees)
		deadPine := fixtures.TreeBuilder{ID: new(uuid.New()), OwnerID: &owner, SpeciesID: &kotobuki, Name: new("Pi mort"), Status: new(tree.Dead)}.Build()
		require.NoError(t, repo.Add(t.Context(), deadPine))
		bought := fixtures.TreeBuilder{ID: new(uuid.New()), OwnerID: &owner, SpeciesID: &kotobuki, Name: new("Pi petit"), Source: new(tree.Online)}.Build()
		require.NoError(t, repo.Add(t.Context(), bought))
		found, err = repo.FindByID(t.Context(), bought.ID())
		require.NoError(t, err)
		require.Equal(t, tree.Online, found.Details().Source)
		counts, err := repo.CountActiveBySpecies(t.Context(), owner)
		require.NoError(t, err)
		require.Equal(t, map[uuid.UUID]int{nejikan: 1, kotobuki: 2}, counts)
		counts, err = repo.CountActiveBySpecies(t.Context(), other)
		require.NoError(t, err)
		require.Empty(t, counts)

		later := fixtures.CreatedAt.Add(time.Hour)
		details := fixtures.TreeBuilder{SpeciesID: &kotobuki, Name: new("Kotobuki"), Status: new(tree.Sold), Source: new(tree.UnknownSource), Notes: new("")}.Details()
		require.NoError(t, pomegranate.Update(&details, later))
		require.NoError(t, repo.Update(t.Context(), pomegranate))
		found, err = repo.FindByID(t.Context(), pomegranate.ID())
		require.NoError(t, err)
		require.Equal(t, details, found.Details())
		require.True(t, later.Equal(found.UpdatedAt()))

		require.NoError(t, repo.Delete(t.Context(), pine.ID()))
		_, err = repo.FindByID(t.Context(), pine.ID())
		require.ErrorIs(t, err, tree.ErrNotFound)

		deletedAt := later.Add(time.Hour)
		pomegranate.Delete(deletedAt)
		require.NoError(t, repo.MarkDeleted(t.Context(), pomegranate))
		require.ErrorIs(t, repo.MarkDeleted(t.Context(), pomegranate), tree.ErrNotFound)
		found, err = repo.FindByID(t.Context(), pomegranate.ID())
		require.NoError(t, err)
		require.True(t, found.Deleted())
		require.True(t, deletedAt.Equal(found.DeletedAt()))
		require.Equal(t, details, found.Details())
		owned, err := repo.FindByOwner(t.Context(), owner)
		require.NoError(t, err)
		require.True(t, slices.ContainsFunc(owned, func(t *tree.Tree) bool { return t.ID() == pomegranate.ID() }))
		before, err := repo.CountActiveBySpecies(t.Context(), owner)
		require.NoError(t, err)
		bought.Delete(deletedAt)
		require.NoError(t, repo.MarkDeleted(t.Context(), bought))
		after, err := repo.CountActiveBySpecies(t.Context(), owner)
		require.NoError(t, err)
		require.Equal(t, before[kotobuki]-1, after[kotobuki])

		recoveredAt := deletedAt.Add(time.Hour)
		bought.Recover(recoveredAt)
		require.NoError(t, repo.Recover(t.Context(), bought))
		require.ErrorIs(t, repo.Recover(t.Context(), bought), tree.ErrNotFound)
		found, err = repo.FindByID(t.Context(), bought.ID())
		require.NoError(t, err)
		require.False(t, found.Deleted())
		require.True(t, recoveredAt.Equal(found.UpdatedAt()))
		after, err = repo.CountActiveBySpecies(t.Context(), owner)
		require.NoError(t, err)
		require.Equal(t, before[kotobuki], after[kotobuki])
	})

	t.Run(`Given a tree of a species,
	when unknown trees or species are written and the species is deleted,
	then it returns the domain errors`, func(t *testing.T) {
		t.Parallel()
		pool := newPool(t)
		repo := postgres.NewTreeRepository(pool, tracer())
		speciesRepo := postgres.NewSpeciesRepository(pool, tracer())
		owner, _ := addUsers(t, pool)
		s := fixtures.SpeciesBuilder{ID: new(uuid.New()), ScientificName: new("Pinus pentaphylla 'Tree test'")}.Build()
		require.NoError(t, speciesRepo.Add(t.Context(), s))
		speciesID := s.ID()
		require.NoError(t, repo.Add(t.Context(), fixtures.TreeBuilder{ID: new(uuid.New()), OwnerID: &owner, SpeciesID: &speciesID}.Build()))

		require.ErrorIs(t, repo.Add(t.Context(), fixtures.TreeBuilder{ID: new(uuid.New()), OwnerID: &owner, SpeciesID: new(uuid.New())}.Build()), tree.ErrInvalidSpecies)
		require.ErrorIs(t, repo.Update(t.Context(), fixtures.TreeBuilder{ID: new(uuid.New()), OwnerID: &owner, SpeciesID: &speciesID}.Build()), tree.ErrNotFound)
		require.ErrorIs(t, repo.Delete(t.Context(), uuid.New()), tree.ErrNotFound)
		_, err := repo.FindByID(t.Context(), uuid.New())
		require.ErrorIs(t, err, tree.ErrNotFound)
		require.ErrorIs(t, speciesRepo.Delete(t.Context(), speciesID), species.ErrInUse)
	})
}
