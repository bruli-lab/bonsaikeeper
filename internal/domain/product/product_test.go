package product_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var now = time.Date(2026, time.December, 3, 9, 0, 0, 0, time.UTC)

func invalidDetails() map[string]struct {
	details     product.Details
	expectedErr error
} {
	valid := fixtures.ProductBuilder{}.Details()
	with := func(change func(d *product.Details)) product.Details {
		d := valid
		change(&d)
		return d
	}
	return map[string]struct {
		details     product.Details
		expectedErr error
	}{
		"no name":           {with(func(d *product.Details) { d.Name = product.Name{} }), product.ErrInvalidName},
		"no type":           {with(func(d *product.Details) { d.Type = "" }), product.ErrInvalidType},
		"no methods":        {with(func(d *product.Details) { d.Methods = nil }), product.ErrInvalidMethods},
		"an unknown method": {with(func(d *product.Details) { d.Methods = []product.Method{"injection"} }), product.ErrInvalidMethods},
	}
}

func TestNew(t *testing.T) {
	t.Parallel()
	details := fixtures.ProductBuilder{}.Details()
	ownerID := uuid.New()
	t.Run(`Given valid details,
	when NewCatalog function is called,
	then it returns a catalog product visible to everyone and editable only by admins`, func(t *testing.T) {
		t.Parallel()
		id := uuid.New()

		p, err := product.NewCatalog(id, &details, now)

		require.NoError(t, err)
		require.Equal(t, id, p.ID())
		require.True(t, p.IsCatalog())
		require.Equal(t, uuid.Nil, p.OwnerID())
		require.Equal(t, details, p.Details())
		require.Equal(t, now, p.CreatedAt())
		require.Equal(t, now, p.UpdatedAt())
		require.True(t, p.VisibleTo(ownerID))
		require.True(t, p.EditableBy(ownerID, true))
		require.False(t, p.EditableBy(ownerID, false))
	})

	t.Run(`Given valid details and an owner,
	when NewPrivate function is called,
	then it returns a product visible and editable only by the owner`, func(t *testing.T) {
		t.Parallel()
		other := uuid.New()

		p, err := product.NewPrivate(uuid.New(), ownerID, &details, now)

		require.NoError(t, err)
		require.False(t, p.IsCatalog())
		require.Equal(t, ownerID, p.OwnerID())
		require.True(t, p.VisibleTo(ownerID))
		require.False(t, p.VisibleTo(other))
		require.True(t, p.EditableBy(ownerID, false))
		require.False(t, p.EditableBy(other, true))
	})

	t.Run(`Given no owner,
	when NewPrivate function is called,
	then it returns an error`, func(t *testing.T) {
		t.Parallel()

		_, err := product.NewPrivate(uuid.New(), uuid.Nil, &details, now)

		require.ErrorIs(t, err, product.ErrInvalidOwner)
	})

	for name, tt := range invalidDetails() {
		t.Run(`Given details with `+name+`,
		when NewCatalog function is called,
		then it returns a validation error`, func(t *testing.T) {
			t.Parallel()

			_, err := product.NewCatalog(uuid.New(), &tt.details, now)

			require.ErrorIs(t, err, tt.expectedErr)
		})
	}
}

func TestProduct_Update(t *testing.T) {
	t.Parallel()
	later := now.Add(time.Hour)
	t.Run(`Given a product,
	when Update method is called with valid details,
	then it changes the details without sharing the methods slice`, func(t *testing.T) {
		t.Parallel()
		p := fixtures.ProductBuilder{}.Build()
		details := fixtures.ProductBuilder{Name: new("Re-cobre"), Methods: &[]string{"spray", "watering"}}.Details()

		require.NoError(t, p.Update(&details, later))
		details.Methods[0] = product.Granules

		require.Equal(t, "Re-cobre", p.Details().Name.String())
		require.Equal(t, []product.Method{product.Spray, product.Watering}, p.Details().Methods)
		require.Equal(t, later, p.UpdatedAt())
	})

	for name, tt := range invalidDetails() {
		t.Run(`Given details with `+name+`,
		when Update method is called,
		then it returns a validation error and keeps the product`, func(t *testing.T) {
			t.Parallel()
			p := fixtures.ProductBuilder{}.Build()
			before := p.Details()

			err := p.Update(&tt.details, later)

			require.ErrorIs(t, err, tt.expectedErr)
			require.Equal(t, before, p.Details())
			require.Equal(t, fixtures.CreatedAt, p.UpdatedAt())
		})
	}
}
