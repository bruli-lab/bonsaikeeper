package app_test

import (
	"context"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	workID      = uuid.MustParse("a1a1a1a1-0000-4000-8000-000000000001")
	plannedID   = uuid.MustParse("a1a1a1a1-0000-4000-8000-000000000002")
	strangerID  = uuid.MustParse("a1a1a1a1-0000-4000-8000-000000000003")
	validWork   = app.WorkInput{TreeIDs: []uuid.UUID{bigJuniper}, Kind: "maintenance_pruning", On: "2026-12-01", Notes: " Long shoots. "}
	validPlan   = app.WorkInput{TreeIDs: []uuid.UUID{bigJuniper}, Kind: "transplant", On: "2027-03-10", Notes: "Bigger pot"}
	storedWorks = func() []*work.Work {
		return []*work.Work{
			fixtures.WorkBuilder{ID: &workID, OwnerID: &careOwnerID, TreeID: &bigJuniper, DoneOn: new("2026-11-30")}.Build(),
			fixtures.WorkBuilder{ID: new(uuid.New()), OwnerID: &careOwnerID, TreeID: &balconyOlive, Kind: new(work.Transplant), DoneOn: new("2026-11-10")}.Build(),
		}
	}
)

func withWorkInput(base *app.WorkInput, change func(*app.WorkInput)) app.WorkInput {
	in := *base
	change(&in)
	return in
}

type workErrs struct {
	user, trees, find, write, list error
	owner                          uuid.UUID
	dueOn                          string
	declined                       []uuid.UUID
}

type workDeps struct {
	users   *UserRepositoryMock
	trees   *TreeRepositoryMock
	works   *WorkRepositoryMock
	planned *PlannedWorkRepositoryMock
}

func newWorkDeps(errs *workErrs) workDeps {
	owner := careOwnerID
	if errs.owner != uuid.Nil {
		owner = errs.owner
	}
	dueOn := "2026-11-28"
	if errs.dueOn != "" {
		dueOn = errs.dueOn
	}
	return workDeps{
		users: usersWithRole(user.RoleMember, errs.user),
		trees: &TreeRepositoryMock{
			FindByIDFunc: func(_ context.Context, id uuid.UUID) (*tree.Tree, error) {
				if errs.trees != nil {
					return nil, errs.trees
				}
				for _, t := range careTrees() {
					if t.ID() == id {
						return t, nil
					}
				}
				return nil, tree.ErrNotFound
			},
			FindByOwnerFunc: func(context.Context, uuid.UUID) ([]*tree.Tree, error) {
				if errs.trees != nil {
					return nil, errs.trees
				}
				return careTrees(), nil
			},
		},
		works: &WorkRepositoryMock{
			FindByIDFunc: func(context.Context, uuid.UUID) (*work.Work, error) {
				if errs.find != nil {
					return nil, errs.find
				}
				return fixtures.WorkBuilder{ID: &workID, OwnerID: &owner, TreeID: &bigJuniper}.Build(), nil
			},
			FindByOwnerFunc: func(context.Context, uuid.UUID, uuid.UUID) ([]*work.Work, error) {
				if errs.list != nil {
					return nil, errs.list
				}
				return storedWorks(), nil
			},
			AddFunc:    func(context.Context, *work.Work) error { return errs.write },
			UpdateFunc: func(context.Context, *work.Work) error { return errs.write },
			DeleteFunc: func(context.Context, uuid.UUID) error { return errs.write },
		},
		planned: &PlannedWorkRepositoryMock{
			FindByIDFunc: func(context.Context, uuid.UUID) (*work.Planned, error) {
				if errs.find != nil {
					return nil, errs.find
				}
				return fixtures.PlannedWorkBuilder{ID: &plannedID, OwnerID: &owner, TreeID: &bigJuniper, DueOn: &dueOn, Notes: new("Bigger pot")}.Build(), nil
			},
			FindByOwnerFunc: func(context.Context, uuid.UUID, uuid.UUID) ([]*work.Planned, error) {
				if errs.list != nil {
					return nil, errs.list
				}
				return []*work.Planned{fixtures.PlannedWorkBuilder{ID: &plannedID, OwnerID: &owner, TreeID: &balconyOlive, DueOn: &dueOn}.Build()}, nil
			},
			AddFunc:      func(context.Context, *work.Planned) error { return errs.write },
			UpdateFunc:   func(context.Context, *work.Planned) error { return errs.write },
			DeleteFunc:   func(context.Context, uuid.UUID) error { return errs.write },
			CompleteFunc: func(context.Context, *work.Planned, []*work.Work) error { return errs.write },
		},
	}
}

