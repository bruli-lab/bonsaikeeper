package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/species"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	thinningID = uuid.MustParse("14000000-0000-4000-8000-000000000008")
	mekiriID   = uuid.MustParse("14000000-0000-4000-8000-000000000001")
	templates  = []*work.Template{
		work.RestoreTemplate(&work.TemplateData{
			ID: mekiriID, Scope: "Pinus thunbergii", NameCa: "Mekiri", NameEn: "Mekiri", Kind: work.CandleRemoval,
			From: work.MonthDay{Month: time.June, Day: 15}, To: work.MonthDay{Month: time.July, Day: 15},
		}),
		work.RestoreTemplate(&work.TemplateData{
			ID: thinningID, Scope: "Juniperus", NameCa: "Aclarida del verd", NameEn: "Foliage thinning", Kind: work.MaintenancePruning,
			From: work.MonthDay{Month: time.May, Day: 1}, To: work.MonthDay{Month: time.September, Day: 30},
			DescriptionCa: "Aclarir les masses de verd.", DescriptionEn: "Thin the foliage pads.",
		}),
	}
)

type templateDeps struct {
	workDeps
	species   *SpeciesRepositoryMock
	templates *WorkTemplateRepositoryMock
}

func newTemplateDeps(errs *workErrs, plans ...*work.Planned) templateDeps {
	deps := templateDeps{workDeps: newWorkDeps(errs)}
	deps.planned.FindByOwnerFunc = func(context.Context, uuid.UUID, uuid.UUID) ([]*work.Planned, error) { return plans, errs.list }
	deps.species = &SpeciesRepositoryMock{FindByIDFunc: func(_ context.Context, id uuid.UUID) (*species.Species, error) {
		name := "Olea europaea"
		if id == juniperID {
			name = "Juniperus chinensis 'Itoigawa'"
		}
		return fixtures.SpeciesBuilder{ID: &id, ScientificName: &name}.Build(), nil
	}}
	deps.templates = &WorkTemplateRepositoryMock{
		FindAllFunc:      func(context.Context) ([]*work.Template, error) { return templates, nil },
		FindDeclinedFunc: func(context.Context, uuid.UUID, uuid.UUID) ([]uuid.UUID, error) { return errs.declined, nil },
		DeclineFunc:      func(context.Context, uuid.UUID, uuid.UUID, []uuid.UUID, time.Time) error { return errs.write },
	}
	return deps
}

func thinningPlan(trees, done []uuid.UUID) *work.Planned {
	return fixtures.PlannedWorkBuilder{
		ID: &plannedID, OwnerID: &careOwnerID, TreeIDs: &trees, DoneTrees: &done, DueOn: new("2027-06-15"), Yearly: new("2027-06-15"),
		Kind: new(work.MaintenancePruning), TemplateID: &thinningID,
	}.Build()
}

