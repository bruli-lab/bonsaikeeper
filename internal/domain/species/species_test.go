package species_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/species"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func invalidDetails() map[string]struct {
	details     species.Details
	expectedErr error
} {
	valid := fixtures.SpeciesBuilder{}.Details()
	without := func(change func(d *species.Details)) species.Details {
		d := valid
		change(&d)
		return d
	}
	return map[string]struct {
		details     species.Details
		expectedErr error
	}{
		"no scientific name": {without(func(d *species.Details) { d.ScientificName = species.ScientificName{} }), species.ErrInvalidScientificName},
		"no Catalan name":    {without(func(d *species.Details) { d.Names.Catalan = species.Name{} }), species.ErrInvalidName},
		"no English name":    {without(func(d *species.Details) { d.Names.English = species.Name{} }), species.ErrInvalidName},
		"no family":          {without(func(d *species.Details) { d.Family = species.Family{} }), species.ErrInvalidFamily},
		"no group":           {without(func(d *species.Details) { d.Group = "" }), species.ErrInvalidGroup},
		"no foliage":         {without(func(d *species.Details) { d.Foliage = "" }), species.ErrInvalidFoliage},
	}
}

func TestNew(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, time.December, 2, 9, 0, 0, 0, time.UTC)
	t.Run(`Given valid details,
	when New function is called,
	then it returns the species`, func(t *testing.T) {
		t.Parallel()
		id, details := uuid.New(), fixtures.SpeciesBuilder{}.Details()

		s, err := species.New(id, &details, now)

		require.NoError(t, err)
		require.Equal(t, id, s.ID())
		require.Equal(t, details, s.Details())
		require.Equal(t, now, s.CreatedAt())
		require.Equal(t, now, s.UpdatedAt())
	})

	for name, tt := range invalidDetails() {
		t.Run(`Given details with `+name+`,
		when New function is called,
		then it returns a validation error`, func(t *testing.T) {
			t.Parallel()

			_, err := species.New(uuid.New(), &tt.details, now)

			require.ErrorIs(t, err, tt.expectedErr)
		})
	}
}

func TestSpecies_Update(t *testing.T) {
	t.Parallel()
	later := fixtures.CreatedAt.Add(time.Hour)
	t.Run(`Given a species,
	when Update method is called with valid details,
	then it changes the details and the update time`, func(t *testing.T) {
		t.Parallel()
		s := fixtures.SpeciesBuilder{}.Build()
		details := fixtures.SpeciesBuilder{ScientificName: new("Pinus thunbergii 'Kotobuki'"), Group: new(species.Conifer)}.Details()

		require.NoError(t, s.Update(&details, later))

		require.Equal(t, details, s.Details())
		require.Equal(t, fixtures.CreatedAt, s.CreatedAt())
		require.Equal(t, later, s.UpdatedAt())
	})

	for name, tt := range invalidDetails() {
		t.Run(`Given details with `+name+`,
		when Update method is called,
		then it returns a validation error and keeps the species`, func(t *testing.T) {
			t.Parallel()
			s := fixtures.SpeciesBuilder{}.Build()
			before := s.Details()

			err := s.Update(&tt.details, later)

			require.ErrorIs(t, err, tt.expectedErr)
			require.Equal(t, before, s.Details())
			require.Equal(t, fixtures.CreatedAt, s.UpdatedAt())
		})
	}
}

func TestNames_For(t *testing.T) {
	t.Parallel()
	names := fixtures.SpeciesBuilder{}.Details().Names
	tests := []struct{ locale, expected string }{
		{locale: "ca", expected: "Magraner 'Nejikan'"},
		{locale: "en", expected: "Pomegranate 'Nejikan'"},
		{locale: "fr", expected: "Pomegranate 'Nejikan'"},
	}
	for _, tt := range tests {
		t.Run(`Given the locale `+tt.locale+`,
		when For method is called,
		then it returns the name in that language or in English`, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tt.expected, names.For(tt.locale))
		})
	}
}
