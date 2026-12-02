package app_test

import (
	"context"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func storedStep() *care.Schedule {
	return fixtures.ScheduleBuilder{
		ID: &scheduleID, OwnerID: &careOwnerID, ProductID: &soapID, CaseID: &caseID,
		SpeciesIDs: new([]uuid.UUID{juniperID}), TreeIDs: new([]uuid.UUID{bigJuniper}), NextOn: new("2026-11-28"),
	}.Build()
}

func closedCase() *health.Case {
	return fixtures.CaseBuilder{
		ID: &caseID, OwnerID: &careOwnerID, ClosedOn: new("2026-11-30"),
		Trees: &[]health.CaseTree{{TreeID: bigJuniper, Result: health.Cured}, {TreeID: balconyOlive, Result: health.Cured}},
	}.Build()
}

func TestCreateSchedule_Step(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name            string
		caseID          uuid.UUID
		trees           []uuid.UUID
		stored          *health.Case
		expectedErr     error
		expectedTrees   []uuid.UUID
		expectedSpecies []uuid.UUID
	}{
		{name: "a case of someone else", caseID: uuid.New(), trees: []uuid.UUID{bigJuniper}, expectedErr: health.ErrCaseNotFound},
		{name: "a closed case", caseID: caseID, trees: []uuid.UUID{bigJuniper}, stored: closedCase(), expectedErr: health.ErrCaseClosed},
		{name: "a tree outside the case", caseID: caseID, trees: []uuid.UUID{smallJuniper}, expectedErr: health.ErrTreeNotInCase},
		{name: "an unknown tree", caseID: caseID, trees: []uuid.UUID{uuid.New()}, expectedErr: health.ErrTreeNotInCase},
		{name: "no trees", caseID: caseID, expectedErr: care.ErrNoTrees},
		{
			name: "the two trees of the case", caseID: caseID, trees: []uuid.UUID{balconyOlive, bigJuniper},
			expectedTrees: []uuid.UUID{bigJuniper, balconyOlive}, expectedSpecies: []uuid.UUID{juniperID, oliveID},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when a treatment step is created,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newCareDeps(&careErrs{})
			schedules := newScheduleRepo(&scheduleErrs{})
			cases := newHealthDeps(&healthErrs{stored: tt.stored}).cases
			cmd := app.CreateScheduleCmd{
				ID: scheduleID, OwnerID: careOwnerID, Input: withScheduleInput(func(*app.ScheduleInput) {}),
				SpeciesIDs: []uuid.UUID{pineID}, CaseID: tt.caseID, TreeIDs: tt.trees, DoneOn: "2026-12-01", At: now,
			}

			_, err := app.NewCreateSchedule(deps.users, deps.products, deps.trees, cases, schedules, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				require.Empty(t, schedules.AddCalls())
				return
			}
			require.NoError(t, err)
			saved := schedules.AddCalls()[0].S
			require.Equal(t, caseID, saved.CaseID())
			require.Equal(t, tt.expectedTrees, saved.TreeIDs())
			require.Equal(t, tt.expectedSpecies, saved.SpeciesIDs())
			require.Equal(t, "2026-12-12", saved.NextOn().String())
		})
	}
}

func TestUpdateSchedule_Step(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		trees         []uuid.UUID
		stored        *health.Case
		expectedErr   error
		expectedTrees []uuid.UUID
	}{
		{name: "a closed case", trees: []uuid.UUID{bigJuniper}, stored: closedCase(), expectedErr: health.ErrCaseClosed},
		{name: "a tree outside the case", trees: []uuid.UUID{smallJuniper}, expectedErr: health.ErrTreeNotInCase},
		{name: "the olive instead of the juniper", trees: []uuid.UUID{balconyOlive}, expectedTrees: []uuid.UUID{balconyOlive}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when a treatment step is updated,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newCareDeps(&careErrs{})
			schedules := newScheduleRepo(&scheduleErrs{stored: storedStep()})
			cases := newHealthDeps(&healthErrs{stored: tt.stored}).cases
			cmd := app.UpdateScheduleCmd{
				ID: scheduleID, OwnerID: careOwnerID, Input: withScheduleInput(func(*app.ScheduleInput) {}), TreeIDs: tt.trees, At: now,
			}

			_, err := app.NewUpdateSchedule(deps.users, deps.products, deps.trees, cases, schedules, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				require.Empty(t, schedules.UpdateCalls())
				return
			}
			require.NoError(t, err)
			saved := schedules.UpdateCalls()[0].S
			require.Equal(t, tt.expectedTrees, saved.TreeIDs())
			require.Equal(t, []uuid.UUID{oliveID}, saved.SpeciesIDs())
		})
	}
}