func TestLogWork_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		cmd         cqs.Command
		errs        workErrs
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{
			name: "an unknown kind", cmd: app.LogWorkCmd{Input: withWorkInput(&validWork, func(in *app.WorkInput) { in.Kind = "watering" })},
			expectedErr: work.ErrInvalidKind,
		},
		{
			name: "an invalid date", cmd: app.LogWorkCmd{Input: withWorkInput(&validWork, func(in *app.WorkInput) { in.On = "yesterday" })},
			expectedErr: work.ErrInvalidDoneOn,
		},
		{
			name: "a date in the future", cmd: app.LogWorkCmd{Input: withWorkInput(&validWork, func(in *app.WorkInput) { in.On = "2026-12-05" })},
			expectedErr: work.ErrInvalidDoneOn,
		},
		{name: "invalid notes", cmd: app.LogWorkCmd{Input: withWorkInput(&validWork, func(in *app.WorkInput) { in.Notes = "a\x00" })}, expectedErr: work.ErrInvalidNotes},
		{
			name: "a tree of someone else", cmd: app.LogWorkCmd{Input: withWorkInput(&validWork, func(in *app.WorkInput) { in.TreeIDs = []uuid.UUID{uuid.New()} })},
			expectedErr: work.ErrInvalidTree,
		},
		{name: "a failing tree lookup", cmd: app.LogWorkCmd{Input: validWork}, errs: workErrs{trees: errTest}, expectedErr: errTest},
		{name: "a failing user lookup", cmd: app.LogWorkCmd{Input: validWork}, errs: workErrs{user: errTest}, expectedErr: errTest},
		{name: "a failing write", cmd: app.LogWorkCmd{Input: validWork}, errs: workErrs{write: errTest}, expectedErr: errTest},
		{name: "no trees", cmd: app.LogWorkCmd{Input: withWorkInput(&validWork, func(in *app.WorkInput) { in.TreeIDs = nil })}, expectedErr: work.ErrNoTrees},
		{name: "a pruning of the big juniper", cmd: app.LogWorkCmd{Input: validWork}},
		{name: "a work on a sold tree", cmd: app.LogWorkCmd{Input: withWorkInput(&validWork, func(in *app.WorkInput) { in.TreeIDs = []uuid.UUID{soldJuniper} })}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newWorkDeps(&tt.errs)
			cmd := tt.cmd
			if c, ok := cmd.(app.LogWorkCmd); ok {
				c.OwnerID, c.At = careOwnerID, now
				cmd = c
			}

			_, err := app.NewLogWork(deps.users, deps.trees, &CaseRepositoryMock{}, deps.works, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				if tt.errs.write == nil {
					require.Empty(t, deps.works.AddCalls())
				}
				return
			}
			require.NoError(t, err)
			saved := deps.works.AddCalls()[0].W
			require.NotEqual(t, uuid.Nil, saved.ID())
			require.Equal(t, cmd.(app.LogWorkCmd).Input.TreeIDs[0], saved.TreeID())
			require.Equal(t, "Long shoots.", saved.Details().Notes.String())
		})
	}
}