func TestListWorkTemplates_Handle(t *testing.T) {
	t.Parallel()
	base := app.WorkTemplateView{
		ID: thinningID, Name: "Aclarida del verd", Kind: "maintenance_pruning", Description: "Aclarir les masses de verd.",
		FromMonth: 5, FromDay: 1, ToMonth: 9, ToDay: 30, Suggested: "2027-07-16",
	}
	tests := []struct {
		name     string
		query    cqs.Query
		plans    []*work.Planned
		errs     workErrs
		expected []app.WorkTemplateView
		err      error
	}{
		{name: "an invalid query", query: otherQuery{}, err: cqs.InvalidQueryError{}},
		{name: "a tree of someone else", query: app.ListWorkTemplatesQuery{TreeID: uuid.New()}, err: tree.ErrNotFound},
		{name: "a sold juniper", query: app.ListWorkTemplatesQuery{TreeID: soldJuniper}, expected: []app.WorkTemplateView{}},
		{name: "an olive", query: app.ListWorkTemplatesQuery{TreeID: balconyOlive}, expected: []app.WorkTemplateView{}},
		{name: "a juniper without plans", query: app.ListWorkTemplatesQuery{TreeID: bigJuniper}, expected: []app.WorkTemplateView{base}},
		{
			name: "a juniper in English", query: app.ListWorkTemplatesQuery{TreeID: bigJuniper, Locale: "en"},
			expected: []app.WorkTemplateView{func() app.WorkTemplateView {
				v := base
				v.Name, v.Description = "Foliage thinning", "Thin the foliage pads."
				return v
			}()},
		},
		{
			name: "a juniper whose plan is for another tree", query: app.ListWorkTemplatesQuery{TreeID: bigJuniper},
			plans: []*work.Planned{thinningPlan([]uuid.UUID{smallJuniper}, nil)},
			expected: []app.WorkTemplateView{func() app.WorkTemplateView {
				v := base
				v.JoinOn = "2027-06-15"
				return v
			}()},
		},
		{
			name: "a juniper in the plan", query: app.ListWorkTemplatesQuery{TreeID: bigJuniper},
			plans: []*work.Planned{thinningPlan([]uuid.UUID{bigJuniper, smallJuniper}, nil)},
			expected: []app.WorkTemplateView{func() app.WorkTemplateView {
				v := base
				v.PlanID, v.PlannedOn = plannedID, "2027-06-15"
				return v
			}()},
		},
		{
			name: "a juniper done this year", query: app.ListWorkTemplatesQuery{TreeID: bigJuniper},
			plans: []*work.Planned{thinningPlan([]uuid.UUID{bigJuniper, smallJuniper}, []uuid.UUID{bigJuniper})},
			expected: []app.WorkTemplateView{func() app.WorkTemplateView {
				v := base
				v.PlanID, v.PlannedOn, v.Done = plannedID, "2028-06-15", true
				return v
			}()},
		},
		{
			name: "a juniper that said no", query: app.ListWorkTemplatesQuery{TreeID: bigJuniper}, errs: workErrs{declined: []uuid.UUID{thinningID}},
			expected: []app.WorkTemplateView{func() app.WorkTemplateView {
				v := base
				v.Declined = true
				return v
			}()},
		},
		{name: "a failing plan lookup", query: app.ListWorkTemplatesQuery{TreeID: bigJuniper}, errs: workErrs{list: errTest}, err: errTest},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newTemplateDeps(&tt.errs, tt.plans...)
			query := tt.query
			if q, ok := query.(app.ListWorkTemplatesQuery); ok {
				q.OwnerID, q.At = careOwnerID, time.Date(2026, time.December, 4, 10, 0, 0, 0, time.UTC)
				query = q
			}

			result, err := app.NewListWorkTemplates(deps.users, deps.trees, deps.species, deps.planned, deps.templates, tracer()).Handle(t.Context(), query)

			if tt.err != nil {
				requireError(t, tt.err, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expected, result)
		})
	}
}

