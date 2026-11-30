//go:build infra

package postgres_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/species"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func findByScientificName(t *testing.T, all []*species.Species, name string) *species.Species {
	t.Helper()
	for _, s := range all {
		if s.Details().ScientificName.String() == name {
			return s
		}
	}
	require.Failf(t, "species not found", name)
	return nil
}

func TestSpeciesRepository(t *testing.T) {
	t.Parallel()
	t.Run(`Given a migrated database,
	when FindAll method is called,
	then it returns the seeded catalog with valid species and varieties`, func(t *testing.T) {
		t.Parallel()
		repo := postgres.NewSpeciesRepository(newPool(t), tracer())

		all, err := repo.FindAll(t.Context())

		require.NoError(t, err)
		require.Len(t, all, 125)
		nejikan := findByScientificName(t, all, "Punica granatum 'Nejikan'").Details()
		require.Equal(t, "Magraner 'Nejikan'", nejikan.Names.Catalan.String())
		require.Equal(t, "Pomegranate 'Nejikan'", nejikan.Names.English.String())
		require.Equal(t, species.Broadleaf, nejikan.Group)
		require.Equal(t, species.Deciduous, nejikan.Foliage)
		require.Equal(t, species.Conifer, findByScientificName(t, all, "Pinus thunbergii 'Kotobuki'").Details().Group)
	})

	t.Run(`Given a migrated database,
	when a species is added, found, updated and deleted,
	then every operation sees the stored data`, func(t *testing.T) {
		t.Parallel()
		repo := postgres.NewSpeciesRepository(newPool(t), tracer())
		s := fixtures.SpeciesBuilder{ID: new(uuid.New()), ScientificName: new("Pinus pentaphylla 'Test'")}.Build()

		require.NoError(t, repo.Add(t.Context(), s))
		found, err := repo.FindByID(t.Context(), s.ID())
		require.NoError(t, err)
		require.Equal(t, s.Details(), found.Details())
		require.True(t, s.CreatedAt().Equal(found.CreatedAt()))

		later := s.CreatedAt().Add(time.Hour)
		details := fixtures.SpeciesBuilder{
			ScientificName: new("Pinus pentaphylla 'Other'"), Catalan: new("Pi pentafil"), Group: new(species.Conifer), Foliage: new(species.Evergreen),
		}.Details()
		require.NoError(t, s.Update(&details, later))
		require.NoError(t, repo.Update(t.Context(), s))
		found, err = repo.FindByID(t.Context(), s.ID())
		require.NoError(t, err)
		require.Equal(t, details, found.Details())
		require.True(t, later.Equal(found.UpdatedAt()))

		require.NoError(t, repo.Delete(t.Context(), s.ID()))
		_, err = repo.FindByID(t.Context(), s.ID())
		require.ErrorIs(t, err, species.ErrNotFound)
	})

	t.Run(`Given the seeded catalog,
	when species with a repeated scientific name or unknown ids are written,
	then it returns the domain errors`, func(t *testing.T) {
		t.Parallel()
		repo := postgres.NewSpeciesRepository(newPool(t), tracer())

		repeated := fixtures.SpeciesBuilder{ID: new(uuid.New()), ScientificName: new("PUNICA GRANATUM 'nejikan'")}.Build()
		require.ErrorIs(t, repo.Add(t.Context(), repeated), species.ErrScientificNameInUse)
		all, err := repo.FindAll(t.Context())
		require.NoError(t, err)
		om := findByScientificName(t, all, "Ulmus minor")
		require.NoError(t, om.Update(new(fixtures.SpeciesBuilder{ScientificName: new("Ulmus parvifolia")}.Details()), time.Now()))
		require.ErrorIs(t, repo.Update(t.Context(), om), species.ErrScientificNameInUse)
		require.ErrorIs(t, repo.Update(t.Context(), fixtures.SpeciesBuilder{ID: new(uuid.New())}.Build()), species.ErrNotFound)
		require.ErrorIs(t, repo.Delete(t.Context(), uuid.New()), species.ErrNotFound)
	})

	t.Run(`Given a user and the seeded catalog,
	when the selection of the user is replaced,
	then it keeps only the selected species and rejects unknown ones`, func(t *testing.T) {
		t.Parallel()
		pool := newPool(t)
		repo := postgres.NewSpeciesRepository(pool, tracer())
		owner := fixtures.UserBuilder{}.Build()
		require.NoError(t, postgres.NewUserRepository(pool, tracer()).Add(t.Context(), owner))
		other := fixtures.UserBuilder{ID: new(uuid.New()), Email: new("anna@example.com"), Role: new(user.RoleMember)}.Build()
		require.NoError(t, postgres.NewUserRepository(pool, tracer()).Add(t.Context(), other))
		all, err := repo.FindAll(t.Context())
		require.NoError(t, err)
		pine, elm := all[0].ID(), all[1].ID()
		at := fixtures.CreatedAt

		selected, err := repo.FindSelected(t.Context(), owner.ID())
		require.NoError(t, err)
		require.Empty(t, selected)

		require.NoError(t, repo.ReplaceSelection(t.Context(), owner.ID(), []uuid.UUID{pine, elm}, at))
		require.NoError(t, repo.ReplaceSelection(t.Context(), other.ID(), []uuid.UUID{pine}, at))
		selected, err = repo.FindSelected(t.Context(), owner.ID())
		require.NoError(t, err)
		require.ElementsMatch(t, []uuid.UUID{pine, elm}, selected)

		require.NoError(t, repo.ReplaceSelection(t.Context(), owner.ID(), []uuid.UUID{elm}, at))
		require.ErrorIs(t, repo.ReplaceSelection(t.Context(), owner.ID(), []uuid.UUID{pine, uuid.New()}, at), species.ErrNotFound)
		selected, err = repo.FindSelected(t.Context(), owner.ID())
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{elm}, selected)

		require.ErrorIs(t, repo.Delete(t.Context(), pine), species.ErrInUse)
		require.NoError(t, repo.ReplaceSelection(t.Context(), other.ID(), nil, at))
		require.NoError(t, repo.Delete(t.Context(), pine))
		selected, err = repo.FindSelected(t.Context(), other.ID())
		require.NoError(t, err)
		require.Empty(t, selected)
	})
}