func TestUpdateWork_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		cmd         cqs.Command
		errs        workErrs
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "a missing work", cmd: app.UpdateWorkCmd{Input: validWork}, errs: workErrs{find: work.ErrNotFound}, expectedErr: work.ErrNotFound},
		{name: "a work of someone else", cmd: app.UpdateWorkCmd{Input: validWork}, errs: workErrs{owner: strangerID}, expectedErr: work.ErrNotFound},
		{
			name: "other work without notes", cmd: app.UpdateWorkCmd{Input: withWorkInput(&validWork, func(in *app.WorkInput) { in.Kind, in.Notes = "other", "" })},
			expectedErr: work.ErrMissingNotes,
		},
		{name: "a failing write", cmd: app.UpdateWorkCmd{Input: validWork}, errs: workErrs{write: errTest}, expectedErr: errTest},
		{name: "a wiring", cmd: app.UpdateWorkCmd{Input: withWorkInput(&validWork, func(in *app.WorkInput) { in.Kind, in.TreeIDs = "wiring_on", []uuid.UUID{uuid.New()} })}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newWorkDeps(&tt.errs)
			cmd := tt.cmd
			if c, ok := cmd.(app.UpdateWorkCmd); ok {
				c.ID, c.OwnerID, c.At = workID, careOwnerID, now
				cmd = c
			}

			_, err := app.NewUpdateWork(deps.users, deps.works, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			saved := deps.works.UpdateCalls()[0].W
			require.Equal(t, work.WiringOn, saved.Details().Kind)
			require.Equal(t, bigJuniper, saved.TreeID())
		})
	}
}

func TestDeleteWork_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		cmd         cqs.Command
		errs        workErrs
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "a work of someone else", cmd: app.DeleteWorkCmd{ID: workID, OwnerID: careOwnerID}, errs: workErrs{owner: strangerID}, expectedErr: work.ErrNotFound},
		{name: "a failing delete", cmd: app.DeleteWorkCmd{ID: workID, OwnerID: careOwnerID}, errs: workErrs{write: errTest}, expectedErr: errTest},
		{name: "an own work", cmd: app.DeleteWorkCmd{ID: workID, OwnerID: careOwnerID}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newWorkDeps(&tt.errs)

			_, err := app.NewDeleteWork(deps.works, tracer()).Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, workID, deps.works.DeleteCalls()[0].ID)
		})
	}
}

func TestPlanWork_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		cmd         cqs.Command
		errs        workErrs
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "an invalid date", cmd: app.PlanWorkCmd{Input: withWorkInput(&validPlan, func(in *app.WorkInput) { in.On = "" })}, expectedErr: work.ErrInvalidDueOn},
		{
			name: "a date in the past", cmd: app.PlanWorkCmd{Input: withWorkInput(&validPlan, func(in *app.WorkInput) { in.On = "2026-11-30" })},
			expectedErr: work.ErrInvalidDueOn,
		},
		{
			name: "a sold tree", cmd: app.PlanWorkCmd{Input: withWorkInput(&validPlan, func(in *app.WorkInput) { in.TreeIDs = []uuid.UUID{soldJuniper} })},
			expectedErr: work.ErrInactiveTree,
		},
		{
			name: "a tree of someone else", cmd: app.PlanWorkCmd{Input: withWorkInput(&validPlan, func(in *app.WorkInput) { in.TreeIDs = []uuid.UUID{uuid.New()} })},
			expectedErr: work.ErrInvalidTree,
		},
		{name: "a failing user lookup", cmd: app.PlanWorkCmd{Input: validPlan}, errs: workErrs{user: errTest}, expectedErr: errTest},
		{name: "a failing write", cmd: app.PlanWorkCmd{Input: validPlan}, errs: workErrs{write: errTest}, expectedErr: errTest},
		{name: "no trees", cmd: app.PlanWorkCmd{Input: withWorkInput(&validPlan, func(in *app.WorkInput) { in.TreeIDs = nil })}, expectedErr: work.ErrNoTrees},
		{
			name:        "a sold tree among active ones",
			cmd:         app.PlanWorkCmd{Input: withWorkInput(&validPlan, func(in *app.WorkInput) { in.TreeIDs = []uuid.UUID{bigJuniper, soldJuniper} })},
			expectedErr: work.ErrInactiveTree,
		},
		{name: "a transplant in March", cmd: app.PlanWorkCmd{Input: validPlan}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newWorkDeps(&tt.errs)
			cmd := tt.cmd
			if c, ok := cmd.(app.PlanWorkCmd); ok {
				c.ID, c.OwnerID, c.At = plannedID, careOwnerID, now
				cmd = c
			}

			_, err := app.NewPlanWork(deps.users, deps.trees, &CaseRepositoryMock{}, deps.planned, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			saved := deps.planned.AddCalls()[0].P
			require.Equal(t, plannedID, saved.ID())
			require.Equal(t, "2027-03-10", saved.DueOn().String())
			require.Equal(t, work.Transplant, saved.Details().Kind)
		})
	}
}

