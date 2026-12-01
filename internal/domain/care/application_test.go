package care_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	now      = time.Date(2026, time.December, 3, 9, 0, 0, 0, time.UTC)
	juniper  = uuid.MustParse("a1a1a1a1-0000-4000-8000-000000000001")
	olive    = uuid.MustParse("a1a1a1a1-0000-4000-8000-000000000002")
	firstID  = uuid.MustParse("b2b2b2b2-0000-4000-8000-000000000001")
	secondID = uuid.MustParse("b2b2b2b2-0000-4000-8000-000000000002")
)

func invalidDetails() map[string]struct {
	details     care.Details
	expectedErr error
} {
	valid := fixtures.ApplicationBuilder{}.Details()
	with := func(change func(d *care.Details)) care.Details {
		d := valid
		change(&d)
		return d
	}
	return map[string]struct {
		details     care.Details
		expectedErr error
	}{
		"no product":       {with(func(d *care.Details) { d.Products = nil }), care.ErrInvalidProduct},
		"an empty product": {with(func(d *care.Details) { d.Products = []care.ProductDose{{}} }), care.ErrInvalidProduct},
		"a repeated product": {
			with(func(d *care.Details) {
				d.Products = []care.ProductDose{d.Products[0], {ProductID: olive}, d.Products[0]}
			}), care.ErrDuplicateProduct,
		},
		"too many products": {
			with(func(d *care.Details) {
				d.Products = nil
				for range care.MaxProducts + 1 {
					d.Products = append(d.Products, care.ProductDose{ProductID: uuid.New()})
				}
			}), care.ErrTooManyProducts,
		},
		"no date":           {with(func(d *care.Details) { d.AppliedOn = care.Date{} }), care.ErrInvalidAppliedOn},
		"no method":         {with(func(d *care.Details) { d.Method = "" }), care.ErrInvalidMethod},
		"an unknown method": {with(func(d *care.Details) { d.Method = "injection" }), care.ErrInvalidMethod},
	}
}

func TestNew(t *testing.T) {
	t.Parallel()
	ownerID := uuid.New()
	t.Run(`Given valid details applied today to two species with repeated ids,
	when New function is called,
	then it returns the application of the owner with unique and sorted species and trees`, func(t *testing.T) {
		t.Parallel()
		details := fixtures.ApplicationBuilder{
			AppliedOn: new("2026-12-03"), Method: new(product.Watering),
			Products: new([]care.ProductDose{fixtures.ProductDose(olive, "2 ml/L"), fixtures.ProductDose(juniper, "")}),
		}.Details()
		id := uuid.New()

		a, err := care.New(id, ownerID, &details, []uuid.UUID{olive, juniper, olive}, []uuid.UUID{secondID, uuid.Nil, firstID, secondID}, now)

		require.NoError(t, err)
		require.Equal(t, id, a.ID())
		require.Equal(t, ownerID, a.OwnerID())
		require.True(t, a.OwnedBy(ownerID))
		require.False(t, a.OwnedBy(uuid.New()))
		require.Equal(t, details, a.Details())
		details.Products[0] = fixtures.ProductDose(firstID, "")
		a.Details().Products[1] = fixtures.ProductDose(firstID, "")
		require.Equal(t, []uuid.UUID{olive, juniper}, care.ProductIDs(a.Details().Products))
		require.Equal(t, []uuid.UUID{juniper, olive}, a.SpeciesIDs())
		require.Equal(t, []uuid.UUID{firstID, secondID}, a.TreeIDs())
		require.True(t, a.Includes(firstID))
		require.False(t, a.Includes(uuid.New()))
		require.Equal(t, now, a.CreatedAt())
		require.Equal(t, now, a.UpdatedAt())
	})

	tests := map[string]struct {
		ownerID     uuid.UUID
		species     []uuid.UUID
		trees       []uuid.UUID
		expectedErr error
	}{
		"no owner":    {ownerID: uuid.Nil, species: []uuid.UUID{juniper}, trees: []uuid.UUID{firstID}, expectedErr: care.ErrInvalidOwner},
		"no species":  {ownerID: ownerID, species: []uuid.UUID{uuid.Nil}, trees: []uuid.UUID{firstID}, expectedErr: care.ErrInvalidSpecies},
		"no trees":    {ownerID: ownerID, species: []uuid.UUID{juniper}, expectedErr: care.ErrNoTrees},
		"nil species": {ownerID: ownerID, trees: []uuid.UUID{firstID}, expectedErr: care.ErrInvalidSpecies},
	}
	for name, tt := range tests {
		t.Run(`Given `+name+`,
		when New function is called,
		then it returns an error`, func(t *testing.T) {
			t.Parallel()
			details := fixtures.ApplicationBuilder{}.Details()

			_, err := care.New(uuid.New(), tt.ownerID, &details, tt.species, tt.trees, now)

			require.ErrorIs(t, err, tt.expectedErr)
		})
	}

	for name, tt := range invalidDetails() {
		t.Run(`Given details with `+name+`,
		when New function is called,
		then it returns an error`, func(t *testing.T) {
			t.Parallel()

			_, err := care.New(uuid.New(), ownerID, &tt.details, []uuid.UUID{juniper}, []uuid.UUID{firstID}, now)

			require.ErrorIs(t, err, tt.expectedErr)
		})
	}
}

