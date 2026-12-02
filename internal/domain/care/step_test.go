package care_test

import (
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	caseID    = uuid.MustParse("c3c3c3c3-0000-4000-8000-000000000001")
	bigTree   = uuid.MustParse("d4d4d4d4-0000-4000-8000-000000000001")
	smallTree = uuid.MustParse("d4d4d4d4-0000-4000-8000-000000000002")
)

func TestNewStep(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		caseID        uuid.UUID
		trees         []uuid.UUID
		species       []uuid.UUID
		expectedErr   error
		expectedTrees []uuid.UUID
	}{
		{name: "no case", trees: []uuid.UUID{bigTree}, species: []uuid.UUID{juniper}, expectedErr: care.ErrInvalidCase},
		{name: "no trees", caseID: caseID, trees: []uuid.UUID{uuid.Nil}, species: []uuid.UUID{juniper}, expectedErr: care.ErrNoTrees},
		{name: "no species", caseID: caseID, trees: []uuid.UUID{bigTree}, expectedErr: care.ErrInvalidSpecies},
		{
			name: "two trees, one of them twice", caseID: caseID, trees: []uuid.UUID{bigTree, smallTree, bigTree}, species: []uuid.UUID{juniper},
			expectedTrees: []uuid.UUID{bigTree, smallTree},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when NewStep function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			plan := validPlan()

			s, err := care.NewStep(firstID, uuid.New(), tt.caseID, &plan, tt.species, tt.trees, repeat(t, "week", 2), date(t, "2026-12-05"), now)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.True(t, s.IsStep())
			require.Equal(t, caseID, s.CaseID())
			require.Equal(t, tt.expectedTrees, s.TreeIDs())
			require.Equal(t, []uuid.UUID{juniper}, s.SpeciesIDs())
		})
	}
}

func TestSchedule_UpdateStep(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		step          *care.Schedule
		trees         []uuid.UUID
		species       []uuid.UUID
		expectedErr   error
		expectedTrees []uuid.UUID
	}{
		{name: "a schedule that is not a step", step: fixtures.ScheduleBuilder{}.Build(), trees: []uuid.UUID{bigTree}, expectedErr: care.ErrInvalidCase},
		{
			name: "no trees", step: fixtures.ScheduleBuilder{CaseID: &caseID, TreeIDs: &[]uuid.UUID{bigTree}}.Build(),
			species: []uuid.UUID{juniper}, expectedErr: care.ErrNoTrees, expectedTrees: []uuid.UUID{bigTree},
		},
		{
			name: "no species", step: fixtures.ScheduleBuilder{CaseID: &caseID, TreeIDs: &[]uuid.UUID{bigTree}}.Build(),
			trees: []uuid.UUID{smallTree}, expectedErr: care.ErrInvalidSpecies, expectedTrees: []uuid.UUID{bigTree},
		},
		{
			name: "other trees", step: fixtures.ScheduleBuilder{CaseID: &caseID, TreeIDs: &[]uuid.UUID{bigTree}}.Build(),
			trees: []uuid.UUID{smallTree}, species: []uuid.UUID{olive}, expectedTrees: []uuid.UUID{smallTree},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when UpdateStep method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			plan := validPlan()

			err := tt.step.UpdateStep(&plan, tt.species, tt.trees, repeat(t, "week", 1), date(t, "2027-03-12"), later)

			require.Equal(t, tt.expectedTrees, tt.step.TreeIDs())
			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.species, tt.step.SpeciesIDs())
			require.Equal(t, "2027-03-12", tt.step.NextOn().String())
		})
	}
}

func TestApplication_LinkCase(t *testing.T) {
	t.Parallel()
	t.Run(`Given an application,
	when LinkCase method is called,
	then the application belongs to the case`, func(t *testing.T) {
		t.Parallel()
		a := fixtures.ApplicationBuilder{}.Build()
		require.Equal(t, uuid.Nil, a.CaseID())

		a.LinkCase(caseID)

		require.Equal(t, caseID, a.CaseID())
	})
}