func TestUpdatePlannedWork_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		cmd         cqs.Command
		errs        workErrs
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "a plan of someone else", cmd: app.UpdatePlannedWorkCmd{Input: validPlan}, errs: workErrs{owner: strangerID}, expectedErr: work.ErrPlannedNotFound},
		{
			name: "another past date", cmd: app.UpdatePlannedWorkCmd{Input: withWorkInput(&validPlan, func(in *app.WorkInput) { in.On = "2026-11-29" })},
			expectedErr: work.ErrInvalidDueOn,
		},
		{name: "a failing write", cmd: app.UpdatePlannedWorkCmd{Input: validPlan}, errs: workErrs{write: errTest}, expectedErr: errTest},
		{name: "no trees", cmd: app.UpdatePlannedWorkCmd{Input: withWorkInput(&validPlan, func(in *app.WorkInput) { in.TreeIDs = nil })}, expectedErr: work.ErrNoTrees},
		{
			name:        "an added sold tree",
			cmd:         app.UpdatePlannedWorkCmd{Input: withWorkInput(&validPlan, func(in *app.WorkInput) { in.TreeIDs = []uuid.UUID{bigJuniper, soldJuniper} })},
			expectedErr: work.ErrInactiveTree,
		},
		{
			name:        "an added tree of someone else",
			cmd:         app.UpdatePlannedWorkCmd{Input: withWorkInput(&validPlan, func(in *app.WorkInput) { in.TreeIDs = []uuid.UUID{uuid.New()} })},
			expectedErr: work.ErrInvalidTree,
		},
		{
			name: "the same overdue date with other notes",
			cmd:  app.UpdatePlannedWorkCmd{Input: withWorkInput(&validPlan, func(in *app.WorkInput) { in.On, in.Notes = "2026-11-28", "Root pruning" })},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newWorkDeps(&tt.errs)
			cmd := tt.cmd
			if c, ok := cmd.(app.UpdatePlannedWorkCmd); ok {
				c.ID, c.OwnerID, c.At = plannedID, careOwnerID, now
				cmd = c
			}

			_, err := app.NewUpdatePlannedWork(deps.users, deps.trees, &CaseRepositoryMock{}, deps.planned, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			saved := deps.planned.UpdateCalls()[0].P
			require.Equal(t, "Root pruning", saved.Details().Notes.String())
			require.Equal(t, []uuid.UUID{bigJuniper}, saved.TreeIDs())
		})
	}
}

