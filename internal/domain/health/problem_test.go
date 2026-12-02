package health_test

import (
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestNewProblem(t *testing.T) {
	t.Parallel()
	valid := fixtures.ProblemBuilder{}.Details()
	with := func(change func(d *health.ProblemDetails)) health.ProblemDetails {
		d := valid
		change(&d)
		return d
	}
	tests := []struct {
		name        string
		details     health.ProblemDetails
		expectedErr error
	}{
		{name: "no Catalan name", details: with(func(d *health.ProblemDetails) { d.Names.Catalan = health.Name{} }), expectedErr: health.ErrInvalidProblemName},
		{name: "no English name", details: with(func(d *health.ProblemDetails) { d.Names.English = health.Name{} }), expectedErr: health.ErrInvalidProblemName},
		{name: "an unknown kind", details: with(func(d *health.ProblemDetails) { d.Kind = health.Unknown }), expectedErr: health.ErrInvalidKind},
		{name: "a wrong kind", details: with(func(d *health.ProblemDetails) { d.Kind = "virus" }), expectedErr: health.ErrInvalidKind},
		{name: "valid details", details: valid},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when NewCatalogProblem function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			p, err := health.NewCatalogProblem(fixtures.DefaultProblemID, &tt.details, now)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.True(t, p.IsCatalog())
			require.Equal(t, tt.details, p.Details())
			require.Equal(t, "Oïdi", p.Details().Names.For("ca"))
			require.Equal(t, "Powdery mildew", p.Details().Names.For("en"))
			require.True(t, p.VisibleTo(ownerID))
			require.True(t, p.EditableBy(ownerID, true))
			require.False(t, p.EditableBy(ownerID, false))
		})
	}

	t.Run(`Given an owner,
	when NewPrivateProblem function is called,
	then only the owner sees and edits it`, func(t *testing.T) {
		t.Parallel()
		other := uuid.New()

		p, err := health.NewPrivateProblem(uuid.New(), ownerID, &valid, now)

		require.NoError(t, err)
		require.False(t, p.IsCatalog())
		require.True(t, p.VisibleTo(ownerID))
		require.False(t, p.VisibleTo(other))
		require.True(t, p.EditableBy(ownerID, false))
		require.False(t, p.EditableBy(other, true))
	})

	t.Run(`Given no owner,
	when NewPrivateProblem function is called,
	then it returns an error`, func(t *testing.T) {
		t.Parallel()

		_, err := health.NewPrivateProblem(uuid.New(), uuid.Nil, &valid, now)

		require.ErrorIs(t, err, health.ErrInvalidOwner)
	})

	t.Run(`Given a problem,
	when Update method is called with invalid details,
	then it keeps the old ones`, func(t *testing.T) {
		t.Parallel()
		p := fixtures.ProblemBuilder{}.Build()
		bad := with(func(d *health.ProblemDetails) { d.Kind = health.Unknown })

		require.ErrorIs(t, p.Update(&bad, now), health.ErrInvalidKind)
		require.Equal(t, valid, p.Details())
		changed := with(func(d *health.ProblemDetails) { d.Kind = health.Pest })
		require.NoError(t, p.Update(&changed, now))
		require.Equal(t, changed, p.Details())
		require.Equal(t, now, p.UpdatedAt())
	})
}