func TestRestore(t *testing.T) {
	t.Parallel()
	t.Run(`Given stored data,
	when Restore function is called,
	then it returns the application without sharing the slices`, func(t *testing.T) {
		t.Parallel()
		data := &care.Data{
			ID: uuid.New(), OwnerID: uuid.New(), Details: fixtures.ApplicationBuilder{}.Details(),
			SpeciesIDs: []uuid.UUID{juniper}, TreeIDs: []uuid.UUID{firstID}, CreatedAt: fixtures.CreatedAt, UpdatedAt: now,
		}

		a := care.Restore(data)
		data.TreeIDs[0] = secondID
		data.Details.Products[0] = fixtures.ProductDose(secondID, "")
		trees := a.TreeIDs()
		trees[0] = secondID

		require.Equal(t, data.ID, a.ID())
		require.Equal(t, data.OwnerID, a.OwnerID())
		require.Equal(t, []uuid.UUID{juniper}, a.SpeciesIDs())
		require.Equal(t, []uuid.UUID{firstID}, a.TreeIDs())
		require.Equal(t, fixtures.ApplicationBuilder{}.Details(), a.Details())
		require.Equal(t, fixtures.CreatedAt, a.CreatedAt())
		require.Equal(t, now, a.UpdatedAt())
	})
}

func TestApplication_KeepTrees(t *testing.T) {
	t.Parallel()
	first, second, third := uuid.New(), uuid.New(), uuid.New()
	tests := []struct {
		name        string
		keep        []uuid.UUID
		expected    []uuid.UUID
		expectedErr error
	}{
		{name: "some of its trees in another order", keep: []uuid.UUID{third, first}, expected: []uuid.UUID{first, third}},
		{name: "all its trees", keep: []uuid.UUID{first, second, third}, expected: []uuid.UUID{first, second, third}},
		{name: "no tree", keep: []uuid.UUID{}, expectedErr: care.ErrInvalidTrees},
		{name: "a tree it does not have", keep: []uuid.UUID{first, uuid.New()}, expectedErr: care.ErrInvalidTrees},
	}
	for _, tt := range tests {
		t.Run(`Given an application of three trees and `+tt.name+`,
		when KeepTrees method is called,
		then it keeps the expected trees`, func(t *testing.T) {
			t.Parallel()
			a := fixtures.ApplicationBuilder{TreeIDs: new([]uuid.UUID{first, second, third})}.Build()

			err := a.KeepTrees(tt.keep, now)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				require.Equal(t, []uuid.UUID{first, second, third}, a.TreeIDs())
				require.Equal(t, fixtures.CreatedAt, a.UpdatedAt())
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expected, a.TreeIDs())
			require.Equal(t, now, a.UpdatedAt())
		})
	}
}

func TestApplication_Update(t *testing.T) {
	t.Parallel()
	t.Run(`Given an application,
	when Update method is called with valid details,
	then it changes the details and keeps the trees`, func(t *testing.T) {
		t.Parallel()
		a := fixtures.ApplicationBuilder{}.Build()
		details := fixtures.ApplicationBuilder{
			Products: new([]care.ProductDose{fixtures.ProductDose(uuid.New(), "")}), AppliedOn: new("2026-11-30"), Notes: new(""),
		}.Details()

		err := a.Update(&details, now)

		require.NoError(t, err)
		require.Equal(t, details, a.Details())
		require.Equal(t, now, a.UpdatedAt())
		require.Equal(t, fixtures.CreatedAt, a.CreatedAt())
		require.Len(t, a.TreeIDs(), 1)
	})

	t.Run(`Given an application,
	when Update method is called with a date in the future,
	then it accepts the planned date`, func(t *testing.T) {
		t.Parallel()
		a := fixtures.ApplicationBuilder{}.Build()
		details := fixtures.ApplicationBuilder{AppliedOn: new("2027-03-15")}.Details()

		err := a.Update(&details, now)

		require.NoError(t, err)
		require.Equal(t, "2027-03-15", a.Details().AppliedOn.String())
	})

	for name, tt := range invalidDetails() {
		t.Run(`Given details with `+name+`,
		when Update method is called,
		then it returns an error and keeps the application`, func(t *testing.T) {
			t.Parallel()
			a := fixtures.ApplicationBuilder{}.Build()
			before := a.Details()

			err := a.Update(&tt.details, now)

			require.ErrorIs(t, err, tt.expectedErr)
			require.Equal(t, before, a.Details())
		})
	}
}