func TestPostponePlannedWork_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		cmd         cqs.Command
		errs        workErrs
		expectedErr error
		expectedOn  string
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "a missing plan", cmd: app.PostponePlannedWorkCmd{}, errs: workErrs{find: work.ErrPlannedNotFound}, expectedErr: work.ErrPlannedNotFound},
		{name: "an invalid date", cmd: app.PostponePlannedWorkCmd{To: "soon"}, expectedErr: work.ErrInvalidDueOn},
		{name: "a past date", cmd: app.PostponePlannedWorkCmd{To: "2026-11-30"}, expectedErr: work.ErrInvalidDueOn},
		{name: "a failing write", cmd: app.PostponePlannedWorkCmd{}, errs: workErrs{write: errTest}, expectedErr: errTest},
		{name: "a reminder of an older date", cmd: app.PostponePlannedWorkCmd{ExpectedDueOn: "2026-11-27"}, expectedErr: care.ErrReminderOutdated},
		{name: "no date", cmd: app.PostponePlannedWorkCmd{}, expectedOn: "2026-12-02"},
		{name: "the reminder of the plan", cmd: app.PostponePlannedWorkCmd{ExpectedDueOn: "2026-11-28"}, expectedOn: "2026-12-02"},
		{name: "a date in January", cmd: app.PostponePlannedWorkCmd{To: "2027-01-15"}, expectedOn: "2027-01-15"},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newWorkDeps(&tt.errs)
			cmd := tt.cmd
			if c, ok := cmd.(app.PostponePlannedWorkCmd); ok {
				c.ID, c.OwnerID, c.At = plannedID, careOwnerID, now
				cmd = c
			}

			_, err := app.NewPostponePlannedWork(deps.users, deps.planned, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expectedOn, deps.planned.UpdateCalls()[0].P.DueOn().String())
		})
	}
}

func TestDoPlannedWork_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		cmd         cqs.Command
		errs        workErrs
		expectedErr error
		expectedOn  string
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "a plan of someone else", cmd: app.DoPlannedWorkCmd{}, errs: workErrs{owner: strangerID}, expectedErr: work.ErrPlannedNotFound},
		{name: "an invalid date", cmd: app.DoPlannedWorkCmd{DoneOn: "today"}, expectedErr: work.ErrInvalidDoneOn},
		{name: "a date in the future", cmd: app.DoPlannedWorkCmd{DoneOn: "2026-12-04"}, expectedErr: work.ErrInvalidDoneOn},
		{name: "a failing write", cmd: app.DoPlannedWorkCmd{}, errs: workErrs{write: errTest}, expectedErr: errTest},
		{name: "a tree outside the plan", cmd: app.DoPlannedWorkCmd{TreeIDs: []uuid.UUID{balconyOlive}}, expectedErr: work.ErrTreeNotPlanned},
		{name: "a reminder of an older date", cmd: app.DoPlannedWorkCmd{ExpectedDueOn: "2026-11-27"}, expectedErr: care.ErrReminderOutdated},
		{name: "no date", cmd: app.DoPlannedWorkCmd{}, expectedOn: "2026-12-01"},
		{name: "the reminder of the plan", cmd: app.DoPlannedWorkCmd{ExpectedDueOn: "2026-11-28"}, expectedOn: "2026-12-01"},
		{name: "a date before the plan", cmd: app.DoPlannedWorkCmd{DoneOn: "2026-11-25"}, expectedOn: "2026-11-25"},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newWorkDeps(&tt.errs)
			cmd := tt.cmd
			if c, ok := cmd.(app.DoPlannedWorkCmd); ok {
				c.ID, c.OwnerID, c.At = plannedID, careOwnerID, now
				cmd = c
			}

			_, err := app.NewDoPlannedWork(deps.users, deps.planned, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			call := deps.planned.CompleteCalls()[0]
			require.Equal(t, plannedID, call.P.ID())
			require.True(t, call.P.Finished())
			require.Len(t, call.Works, 1)
			w := call.Works[0]
			require.NotEqual(t, uuid.Nil, w.ID())
			require.Equal(t, bigJuniper, w.TreeID())
			require.Equal(t, work.Transplant, w.Details().Kind)
			require.Equal(t, "Bigger pot", w.Details().Notes.String())
			require.Equal(t, tt.expectedOn, w.Details().On.String())
		})
	}
}

func TestDeletePlannedWork_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		cmd         cqs.Command
		errs        workErrs
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{
			name: "a plan of someone else", cmd: app.DeletePlannedWorkCmd{ID: plannedID, OwnerID: careOwnerID}, errs: workErrs{owner: strangerID},
			expectedErr: work.ErrPlannedNotFound,
		},
		{name: "a failing delete", cmd: app.DeletePlannedWorkCmd{ID: plannedID, OwnerID: careOwnerID}, errs: workErrs{write: errTest}, expectedErr: errTest},
		{name: "an own plan", cmd: app.DeletePlannedWorkCmd{ID: plannedID, OwnerID: careOwnerID}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newWorkDeps(&tt.errs)

			_, err := app.NewDeletePlannedWork(deps.planned, tracer()).Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, plannedID, deps.planned.DeleteCalls()[0].ID)
		})
	}
}