func TestPlanFromTemplate_Handle(t *testing.T) {
	t.Parallel()
	valid := app.PlanFromTemplateCmd{TemplateID: thinningID, TreeIDs: []uuid.UUID{bigJuniper}, On: "2027-06-01"}
	with := func(change func(*app.PlanFromTemplateCmd)) app.PlanFromTemplateCmd {
		c := valid
		change(&c)
		return c
	}
	tests := []struct {
		name          string
		cmd           cqs.Command
		plans         []*work.Planned
		errs          workErrs
		expectedErr   error
		expectedAdded bool
		expectedTrees []uuid.UUID
		expectedDue   string
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "an unknown template", cmd: with(func(c *app.PlanFromTemplateCmd) { c.TemplateID = uuid.New() }), expectedErr: work.ErrTemplateNotFound},
		{name: "a template of another species", cmd: with(func(c *app.PlanFromTemplateCmd) { c.TemplateID = mekiriID }), expectedErr: work.ErrTemplateNotForTree},
		{name: "a sold tree", cmd: with(func(c *app.PlanFromTemplateCmd) { c.TreeIDs = []uuid.UUID{soldJuniper} }), expectedErr: work.ErrInactiveTree},
		{name: "a date in the past", cmd: with(func(c *app.PlanFromTemplateCmd) { c.On = "2026-11-01" }), expectedErr: work.ErrInvalidDueOn},
		{name: "a failing write", cmd: valid, errs: workErrs{write: errTest}, expectedErr: errTest},
		{name: "no plan of the template yet", cmd: valid, expectedAdded: true, expectedTrees: []uuid.UUID{bigJuniper}, expectedDue: "2027-06-01"},
		{
			name: "a plan of the template for another juniper", cmd: valid, plans: []*work.Planned{thinningPlan([]uuid.UUID{smallJuniper}, nil)},
			expectedTrees: []uuid.UUID{bigJuniper, smallJuniper}, expectedDue: "2027-06-15",
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newTemplateDeps(&tt.errs, tt.plans...)
			cmd := tt.cmd
			if c, ok := cmd.(app.PlanFromTemplateCmd); ok {
				c.ID, c.OwnerID, c.At = plannedID, careOwnerID, now
				cmd = c
			}

			_, err := app.NewPlanFromTemplate(deps.users, deps.trees, deps.species, deps.planned, deps.templates, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			saved := deps.planned.UpdateCalls()
			if tt.expectedAdded {
				require.Empty(t, saved)
				p := deps.planned.AddCalls()[0].P
				require.Equal(t, work.MaintenancePruning, p.Details().Kind)
				require.Equal(t, thinningID, p.TemplateID())
				require.Equal(t, tt.expectedDue, p.Yearly().String())
				saved = append(saved, struct {
					Ctx context.Context
					P   *work.Planned
				}{P: p})
			}
			require.Len(t, saved, 1)
			require.True(t, saved[0].P.IsYearly())
			require.ElementsMatch(t, tt.expectedTrees, saved[0].P.TreeIDs())
			require.Equal(t, tt.expectedDue, saved[0].P.DueOn().String())
		})
	}
}

