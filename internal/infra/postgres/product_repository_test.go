//go:build infra

package postgres_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

var testBrand = new("Test brand")

func addUsers(t *testing.T, pool *pgxpool.Pool) (owner, other uuid.UUID) {
	t.Helper()
	users := postgres.NewUserRepository(pool, tracer())
	pau := fixtures.UserBuilder{ID: new(uuid.New())}.Build()
	anna := fixtures.UserBuilder{ID: new(uuid.New()), Email: new("anna@example.com"), Role: new(user.RoleMember)}.Build()
	require.NoError(t, users.Add(t.Context(), pau))
	require.NoError(t, users.Add(t.Context(), anna))
	return pau.ID(), anna.ID()
}

func addUsersBefore(t *testing.T, pool *pgxpool.Pool) (owner, other uuid.UUID) {
	t.Helper()
	owner, other = uuid.New(), uuid.New()
	_, err := pool.Exec(t.Context(), `INSERT INTO users (id, email, display_name, timezone, role, password_hash, created_at, updated_at)
		VALUES ($1, 'pau@example.com', 'Pau', 'Europe/Madrid', 'admin', 'hash', $3, $3), ($2, 'anna@example.com', 'Anna', 'Europe/Madrid', 'member', 'hash', $3, $3)`,
		owner, other, fixtures.CreatedAt)
	require.NoError(t, err)
	return owner, other
}

const seededProducts = 12

func productIDs(products []*product.Product) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(products))
	for _, p := range products {
		ids = append(ids, p.ID())
	}
	return ids
}