func TestListWorks_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		query         cqs.Query
		errs          workErrs
		expectedErr   error
		expectedViews []app.WorkView
	}{
		{name: "an invalid query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "a failing list", query: app.ListWorksQuery{}, errs: workErrs{list: errTest}, expectedErr: errTest},
		{name: "a failing tree list", query: app.ListWorksQuery{}, errs: workErrs{trees: errTest}, expectedErr: errTest},
		{
			name: "every work", query: app.ListWorksQuery{},
			expectedViews: []app.WorkView{
				{ID: workID, Trees: []app.NamedRef{{ID: bigJuniper, Name: "Savina gran"}}, Kind: "maintenance_pruning", On: "2026-11-30", Notes: "Shortened the long shoots."},
				{Trees: []app.NamedRef{{ID: balconyOlive, Name: "Ullastre del balcó"}}, Kind: "transplant", On: "2026-11-10", Notes: "Shortened the long shoots."},
			},
		},
		{
			name: "only the transplants", query: app.ListWorksQuery{Kind: "transplant"},
			expectedViews: []app.WorkView{{
				Trees: []app.NamedRef{{ID: balconyOlive, Name: "Ullastre del balcó"}}, Kind: "transplant", On: "2026-11-10", Notes: "Shortened the long shoots.",
			}},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newWorkDeps(&tt.errs)

			result, err := app.NewListWorks(deps.trees, deps.works, tracer()).Handle(t.Context(), tt.query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			views, ok := result.([]app.WorkView)
			require.True(t, ok)
			for i := range views {
				if views[i].ID != workID {
					views[i].ID = uuid.Nil
				}
			}
			require.Equal(t, tt.expectedViews, views)
		})
	}
}

func TestListPlannedWorks_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		query       cqs.Query
		errs        workErrs
		expectedErr error
	}{
		{name: "an invalid query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "a failing list", query: app.ListPlannedWorksQuery{}, errs: workErrs{list: errTest}, expectedErr: errTest},
		{name: "a failing tree list", query: app.ListPlannedWorksQuery{}, errs: workErrs{trees: errTest}, expectedErr: errTest},
		{name: "a planned transplant", query: app.ListPlannedWorksQuery{OwnerID: careOwnerID, TreeID: balconyOlive}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newWorkDeps(&tt.errs)

			result, err := app.NewListPlannedWorks(deps.trees, deps.planned, tracer()).Handle(t.Context(), tt.query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, balconyOlive, deps.planned.FindByOwnerCalls()[0].TreeID)
			require.Equal(t, []app.WorkView{{
				ID: plannedID, Trees: []app.NamedRef{{ID: balconyOlive, Name: "Ullastre del balcó"}}, Kind: "transplant", On: "2026-11-28",
				Notes: "Shortened the long shoots.", Planned: true,
			}}, result)
		})
	}
}

func TestFindWork_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		query       cqs.Query
		errs        workErrs
		expectedErr error
	}{
		{name: "an invalid query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "a work of someone else", query: app.FindWorkQuery{ID: workID, OwnerID: careOwnerID}, errs: workErrs{owner: strangerID}, expectedErr: work.ErrNotFound},
		{name: "a failing tree list", query: app.FindWorkQuery{ID: workID, OwnerID: careOwnerID}, errs: workErrs{trees: errTest}, expectedErr: errTest},
		{name: "an own work", query: app.FindWorkQuery{ID: workID, OwnerID: careOwnerID}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newWorkDeps(&tt.errs)

			result, err := app.NewFindWork(deps.trees, deps.works, tracer()).Handle(t.Context(), tt.query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			v, ok := result.(app.WorkView)
			require.True(t, ok)
			require.Equal(t, "Savina gran", v.TreeNames())
			require.False(t, v.Planned)
		})
	}
}

