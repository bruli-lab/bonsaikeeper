//go:build infra

package postgres_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/species"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

type careWorld struct {
	pool               *pgxpool.Pool
	owner, other       uuid.UUID
	juniper, olive     uuid.UUID
	bigJuniper, olive1 *tree.Tree
	calcium, soap      *product.Product
}

func sorted(ids ...uuid.UUID) []uuid.UUID {
	out := slices.Clone(ids)
	slices.SortFunc(out, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	return out
}

func newCareWorld(t *testing.T) careWorld {
	t.Helper()
	pool := newPool(t)
	owner, other := addUsers(t, pool)
	all, err := postgres.NewSpeciesRepository(pool, tracer()).FindAll(t.Context())
	require.NoError(t, err)
	juniper := findByScientificName(t, all, "Juniperus sabina").ID()
	olive := findByScientificName(t, all, "Olea europaea var. sylvestris").ID()
	trees := postgres.NewTreeRepository(pool, tracer())
	bigJuniper := fixtures.TreeBuilder{ID: new(uuid.New()), OwnerID: &owner, SpeciesID: &juniper, Name: new("Savina gran")}.Build()
	olive1 := fixtures.TreeBuilder{ID: new(uuid.New()), OwnerID: &owner, SpeciesID: &olive, Name: new("Ullastre")}.Build()
	require.NoError(t, trees.Add(t.Context(), bigJuniper))
	require.NoError(t, trees.Add(t.Context(), olive1))
	products := postgres.NewProductRepository(pool, tracer())
	calcium := fixtures.ProductBuilder{ID: new(uuid.New()), Name: new("Calci"), Brand: new("Test brand")}.Build()
	soap := fixtures.ProductBuilder{ID: new(uuid.New()), OwnerID: &owner, Name: new("Sabó"), Brand: new("Test brand")}.Build()
	require.NoError(t, products.Add(t.Context(), calcium))
	require.NoError(t, products.Add(t.Context(), soap))
	return careWorld{pool: pool, owner: owner, other: other, juniper: juniper, olive: olive, bigJuniper: bigJuniper, olive1: olive1, calcium: calcium, soap: soap}
}

func (w *careWorld) application(t *testing.T, ownerID, productID uuid.UUID, appliedOn string, speciesIDs, treeIDs []uuid.UUID) *care.Application {
	t.Helper()
	details := fixtures.ApplicationBuilder{ProductID: &productID, AppliedOn: &appliedOn}.Details()
	a, err := care.New(uuid.New(), ownerID, &details, speciesIDs, treeIDs, fixtures.CreatedAt.AddDate(1, 0, 0))
	require.NoError(t, err)
	return a
}

func applicationIDs(applications []*care.Application) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(applications))
	for _, a := range applications {
		ids = append(ids, a.ID())
	}
	return ids
}