func TestDoSchedule_Step(t *testing.T) {
	t.Parallel()
	t.Run(`Given a treatment step of the big juniper,
	when it is done,
	then the application goes only to that tree and belongs to the case`, func(t *testing.T) {
		t.Parallel()
		deps := newCareDeps(&careErrs{})
		schedules := newScheduleRepo(&scheduleErrs{stored: storedStep()})
		applicationID := uuid.New()

		_, err := app.NewDoSchedule(deps.users, deps.trees, schedules, tracer()).Handle(t.Context(), app.DoScheduleCmd{
			ID: scheduleID, OwnerID: careOwnerID, ApplicationID: applicationID, DoneOn: "2026-12-01", At: now,
		})

		require.NoError(t, err)
		a := schedules.CompleteCalls()[0].A
		require.Equal(t, []uuid.UUID{bigJuniper}, a.TreeIDs())
		require.Equal(t, []uuid.UUID{juniperID}, a.SpeciesIDs())
		require.Equal(t, caseID, a.CaseID())
	})
}

func TestListSchedules_Case(t *testing.T) {
	t.Parallel()
	t.Run(`Given a treatment step among other schedules,
	when the schedules of its case are listed,
	then only the step comes back, with its own trees`, func(t *testing.T) {
		t.Parallel()
		deps := newCareDeps(&careErrs{})
		schedules := newScheduleRepo(&scheduleErrs{})
		schedules.FindByOwnerFunc = func(context.Context, uuid.UUID) ([]*care.Schedule, error) {
			return []*care.Schedule{storedSchedule(), storedStep()}, nil
		}

		result, err := app.NewListSchedules(deps.species, deps.products, deps.trees, schedules, tracer()).Handle(t.Context(), app.ListSchedulesQuery{
			OwnerID: careOwnerID, Locale: "ca", CaseID: caseID,
		})

		require.NoError(t, err)
		views, ok := result.([]app.ScheduleView)
		require.True(t, ok)
		require.Len(t, views, 1)
		require.Equal(t, caseID, views[0].CaseID)
		require.Equal(t, []app.NamedRef{{ID: bigJuniper, Name: "Savina gran"}}, views[0].Trees)
		require.Len(t, views[0].TreeGroups, 1)
	})
}

func TestListApplications_Case(t *testing.T) {
	t.Parallel()
	t.Run(`Given a case,
	when its applications are listed,
	then the repository filters by the case and the views keep it`, func(t *testing.T) {
		t.Parallel()
		linked := fixtures.ApplicationBuilder{ID: &firstApplied, OwnerID: &careOwnerID, CaseID: &caseID}.Build()
		deps := newCareDeps(&careErrs{stored: linked})
		var filter app.ApplicationFilter
		deps.applications.FindByOwnerFunc = func(_ context.Context, _ uuid.UUID, f *app.ApplicationFilter) ([]*care.Application, error) {
			filter = *f
			return []*care.Application{linked}, nil
		}

		result, err := app.NewListApplications(deps.species, deps.products, deps.trees, deps.applications, tracer()).Handle(t.Context(), app.ListApplicationsQuery{
			OwnerID: careOwnerID, Locale: "ca", CaseID: caseID,
		})

		require.NoError(t, err)
		require.Equal(t, caseID, filter.CaseID)
		views, ok := result.([]app.ApplicationView)
		require.True(t, ok)
		require.Equal(t, caseID, views[0].CaseID)
	})
}

func TestListSchedules_Tree(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		treeID        uuid.UUID
		expectedSteps int
	}{
		{name: "the juniper of the step", treeID: bigJuniper, expectedSteps: 1},
		{name: "another juniper", treeID: smallJuniper},
	}
	for _, tt := range tests {
		t.Run(`Given a treatment step of the big juniper and a plain schedule,
		when the schedules of `+tt.name+` are listed,
		then the step comes back only for its own trees`, func(t *testing.T) {
			t.Parallel()
			deps := newCareDeps(&careErrs{})
			schedules := newScheduleRepo(&scheduleErrs{})
			plain := fixtures.ScheduleBuilder{ID: new(uuid.New()), OwnerID: &careOwnerID, ProductID: &calciumID, SpeciesIDs: new([]uuid.UUID{juniperID})}.Build()
			schedules.FindByOwnerFunc = func(context.Context, uuid.UUID) ([]*care.Schedule, error) {
				return []*care.Schedule{plain, storedStep()}, nil
			}

			result, err := app.NewListSchedules(deps.species, deps.products, deps.trees, schedules, tracer()).Handle(t.Context(), app.ListSchedulesQuery{
				OwnerID: careOwnerID, Locale: "ca", SpeciesID: juniperID, TreeID: tt.treeID,
			})

			require.NoError(t, err)
			views, ok := result.([]app.ScheduleView)
			require.True(t, ok)
			steps := 0
			for _, v := range views {
				if v.CaseID != uuid.Nil {
					steps++
				}
			}
			require.Len(t, views, 1+tt.expectedSteps)
			require.Equal(t, tt.expectedSteps, steps)
		})
	}
}