func TestFindPlannedWork_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		query       cqs.Query
		errs        workErrs
		expectedErr error
	}{
		{name: "an invalid query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{
			name: "a plan of someone else", query: app.FindPlannedWorkQuery{ID: plannedID, OwnerID: careOwnerID}, errs: workErrs{owner: strangerID},
			expectedErr: work.ErrPlannedNotFound,
		},
		{name: "a failing tree list", query: app.FindPlannedWorkQuery{ID: plannedID, OwnerID: careOwnerID}, errs: workErrs{trees: errTest}, expectedErr: errTest},
		{name: "an own plan", query: app.FindPlannedWorkQuery{ID: plannedID, OwnerID: careOwnerID}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newWorkDeps(&tt.errs)

			result, err := app.NewFindPlannedWork(deps.trees, deps.planned, tracer()).Handle(t.Context(), tt.query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			v, ok := result.(app.WorkView)
			require.True(t, ok)
			require.True(t, v.Planned)
			require.Equal(t, "2026-11-28", v.On)
		})
	}
}

func TestPlannedWork_SeveralTrees(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name             string
		trees            []uuid.UUID
		expectedWorks    []uuid.UUID
		expectedPending  []uuid.UUID
		expectedFinished bool
	}{
		{name: "only the big juniper", trees: []uuid.UUID{bigJuniper}, expectedWorks: []uuid.UUID{bigJuniper}, expectedPending: []uuid.UUID{balconyOlive}},
		{name: "no tree chosen", expectedWorks: []uuid.UUID{bigJuniper, balconyOlive}, expectedFinished: true},
	}
	for _, tt := range tests {
		t.Run(`Given a transplant planned for the big juniper and the olive,
		when it is done for `+tt.name+`,
		then one work per done tree is logged and the rest stay pending`, func(t *testing.T) {
			t.Parallel()
			deps := newWorkDeps(&workErrs{})
			deps.planned.FindByIDFunc = func(context.Context, uuid.UUID) (*work.Planned, error) {
				return fixtures.PlannedWorkBuilder{ID: &plannedID, OwnerID: &careOwnerID, TreeIDs: &[]uuid.UUID{bigJuniper, balconyOlive}}.Build(), nil
			}

			_, err := app.NewDoPlannedWork(deps.users, deps.planned, tracer()).Handle(t.Context(), app.DoPlannedWorkCmd{
				ID: plannedID, OwnerID: careOwnerID, TreeIDs: tt.trees, At: now,
			})

			require.NoError(t, err)
			call := deps.planned.CompleteCalls()[0]
			done := make([]uuid.UUID, 0, len(call.Works))
			for _, w := range call.Works {
				done = append(done, w.TreeID())
			}
			require.ElementsMatch(t, tt.expectedWorks, done)
			require.Equal(t, tt.expectedFinished, call.P.Finished())
			if !tt.expectedFinished {
				require.Equal(t, tt.expectedPending, call.P.TreeIDs())
			}
		})
	}
	t.Run(`Given a pruning done on two trees,
	when it is logged,
	then each tree gets its own work`, func(t *testing.T) {
		t.Parallel()
		deps := newWorkDeps(&workErrs{})

		_, err := app.NewLogWork(deps.users, deps.trees, &CaseRepositoryMock{}, deps.works, tracer()).Handle(t.Context(), app.LogWorkCmd{
			OwnerID: careOwnerID, At: now, Input: withWorkInput(&validWork, func(in *app.WorkInput) { in.TreeIDs = []uuid.UUID{bigJuniper, balconyOlive, bigJuniper} }),
		})

		require.NoError(t, err)
		calls := deps.works.AddCalls()
		require.Len(t, calls, 2)
		require.Equal(t, bigJuniper, calls[0].W.TreeID())
		require.Equal(t, balconyOlive, calls[1].W.TreeID())
		require.NotEqual(t, calls[0].W.ID(), calls[1].W.ID())
	})
}
