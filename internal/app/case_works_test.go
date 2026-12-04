package app_test

import (
	"context"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var inspection = app.WorkInput{TreeIDs: []uuid.UUID{bigJuniper}, Kind: "inspection", On: "2027-03-01", Notes: "Are the needles still yellow?"}

func caseWorkCases() []struct {
	name        string
	caseID      uuid.UUID
	treeID      uuid.UUID
	stored      *health.Case
	expectedErr error
} {
	return []struct {
		name        string
		caseID      uuid.UUID
		treeID      uuid.UUID
		stored      *health.Case
		expectedErr error
	}{
		{name: "a case of someone else", caseID: uuid.New(), treeID: bigJuniper, expectedErr: health.ErrCaseNotFound},
		{name: "a closed case", caseID: caseID, treeID: bigJuniper, stored: closedCase(), expectedErr: health.ErrCaseClosed},
		{name: "a tree outside the case", caseID: caseID, treeID: smallJuniper, expectedErr: health.ErrTreeNotInCase},
		{name: "a tree of the open case", caseID: caseID, treeID: bigJuniper},
		{name: "no case", treeID: smallJuniper},
	}
}

func TestPlanWork_Case(t *testing.T) {
	t.Parallel()
	for _, tt := range caseWorkCases() {
		t.Run(`Given `+tt.name+`,
		when an inspection is planned,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newWorkDeps(&workErrs{})
			cases := newHealthDeps(&healthErrs{stored: tt.stored}).cases
			cmd := app.PlanWorkCmd{
				ID: plannedID, OwnerID: careOwnerID, CaseID: tt.caseID, At: now,
				Input: withWorkInput(&inspection, func(in *app.WorkInput) { in.TreeIDs = []uuid.UUID{tt.treeID} }),
			}

			_, err := app.NewPlanWork(deps.users, deps.trees, cases, deps.planned, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				require.Empty(t, deps.planned.AddCalls())
				return
			}
			require.NoError(t, err)
			saved := deps.planned.AddCalls()[0].P
			require.Equal(t, tt.caseID, saved.CaseID())
			require.Equal(t, work.Inspection, saved.Details().Kind)
		})
	}
}

func TestLogWork_Case(t *testing.T) {
	t.Parallel()
	for _, tt := range caseWorkCases() {
		t.Run(`Given `+tt.name+`,
		when an inspection done today is logged,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newWorkDeps(&workErrs{})
			cases := newHealthDeps(&healthErrs{stored: tt.stored}).cases
			cmd := app.LogWorkCmd{
				OwnerID: careOwnerID, CaseID: tt.caseID, At: now,
				Input: withWorkInput(&inspection, func(in *app.WorkInput) { in.TreeIDs, in.On = []uuid.UUID{tt.treeID}, "2026-12-01" }),
			}

			_, err := app.NewLogWork(deps.users, deps.trees, cases, deps.works, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				require.Empty(t, deps.works.AddCalls())
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.caseID, deps.works.AddCalls()[0].W.CaseID())
		})
	}
}

func TestListWorks_Case(t *testing.T) {
	t.Parallel()
	t.Run(`Given an inspection of a case among other works and plans,
	when the works and the planned works of the case are listed,
	then only the ones of the case come back, with the case`, func(t *testing.T) {
		t.Parallel()
		deps := newWorkDeps(&workErrs{})
		linked := fixtures.WorkBuilder{ID: new(uuid.New()), OwnerID: &careOwnerID, TreeID: &bigJuniper, CaseID: &caseID, Kind: new(work.Inspection)}.Build()
		deps.works.FindByOwnerFunc = func(context.Context, uuid.UUID, uuid.UUID) ([]*work.Work, error) {
			return append(storedWorks(), linked), nil
		}
		plan := fixtures.PlannedWorkBuilder{ID: new(uuid.New()), OwnerID: &careOwnerID, TreeID: &bigJuniper, CaseID: &caseID, Kind: new(work.Inspection)}.Build()
		deps.planned.FindByOwnerFunc = func(context.Context, uuid.UUID, uuid.UUID) ([]*work.Planned, error) {
			return []*work.Planned{fixtures.PlannedWorkBuilder{OwnerID: &careOwnerID, TreeID: &balconyOlive}.Build(), plan}, nil
		}

		done, err := app.NewListWorks(deps.trees, deps.works, tracer()).Handle(t.Context(), app.ListWorksQuery{OwnerID: careOwnerID, CaseID: caseID})
		require.NoError(t, err)
		planned, err := app.NewListPlannedWorks(deps.trees, deps.planned, tracer()).Handle(t.Context(), app.ListPlannedWorksQuery{OwnerID: careOwnerID, CaseID: caseID})
		require.NoError(t, err)

		doneViews, ok := done.([]app.WorkView)
		require.True(t, ok)
		require.Len(t, doneViews, 1)
		require.Equal(t, linked.ID(), doneViews[0].ID)
		require.Equal(t, caseID, doneViews[0].CaseID)
		plannedViews, ok := planned.([]app.WorkView)
		require.True(t, ok)
		require.Len(t, plannedViews, 1)
		require.Equal(t, plan.ID(), plannedViews[0].ID)
	})
}

func TestUpdatePlannedWork_Case(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		trees       []uuid.UUID
		expectedErr error
	}{
		{name: "a tree outside the case", trees: []uuid.UUID{bigJuniper, smallJuniper}, expectedErr: health.ErrTreeNotInCase},
		{name: "the other tree of the case", trees: []uuid.UUID{bigJuniper, balconyOlive}},
	}
	for _, tt := range tests {
		t.Run(`Given an inspection of a case for the big juniper,
		when `+tt.name+` is added,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newWorkDeps(&workErrs{})
			deps.planned.FindByIDFunc = func(context.Context, uuid.UUID) (*work.Planned, error) {
				return fixtures.PlannedWorkBuilder{ID: &plannedID, OwnerID: &careOwnerID, TreeID: &bigJuniper, CaseID: &caseID, DueOn: new("2027-03-01")}.Build(), nil
			}
			cases := newHealthDeps(&healthErrs{}).cases
			cmd := app.UpdatePlannedWorkCmd{
				ID: plannedID, OwnerID: careOwnerID, At: now, Input: withWorkInput(&inspection, func(in *app.WorkInput) { in.TreeIDs = tt.trees }),
			}

			_, err := app.NewUpdatePlannedWork(deps.users, deps.trees, cases, deps.planned, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				require.Empty(t, deps.planned.UpdateCalls())
				return
			}
			require.NoError(t, err)
			require.Equal(t, []uuid.UUID{bigJuniper, balconyOlive}, deps.planned.UpdateCalls()[0].P.TreeIDs())
		})
	}
}
