//go:build infra

package postgres_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func addTree(t *testing.T, pool *pgxpool.Pool, ownerID uuid.UUID, name string) *tree.Tree {
	t.Helper()
	all, err := postgres.NewSpeciesRepository(pool, tracer()).FindAll(t.Context())
	require.NoError(t, err)
	speciesID := findByScientificName(t, all, "Punica granatum 'Nejikan'").ID()
	tr := fixtures.TreeBuilder{ID: new(uuid.New()), OwnerID: &ownerID, SpeciesID: &speciesID, Name: &name}.Build()
	require.NoError(t, postgres.NewTreeRepository(pool, tracer()).Add(t.Context(), tr))
	return tr
}

func photoIDs(photos []*photo.Photo) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(photos))
	for _, p := range photos {
		ids = append(ids, p.ID())
	}
	return ids
}

func TestPhotoRepository_TreePhotos(t *testing.T) {
	t.Parallel()
	t.Run(`Given two trees with photos,
	when photos are added, listed, described, chosen as cover and deleted,
	then every operation sees the stored data`, func(t *testing.T) {
		t.Parallel()
		pool := newPool(t)
		repo := postgres.NewPhotoRepository(pool, tracer())
		trees := postgres.NewTreeRepository(pool, tracer())
		owner, other := addUsers(t, pool)
		first, second := addTree(t, pool, owner, "Magraner"), addTree(t, pool, owner, "Om")
		addTree(t, pool, other, "Olivera")
		older := fixtures.PhotoBuilder{ID: new(uuid.New()), OwnerID: &owner, TreeID: new(first.ID()), TakenOn: new("2024-05-01")}.Build()
		newer := fixtures.PhotoBuilder{
			ID: new(uuid.New()), OwnerID: &owner, TreeID: new(first.ID()), TakenOn: new("2026-05-01"), Caption: new(""),
			File: &photo.File{Format: photo.WebP, Width: 1200, Height: 1600, Bytes: 54321},
		}.Build()
		single := fixtures.PhotoBuilder{ID: new(uuid.New()), OwnerID: &owner, TreeID: new(second.ID())}.Build()

		for _, p := range []*photo.Photo{older, newer, single} {
			require.NoError(t, repo.Add(t.Context(), p))
		}

		found, err := repo.FindByID(t.Context(), newer.ID())
		require.NoError(t, err)
		require.Equal(t, newer.File(), found.File())
		require.Equal(t, first.ID(), found.TreeID())
		require.Equal(t, uuid.Nil, found.ProductID())
		require.Equal(t, owner, found.OwnerID())
		require.Equal(t, "2026-05-01", found.TakenOn().String())
		require.Empty(t, found.Caption().String())
		require.True(t, newer.CreatedAt().Equal(found.CreatedAt()))
		listed, err := repo.FindByTree(t.Context(), first.ID())
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{newer.ID(), older.ID()}, photoIDs(listed))
		require.Equal(t, "After the spring pruning.", listed[1].Caption().String())
		covers, err := repo.Covers(t.Context(), owner)
		require.NoError(t, err)
		require.Equal(t, map[uuid.UUID]uuid.UUID{first.ID(): newer.ID(), second.ID(): single.ID()}, covers)
		covers, err = repo.Covers(t.Context(), other)
		require.NoError(t, err)
		require.Empty(t, covers)
		latest, err := repo.FindLatest(t.Context(), owner, 2)
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{newer.ID(), single.ID()}, photoIDs(latest))
		latest, err = repo.FindLatest(t.Context(), other, 2)
		require.NoError(t, err)
		require.Empty(t, latest)

		later := fixtures.CreatedAt.Add(time.Hour)
		first.SetCover(older.ID(), later)
		require.NoError(t, trees.Update(t.Context(), first))
		stored, err := trees.FindByID(t.Context(), first.ID())
		require.NoError(t, err)
		require.Equal(t, older.ID(), stored.Cover())
		covers, err = repo.Covers(t.Context(), owner)
		require.NoError(t, err)
		require.Equal(t, older.ID(), covers[first.ID()])

		date, err := photo.ParseDate("2023-01-02")
		require.NoError(t, err)
		caption, err := photo.ParseCaption("First styling")
		require.NoError(t, err)
		require.NoError(t, newer.Describe(date, caption, later))
		require.NoError(t, repo.Update(t.Context(), newer))
		found, err = repo.FindByID(t.Context(), newer.ID())
		require.NoError(t, err)
		require.Equal(t, "2023-01-02", found.TakenOn().String())
		require.Equal(t, "First styling", found.Caption().String())
		require.True(t, later.Equal(found.UpdatedAt()))

		require.NoError(t, repo.Delete(t.Context(), older.ID()))
		stored, err = trees.FindByID(t.Context(), first.ID())
		require.NoError(t, err)
		require.Equal(t, uuid.Nil, stored.Cover())
		covers, err = repo.Covers(t.Context(), owner)
		require.NoError(t, err)
		require.Equal(t, newer.ID(), covers[first.ID()])
		require.ErrorIs(t, repo.Delete(t.Context(), older.ID()), photo.ErrNotFound)
		require.ErrorIs(t, repo.Update(t.Context(), older), photo.ErrNotFound)
		_, err = repo.FindByID(t.Context(), older.ID())
		require.ErrorIs(t, err, photo.ErrNotFound)

		require.NoError(t, trees.Delete(t.Context(), first.ID()))
		_, err = repo.FindByID(t.Context(), newer.ID())
		require.ErrorIs(t, err, photo.ErrNotFound)
	})

	t.Run(`Given a tree,
	when a photo of an unknown tree is added or an unknown photo is chosen as cover,
	then it returns the domain errors`, func(t *testing.T) {
		t.Parallel()
		pool := newPool(t)
		repo := postgres.NewPhotoRepository(pool, tracer())
		owner, _ := addUsers(t, pool)
		tr := addTree(t, pool, owner, "Magraner")

		err := repo.Add(t.Context(), fixtures.PhotoBuilder{ID: new(uuid.New()), OwnerID: &owner, TreeID: new(uuid.New())}.Build())
		require.ErrorIs(t, err, photo.ErrInvalidSubject)

		tr.SetCover(uuid.New(), fixtures.CreatedAt)
		require.ErrorIs(t, postgres.NewTreeRepository(pool, tracer()).Update(t.Context(), tr), photo.ErrNotFound)
	})
}