func TestApplicationRepository(t *testing.T) {
	t.Parallel()
	t.Run(`Given trees of two species and two products,
	when applications are added, listed with filters, updated and deleted,
	then every operation sees the stored data`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		repo := postgres.NewApplicationRepository(w.pool, tracer())
		both := w.application(t, w.owner, w.soap.ID(), "2026-11-30", []uuid.UUID{w.olive, w.juniper}, []uuid.UUID{w.olive1.ID(), w.bigJuniper.ID()})
		juniperOnly := w.application(t, w.owner, w.calcium.ID(), "2026-11-20", []uuid.UUID{w.juniper}, []uuid.UUID{w.bigJuniper.ID()})
		older := w.application(t, w.owner, w.calcium.ID(), "2026-10-01", []uuid.UUID{w.olive}, []uuid.UUID{w.olive1.ID()})
		for _, a := range []*care.Application{juniperOnly, older, both} {
			require.NoError(t, repo.Add(t.Context(), a))
		}

		found, err := repo.FindByID(t.Context(), both.ID())
		require.NoError(t, err)
		require.Equal(t, both.Details(), found.Details())
		require.Equal(t, w.owner, found.OwnerID())
		require.Equal(t, sorted(w.olive, w.juniper), found.SpeciesIDs())
		require.Equal(t, sorted(w.olive1.ID(), w.bigJuniper.ID()), found.TreeIDs())
		require.True(t, both.CreatedAt().Equal(found.CreatedAt()))

		all, err := repo.FindByOwner(t.Context(), w.owner, &app.ApplicationFilter{})
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{both.ID(), juniperOnly.ID(), older.ID()}, applicationIDs(all))
		none, err := repo.FindByOwner(t.Context(), w.other, &app.ApplicationFilter{})
		require.NoError(t, err)
		require.Empty(t, none)
		from, err := care.ParseDate("2026-11-01")
		require.NoError(t, err)
		to, err := care.ParseDate("2026-11-20")
		require.NoError(t, err)
		filtered, err := repo.FindByOwner(t.Context(), w.owner, &app.ApplicationFilter{From: from, To: to})
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{juniperOnly.ID()}, applicationIDs(filtered))
		filtered, err = repo.FindByOwner(t.Context(), w.owner, &app.ApplicationFilter{TreeID: w.olive1.ID()})
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{both.ID(), older.ID()}, applicationIDs(filtered))

		later := fixtures.CreatedAt.AddDate(1, 0, 1)
		details := fixtures.ApplicationBuilder{
			AppliedOn: new("2026-11-29"), Method: new(product.Watering), Notes: new(""),
			Products: new([]care.ProductDose{fixtures.ProductDose(w.soap.ID(), "2 ml/L"), fixtures.ProductDose(w.calcium.ID(), "")}),
		}.Details()
		require.NoError(t, both.Update(&details, later))
		require.NoError(t, repo.Update(t.Context(), both))
		found, err = repo.FindByID(t.Context(), both.ID())
		require.NoError(t, err)
		require.Equal(t, details, found.Details())
		require.True(t, later.Equal(found.UpdatedAt()))
		require.Len(t, found.TreeIDs(), 2)
		repeated := details
		repeated.Products = []care.ProductDose{details.Products[0], details.Products[0]}
		require.NoError(t, both.Update(&details, later))
		require.ErrorIs(t, repo.Update(t.Context(), care.Restore(&care.Data{
			ID: both.ID(), OwnerID: w.owner, Details: repeated, SpeciesIDs: both.SpeciesIDs(), TreeIDs: both.TreeIDs(), CreatedAt: later, UpdatedAt: later,
		})), care.ErrDuplicateProduct)
		found, err = repo.FindByID(t.Context(), both.ID())
		require.NoError(t, err)
		require.Equal(t, details, found.Details())
		fertigation := fixtures.ApplicationBuilder{
			AppliedOn: new("2026-11-29"), Method: new(care.Fertigation), Notes: new(""),
			Products: new([]care.ProductDose{fixtures.ProductDose(w.calcium.ID(), "2,5 ml/L")}),
		}.Details()
		require.NoError(t, both.Update(&fertigation, later))
		require.NoError(t, repo.Update(t.Context(), both))
		found, err = repo.FindByID(t.Context(), both.ID())
		require.NoError(t, err)
		require.Equal(t, fertigation, found.Details())

		pair := w.application(t, w.owner, w.soap.ID(), "2026-11-25", []uuid.UUID{w.olive, w.juniper}, []uuid.UUID{w.olive1.ID(), w.bigJuniper.ID()})
		require.NoError(t, repo.Add(t.Context(), pair))
		require.NoError(t, pair.KeepTrees([]uuid.UUID{w.olive1.ID()}, later))
		require.NoError(t, repo.Update(t.Context(), pair))
		found, err = repo.FindByID(t.Context(), pair.ID())
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{w.olive1.ID()}, found.TreeIDs())
		require.Equal(t, sorted(w.olive, w.juniper), found.SpeciesIDs())
		require.NoError(t, repo.Delete(t.Context(), pair.ID()))

		require.NoError(t, postgres.NewTreeRepository(w.pool, tracer()).Delete(t.Context(), w.bigJuniper.ID()))
		found, err = repo.FindByID(t.Context(), both.ID())
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{w.olive1.ID()}, found.TreeIDs())
		found, err = repo.FindByID(t.Context(), juniperOnly.ID())
		require.NoError(t, err)
		require.Empty(t, found.TreeIDs())

		require.NoError(t, repo.Delete(t.Context(), older.ID()))
		_, err = repo.FindByID(t.Context(), older.ID())
		require.ErrorIs(t, err, care.ErrNotFound)
		require.ErrorIs(t, repo.Delete(t.Context(), older.ID()), care.ErrNotFound)
		require.ErrorIs(t, repo.Update(t.Context(), older), care.ErrNotFound)
	})

	t.Run(`Given unknown references,
	when an application is added or updated,
	then it returns the domain errors and stores nothing`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		repo := postgres.NewApplicationRepository(w.pool, tracer())
		tests := map[string]struct {
			application *care.Application
			expectedErr error
		}{
			"an unknown product": {w.application(t, w.owner, uuid.New(), "2026-11-30", []uuid.UUID{w.juniper}, []uuid.UUID{w.bigJuniper.ID()}), care.ErrInvalidProduct},
			"an unknown species": {w.application(t, w.owner, w.soap.ID(), "2026-11-30", []uuid.UUID{uuid.New()}, []uuid.UUID{w.bigJuniper.ID()}), care.ErrInvalidSpecies},
			"an unknown tree":    {w.application(t, w.owner, w.soap.ID(), "2026-11-30", []uuid.UUID{w.juniper}, []uuid.UUID{uuid.New()}), care.ErrNoTrees},
		}
		for _, tt := range tests {
			require.ErrorIs(t, repo.Add(t.Context(), tt.application), tt.expectedErr)
			_, err := repo.FindByID(t.Context(), tt.application.ID())
			require.ErrorIs(t, err, care.ErrNotFound)
		}

		valid := w.application(t, w.owner, w.soap.ID(), "2026-11-30", []uuid.UUID{w.juniper}, []uuid.UUID{w.bigJuniper.ID()})
		require.NoError(t, repo.Add(t.Context(), valid))
		details := fixtures.ApplicationBuilder{ProductID: new(uuid.New())}.Details()
		require.NoError(t, valid.Update(&details, fixtures.CreatedAt.AddDate(1, 0, 0)))
		require.ErrorIs(t, repo.Update(t.Context(), valid), care.ErrInvalidProduct)
	})

	t.Run(`Given an application of a product and a species,
	when the product, the species or the owner are deleted,
	then the product and the species are in use and the owner takes the application away`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		repo := postgres.NewApplicationRepository(w.pool, tracer())
		a := w.application(t, w.owner, w.soap.ID(), "2026-11-30", []uuid.UUID{w.olive}, []uuid.UUID{w.olive1.ID()})
		require.NoError(t, repo.Add(t.Context(), a))

		require.ErrorIs(t, postgres.NewProductRepository(w.pool, tracer()).Delete(t.Context(), w.soap.ID()), product.ErrInUse)
		require.NoError(t, postgres.NewTreeRepository(w.pool, tracer()).Delete(t.Context(), w.olive1.ID()))
		require.ErrorIs(t, postgres.NewSpeciesRepository(w.pool, tracer()).Delete(t.Context(), w.olive), species.ErrInUse)

		_, err := w.pool.Exec(t.Context(), "DELETE FROM users WHERE id = $1", w.owner)
		require.NoError(t, err)
		_, err = repo.FindByID(t.Context(), a.ID())
		require.ErrorIs(t, err, care.ErrNotFound)
	})
}