func TestPlanWork_Yearly(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		yearly bool
	}{
		{name: "a one-off transplant"},
		{name: "a yearly pruning", yearly: true},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when PlanWork handles it,
		then the plan repeats only when asked`, func(t *testing.T) {
			t.Parallel()
			deps := newWorkDeps(&workErrs{})
			in := withWorkInput(&validPlan, func(in *app.WorkInput) { in.Yearly = tt.yearly })

			_, err := app.NewPlanWork(deps.users, deps.trees, &CaseRepositoryMock{}, deps.planned, tracer()).
				Handle(t.Context(), app.PlanWorkCmd{ID: plannedID, OwnerID: careOwnerID, Input: in, At: now})

			require.NoError(t, err)
			saved := deps.planned.AddCalls()[0].P
			require.Equal(t, tt.yearly, saved.IsYearly())
			if tt.yearly {
				require.Equal(t, "2027-03-10", saved.Yearly().String())
			}
		})
	}
}

func TestFindWorkTemplate_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		query    cqs.Query
		expected string
		err      error
	}{
		{name: "an invalid query", query: otherQuery{}, err: cqs.InvalidQueryError{}},
		{name: "an unknown template", query: app.FindWorkTemplateQuery{ID: uuid.New()}, err: work.ErrTemplateNotFound},
		{name: "the Mekiri in English", query: app.FindWorkTemplateQuery{ID: mekiriID, Locale: "en"}, expected: "Mekiri"},
		{name: "the thinning in Catalan", query: app.FindWorkTemplateQuery{ID: thinningID, Locale: "ca"}, expected: "Aclarida del verd"},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newTemplateDeps(&workErrs{})

			result, err := app.NewFindWorkTemplate(deps.templates, tracer()).Handle(t.Context(), tt.query)

			if tt.err != nil {
				requireError(t, tt.err, err)
				return
			}
			require.NoError(t, err)
			v, ok := result.(app.WorkTemplateView)
			require.True(t, ok)
			require.Equal(t, tt.expected, v.Name)
			require.Empty(t, v.Suggested)
		})
	}
}

func TestAnswerUsualWorks_Handle(t *testing.T) {
	t.Parallel()
	plan := []app.UsualWorkChoice{{TemplateID: thinningID, On: "2027-06-01"}}
	tests := []struct {
		name            string
		cmd             cqs.Command
		plans           []*work.Planned
		errs            workErrs
		expectedErr     error
		expectedAdded   int
		expectedUpdated int
		expectedDecline []uuid.UUID
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "an unknown template", cmd: app.AnswerUsualWorksCmd{TreeID: bigJuniper, Decline: []uuid.UUID{uuid.New()}}, expectedErr: work.ErrTemplateNotFound},
		{
			name: "a template of another species", cmd: app.AnswerUsualWorksCmd{TreeID: bigJuniper, Decline: []uuid.UUID{mekiriID}},
			expectedErr: work.ErrTemplateNotForTree,
		},
		{name: "a sold tree", cmd: app.AnswerUsualWorksCmd{TreeID: soldJuniper, Plan: plan}, expectedErr: work.ErrInactiveTree},
		{
			name: "a past date", cmd: app.AnswerUsualWorksCmd{TreeID: bigJuniper, Plan: []app.UsualWorkChoice{{TemplateID: thinningID, On: "2026-01-01"}}},
			expectedErr: work.ErrInvalidDueOn,
		},
		{name: "a failing write", cmd: app.AnswerUsualWorksCmd{TreeID: bigJuniper, Plan: plan}, errs: workErrs{write: errTest}, expectedErr: errTest},
		{name: "the thinning planned", cmd: app.AnswerUsualWorksCmd{TreeID: bigJuniper, Plan: plan}, expectedAdded: 1},
		{
			name: "the thinning joining the plan of another juniper", cmd: app.AnswerUsualWorksCmd{TreeID: bigJuniper, Plan: plan},
			plans: []*work.Planned{thinningPlan([]uuid.UUID{smallJuniper}, nil)}, expectedUpdated: 1,
		},
		{
			name: "no, thanks", cmd: app.AnswerUsualWorksCmd{TreeID: bigJuniper, Decline: []uuid.UUID{thinningID}},
			expectedDecline: []uuid.UUID{thinningID},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newTemplateDeps(&tt.errs, tt.plans...)
			cmd := tt.cmd
			if c, ok := cmd.(app.AnswerUsualWorksCmd); ok {
				c.OwnerID, c.At = careOwnerID, now
				cmd = c
			}

			_, err := app.NewAnswerUsualWorks(deps.users, deps.trees, deps.species, deps.planned, deps.templates, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Len(t, deps.planned.AddCalls(), tt.expectedAdded)
			require.Len(t, deps.planned.UpdateCalls(), tt.expectedUpdated)
			for _, c := range deps.planned.AddCalls() {
				require.True(t, c.P.IsYearly())
				require.Equal(t, thinningID, c.P.TemplateID())
				require.Equal(t, []uuid.UUID{bigJuniper}, c.P.TreeIDs())
			}
			for _, c := range deps.planned.UpdateCalls() {
				require.ElementsMatch(t, []uuid.UUID{bigJuniper, smallJuniper}, c.P.TreeIDs())
			}
			if tt.expectedDecline == nil {
				require.Empty(t, deps.templates.DeclineCalls())
				return
			}
			call := deps.templates.DeclineCalls()[0]
			require.Equal(t, careOwnerID, call.OwnerID)
			require.Equal(t, bigJuniper, call.TreeID)
			require.Equal(t, tt.expectedDecline, call.TemplateIDs)
		})
	}
}