func TestPhotoRepository_Labels(t *testing.T) {
	t.Parallel()
	t.Run(`Given a private product,
	when its label is replaced twice and the product is deleted,
	then only the last label is kept and it is gone with the product`, func(t *testing.T) {
		t.Parallel()
		pool := newPool(t)
		repo := postgres.NewPhotoRepository(pool, tracer())
		products := postgres.NewProductRepository(pool, tracer())
		owner, _ := addUsers(t, pool)
		p := fixtures.ProductBuilder{ID: new(uuid.New()), OwnerID: &owner, Name: new("Topas")}.Build()
		require.NoError(t, products.Add(t.Context(), p))
		first := fixtures.PhotoBuilder{ID: new(uuid.New()), OwnerID: &owner, ProductID: new(p.ID())}.Build()
		second := fixtures.PhotoBuilder{ID: new(uuid.New()), OwnerID: &owner, ProductID: new(p.ID())}.Build()

		_, err := repo.FindLabel(t.Context(), p.ID())
		require.ErrorIs(t, err, photo.ErrNotFound)
		previous, err := repo.ReplaceLabel(t.Context(), first)
		require.NoError(t, err)
		require.Equal(t, uuid.Nil, previous)
		previous, err = repo.ReplaceLabel(t.Context(), second)
		require.NoError(t, err)
		require.Equal(t, first.ID(), previous)

		label, err := repo.FindLabel(t.Context(), p.ID())
		require.NoError(t, err)
		require.Equal(t, second.ID(), label.ID())
		require.True(t, label.IsLabel())
		require.Equal(t, uuid.Nil, label.TreeID())
		latest, err := repo.FindLatest(t.Context(), owner, 8)
		require.NoError(t, err)
		require.Empty(t, latest)
		_, err = repo.FindByID(t.Context(), first.ID())
		require.ErrorIs(t, err, photo.ErrNotFound)

		require.NoError(t, products.Delete(t.Context(), p.ID()))
		_, err = repo.FindLabel(t.Context(), p.ID())
		require.ErrorIs(t, err, photo.ErrNotFound)
	})

	t.Run(`Given an unknown product,
	when a label is added,
	then it returns an invalid subject error`, func(t *testing.T) {
		t.Parallel()
		pool := newPool(t)
		owner, _ := addUsers(t, pool)

		_, err := postgres.NewPhotoRepository(pool, tracer()).
			ReplaceLabel(t.Context(), fixtures.PhotoBuilder{ID: new(uuid.New()), OwnerID: &owner, ProductID: new(uuid.New())}.Build())

		require.ErrorIs(t, err, photo.ErrInvalidSubject)
	})
}