func TestProductRepository(t *testing.T) {
	t.Parallel()
	t.Run(`Given a migrated database,
	when the products visible to a new user are found,
	then they are the seeded catalog`, func(t *testing.T) {
		t.Parallel()
		pool := newPool(t)
		repo := postgres.NewProductRepository(pool, tracer())
		owner, _ := addUsers(t, pool)

		visible, err := repo.FindVisible(t.Context(), owner)

		require.NoError(t, err)
		require.Len(t, visible, seededProducts)
		names := make([]string, 0, len(visible))
		rotations, limits := map[string]product.Rotation{}, map[string]int{}
		for _, p := range visible {
			require.True(t, p.IsCatalog())
			d := p.Details()
			names = append(names, d.Name.String())
			if d.Rotation != product.NoRotation {
				rotations[d.Name.String()] = d.Rotation
			}
			if d.YearlyLimit.Int() > 0 {
				limits[d.Name.String()] = d.YearlyLimit.Int()
			}
		}
		require.Equal(t, map[string]product.Rotation{"Re-cobre": product.Copper, "Sulfatodyo": product.Sulphur}, rotations)
		require.Equal(t, map[string]int{"Duaxo": 4}, limits)
		require.ElementsMatch(t, []string{
			"Sulfatodyo", "Re-cobre", "Bio-Rend", "Duaxo", "Bicarbonat potàssic", "Aliette", "Fosfit", "Calci", "Àcids húmics", "Microelements", "Sal d'Epsom", "Adob",
		}, names)
	})

	t.Run(`Given catalog and private products,
	when they are added, found, updated and deleted,
	then every operation sees the stored data and private products are only visible to the owner`, func(t *testing.T) {
		t.Parallel()
		pool := newPool(t)
		repo := postgres.NewProductRepository(pool, tracer())
		owner, other := addUsers(t, pool)
		catalog := fixtures.ProductBuilder{ID: new(uuid.New()), Brand: testBrand}.Build()
		private := fixtures.ProductBuilder{ID: new(uuid.New()), Brand: testBrand, OwnerID: &owner, Name: new("Bio-Rend"), Methods: &[]string{"spray", "watering"}}.Build()

		require.NoError(t, repo.Add(t.Context(), catalog))
		require.NoError(t, repo.Add(t.Context(), private))
		found, err := repo.FindByID(t.Context(), private.ID())
		require.NoError(t, err)
		require.Equal(t, private.Details(), found.Details())
		require.Equal(t, owner, found.OwnerID())
		found, err = repo.FindByID(t.Context(), catalog.ID())
		require.NoError(t, err)
		require.True(t, found.IsCatalog())

		visible, err := repo.FindVisible(t.Context(), owner)
		require.NoError(t, err)
		require.Len(t, visible, seededProducts+2)
		require.Contains(t, productIDs(visible), private.ID())
		visible, err = repo.FindVisible(t.Context(), other)
		require.NoError(t, err)
		require.Len(t, visible, seededProducts+1)
		require.Contains(t, productIDs(visible), catalog.ID())
		require.NotContains(t, productIDs(visible), private.ID())

		later := fixtures.CreatedAt.Add(time.Hour)
		details := fixtures.ProductBuilder{
			Name: new("Aliette"), Brand: testBrand, Type: new(product.Fungicide), Dose: new("3 g/L"), Methods: &[]string{"watering"},
			Rotation: new(product.Oil), YearlyLimit: new(3),
		}.Details()
		require.NoError(t, catalog.Update(&details, later))
		require.NoError(t, repo.Update(t.Context(), catalog))
		found, err = repo.FindByID(t.Context(), catalog.ID())
		require.NoError(t, err)
		require.Equal(t, details, found.Details())
		require.True(t, later.Equal(found.UpdatedAt()))

		require.NoError(t, repo.Delete(t.Context(), private.ID()))
		_, err = repo.FindByID(t.Context(), private.ID())
		require.ErrorIs(t, err, product.ErrNotFound)
	})

	t.Run(`Given existing products,
	when products with repeated names are written or unknown products are changed,
	then it returns the domain errors`, func(t *testing.T) {
		t.Parallel()
		pool := newPool(t)
		repo := postgres.NewProductRepository(pool, tracer())
		owner, other := addUsers(t, pool)
		require.NoError(t, repo.Add(t.Context(), fixtures.ProductBuilder{ID: new(uuid.New()), Brand: testBrand}.Build()))
		require.NoError(t, repo.Add(t.Context(), fixtures.ProductBuilder{ID: new(uuid.New()), Brand: testBrand, OwnerID: &owner}.Build()))

		require.ErrorIs(t, repo.Add(t.Context(), fixtures.ProductBuilder{ID: new(uuid.New()), Name: new("DUAXO"), Brand: new("TEST BRAND")}.Build()), product.ErrNameInUse)
		require.ErrorIs(t, repo.Add(t.Context(), fixtures.ProductBuilder{ID: new(uuid.New()), Brand: testBrand, OwnerID: &owner}.Build()), product.ErrNameInUse)
		require.NoError(t, repo.Add(t.Context(), fixtures.ProductBuilder{ID: new(uuid.New()), Brand: testBrand, OwnerID: &other}.Build()))
		require.NoError(t, repo.Add(t.Context(), fixtures.ProductBuilder{ID: new(uuid.New()), Brand: new("Other brand")}.Build()))
		require.ErrorIs(t, repo.Update(t.Context(), fixtures.ProductBuilder{ID: new(uuid.New()), Brand: testBrand}.Build()), product.ErrNotFound)
		require.ErrorIs(t, repo.Delete(t.Context(), uuid.New()), product.ErrNotFound)
		_, err := repo.FindByID(t.Context(), uuid.New())
		require.ErrorIs(t, err, product.ErrNotFound)
	})

	t.Run(`Given catalog and private products,
	when the selection of a user is replaced,
	then it keeps only catalog products and blocks deleting the selected ones`, func(t *testing.T) {
		t.Parallel()
		pool := newPool(t)
		repo := postgres.NewProductRepository(pool, tracer())
		owner, other := addUsers(t, pool)
		duaxo := fixtures.ProductBuilder{ID: new(uuid.New()), Brand: testBrand}.Build()
		aliette := fixtures.ProductBuilder{ID: new(uuid.New()), Brand: testBrand, Name: new("Aliette")}.Build()
		private := fixtures.ProductBuilder{ID: new(uuid.New()), Brand: testBrand, OwnerID: &other, Name: new("Bio-Rend")}.Build()
		for _, p := range []*product.Product{duaxo, aliette, private} {
			require.NoError(t, repo.Add(t.Context(), p))
		}
		at := fixtures.CreatedAt

		require.NoError(t, repo.ReplaceSelection(t.Context(), owner, []uuid.UUID{duaxo.ID(), aliette.ID()}, at))
		require.NoError(t, repo.ReplaceSelection(t.Context(), other, []uuid.UUID{duaxo.ID()}, at))
		selected, err := repo.FindSelected(t.Context(), owner)
		require.NoError(t, err)
		require.ElementsMatch(t, []uuid.UUID{duaxo.ID(), aliette.ID()}, selected)

		require.ErrorIs(t, repo.ReplaceSelection(t.Context(), owner, []uuid.UUID{aliette.ID(), private.ID()}, at), product.ErrNotFound)
		require.ErrorIs(t, repo.ReplaceSelection(t.Context(), owner, []uuid.UUID{uuid.New()}, at), product.ErrNotFound)
		require.NoError(t, repo.ReplaceSelection(t.Context(), owner, []uuid.UUID{aliette.ID()}, at))
		selected, err = repo.FindSelected(t.Context(), owner)
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{aliette.ID()}, selected)

		require.ErrorIs(t, repo.Delete(t.Context(), duaxo.ID()), product.ErrInUse)
		require.NoError(t, repo.ReplaceSelection(t.Context(), other, nil, at))
		require.NoError(t, repo.Delete(t.Context(), duaxo.ID()))
	})
}
