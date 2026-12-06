package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	planID           = uuid.MustParse("b0b0b0b0-0000-4000-8000-000000000001")
	calciumBottle    = uuid.MustParse("b0b0b0b0-0000-4000-8000-000000000002")
	soapBottle       = uuid.MustParse("b0b0b0b0-0000-4000-8000-000000000003")
	validFeedingPlan = app.PlanInput{Name: " Adob 2027 ", PrepDay: "1", BottleMl: "450"}
	validBottle      = app.BottleInput{Products: []app.ProductDoseInput{{ProductID: soapID, Dose: "8 ml"}, {ProductID: calciumID, Dose: "5,4 g"}}, Weeks: "4, 6-8"}
)

func storedPlan() *care.FeedingPlan {
	return fixtures.FeedingPlanBuilder{
		ID: &planID, OwnerID: &careOwnerID, StartOn: new("2026-12-07"),
		Bottles: new([]care.FeedingBottle{
			{ID: calciumBottle, Products: []care.ProductDose{fixtures.ProductDose(calciumID, "43 ml")}, Weeks: []int{1, 3}},
			{ID: soapBottle, Products: []care.ProductDose{fixtures.ProductDose(soapID, "8 ml")}, Weeks: []int{2}},
		}),
	}.Build()
}

type planErrs struct {
	careErrs
	find, write, list error
	stored            *care.FeedingPlan
	noTrees           bool
}

type planDeps struct {
	careDeps
	plans     *FeedingPlanRepositoryMock
	saved     **care.FeedingPlan
	completed **care.Application
}

func newPlanDeps(errs *planErrs) planDeps {
	var saved *care.FeedingPlan
	var completed *care.Application
	stored := errs.stored
	if stored == nil {
		stored = storedPlan()
	}
	write := func(p *care.FeedingPlan) error {
		saved = p
		return errs.write
	}
	deps := newCareDeps(&errs.careErrs)
	if errs.noTrees {
		deps.trees.FindByOwnerFunc = func(context.Context, uuid.UUID) ([]*tree.Tree, error) { return nil, nil }
	}
	return planDeps{
		careDeps: deps,
		plans: &FeedingPlanRepositoryMock{
			FindByIDFunc: func(_ context.Context, id uuid.UUID) (*care.FeedingPlan, error) {
				if errs.find != nil {
					return nil, errs.find
				}
				if id != stored.ID() {
					return nil, care.ErrPlanNotFound
				}
				return stored, nil
			},
			FindByOwnerFunc: func(context.Context, uuid.UUID) ([]*care.FeedingPlan, error) {
				if errs.list != nil {
					return nil, errs.list
				}
				return []*care.FeedingPlan{stored}, nil
			},
			AddFunc:    func(_ context.Context, p *care.FeedingPlan) error { return write(p) },
			UpdateFunc: func(_ context.Context, p *care.FeedingPlan) error { return write(p) },
			CompleteFunc: func(_ context.Context, p *care.FeedingPlan, a *care.Application) error {
				completed = a
				return write(p)
			},
			DeleteFunc: func(context.Context, uuid.UUID) error { return errs.write },
		},
		saved:     &saved,
		completed: &completed,
	}
}

func TestCreateFeedingPlan_Handle(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, time.December, 6, 10, 0, 0, 0, time.UTC)
	cmd := app.CreateFeedingPlanCmd{ID: uuid.New(), OwnerID: careOwnerID, Input: validFeedingPlan, At: now}
	withInput := func(change func(in *app.PlanInput)) app.CreateFeedingPlanCmd {
		c := cmd
		change(&c.Input)
		return c
	}
	tests := []struct {
		name        string
		cmd         cqs.Command
		errs        planErrs
		expectedErr error
	}{
		{name: "an invalid command", cmd: app.DeleteFeedingPlanCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "an empty name", cmd: withInput(func(in *app.PlanInput) { in.Name = " " }), expectedErr: care.ErrInvalidPlanName},
		{name: "a day by name", cmd: withInput(func(in *app.PlanInput) { in.PrepDay = "Monday" }), expectedErr: care.ErrInvalidPrepDay},
		{name: "a day out of the week", cmd: withInput(func(in *app.PlanInput) { in.PrepDay = "7" }), expectedErr: care.ErrInvalidPrepDay},
		{name: "an invalid bottle", cmd: withInput(func(in *app.PlanInput) { in.BottleMl = "a lot" }), expectedErr: care.ErrInvalidDosing},
		{name: "an empty bottle", cmd: withInput(func(in *app.PlanInput) { in.BottleMl = "0" }), expectedErr: care.ErrInvalidDosing},
		{name: "a failing user lookup", cmd: cmd, errs: planErrs{careErrs: careErrs{user: errTest}}, expectedErr: errTest},
		{name: "a failing write", cmd: cmd, errs: planErrs{write: errTest}, expectedErr: errTest},
		{name: "a valid plan", cmd: cmd},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newPlanDeps(&tt.errs)

			_, err := app.NewCreateFeedingPlan(deps.users, deps.plans, tracer()).Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			p := *deps.saved
			require.Equal(t, "Adob 2027", p.Name().String())
			require.Equal(t, time.Monday, p.PrepDay())
			require.Equal(t, "2026-11-30", p.StartOn().String())
			require.InDelta(t, 450, p.Dosing().BottleMl(), 1e-9)
		})
	}
}

func TestUpdateFeedingPlan_Handle(t *testing.T) {
	t.Parallel()
	cmd := app.UpdateFeedingPlanCmd{ID: planID, OwnerID: careOwnerID, Input: validFeedingPlan, At: time.Now()}
	tooSmall := cmd
	tooSmall.Input.BottleMl = "40"
	invalid := cmd
	invalid.Input.Name = ""
	tests := []struct {
		name        string
		cmd         cqs.Command
		errs        planErrs
		expectedErr error
	}{
		{name: "an invalid command", cmd: app.DeleteFeedingPlanCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "an invalid input", cmd: invalid, expectedErr: care.ErrInvalidPlanName},
		{name: "a missing plan", cmd: app.UpdateFeedingPlanCmd{ID: uuid.New(), OwnerID: careOwnerID, Input: validFeedingPlan}, expectedErr: care.ErrPlanNotFound},
		{name: "a plan of another owner", cmd: app.UpdateFeedingPlanCmd{ID: planID, OwnerID: uuid.New(), Input: validFeedingPlan}, expectedErr: care.ErrPlanNotFound},
		{name: "a bottle smaller than the calcium", cmd: tooSmall, expectedErr: care.ErrBottleOverflow},
		{name: "a failing user lookup", cmd: cmd, errs: planErrs{careErrs: careErrs{user: errTest}}, expectedErr: errTest},
		{name: "a failing write", cmd: cmd, errs: planErrs{write: errTest}, expectedErr: errTest},
		{name: "a valid change", cmd: cmd},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newPlanDeps(&tt.errs)

			_, err := app.NewUpdateFeedingPlan(deps.users, deps.plans, tracer()).Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, "Adob 2027", (*deps.saved).Name().String())
		})
	}
}

func TestDeleteFeedingPlan_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		cmd         cqs.Command
		errs        planErrs
		expectedErr error
	}{
		{name: "an invalid command", cmd: app.UpdateFeedingPlanCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "a plan of another owner", cmd: app.DeleteFeedingPlanCmd{ID: planID, OwnerID: uuid.New()}, expectedErr: care.ErrPlanNotFound},
		{name: "a failing delete", cmd: app.DeleteFeedingPlanCmd{ID: planID, OwnerID: careOwnerID}, errs: planErrs{write: errTest}, expectedErr: errTest},
		{name: "the own plan", cmd: app.DeleteFeedingPlanCmd{ID: planID, OwnerID: careOwnerID}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newPlanDeps(&tt.errs)

			_, err := app.NewDeleteFeedingPlan(deps.plans, tracer()).Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Len(t, deps.plans.DeleteCalls(), 1)
		})
	}
}

func TestSaveFeedingBottle_Handle(t *testing.T) {
	t.Parallel()
	newBottle := uuid.New()
	cmd := app.SaveFeedingBottleCmd{PlanID: planID, BottleID: newBottle, OwnerID: careOwnerID, Input: validBottle, At: time.Now()}
	withInput := func(change func(in *app.BottleInput)) app.SaveFeedingBottleCmd {
		c := cmd
		change(&c.Input)
		return c
	}
	tests := []struct {
		name        string
		cmd         cqs.Command
		errs        planErrs
		expectedErr error
		weeks       []int
	}{
		{name: "an invalid command", cmd: app.DeleteFeedingPlanCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "no weeks", cmd: withInput(func(in *app.BottleInput) { in.Weeks = " , " }), expectedErr: care.ErrNoWeeks},
		{name: "a week that is not a number", cmd: withInput(func(in *app.BottleInput) { in.Weeks = "4, five" }), expectedErr: care.ErrInvalidWeek},
		{name: "a range backwards", cmd: withInput(func(in *app.BottleInput) { in.Weeks = "8-6" }), expectedErr: care.ErrInvalidWeek},
		{name: "a week of the calcium", cmd: withInput(func(in *app.BottleInput) { in.Weeks = "3" }), expectedErr: care.ErrWeekTaken},
		{name: "a dose per litre", cmd: withInput(func(in *app.BottleInput) {
			in.Products = []app.ProductDoseInput{{ProductID: soapID, Dose: "8 ml/L"}}
		}), expectedErr: care.ErrInvalidAmount},
		{name: "no products", cmd: withInput(func(in *app.BottleInput) { in.Products = nil }), expectedErr: care.ErrInvalidProduct},
		{name: "invalid notes", cmd: withInput(func(in *app.BottleInput) { in.Notes = "\x00" }), expectedErr: care.ErrInvalidNotes},
		{name: "a hidden product", cmd: withInput(func(in *app.BottleInput) {
			in.Products = []app.ProductDoseInput{{ProductID: strangerProd, Dose: "8 ml"}}
		}), expectedErr: care.ErrInvalidProduct},
		{
			name: "a missing plan", cmd: app.SaveFeedingBottleCmd{PlanID: uuid.New(), BottleID: newBottle, OwnerID: careOwnerID, Input: validBottle},
			expectedErr: care.ErrPlanNotFound,
		},
		{name: "a failing write", cmd: cmd, errs: planErrs{write: errTest}, expectedErr: errTest},
		{name: "a new bottle", cmd: cmd, weeks: []int{4, 6, 7, 8}},
		{
			name: "the calcium bottle moved", weeks: []int{1, 5},
			cmd: app.SaveFeedingBottleCmd{PlanID: planID, BottleID: calciumBottle, OwnerID: careOwnerID, Input: app.BottleInput{
				Products: []app.ProductDoseInput{{ProductID: calciumID, Dose: "43 ml"}}, Weeks: "5 1",
			}},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newPlanDeps(&tt.errs)

			_, err := app.NewSaveFeedingBottle(deps.users, deps.products, deps.plans, tracer()).Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			c, ok := tt.cmd.(app.SaveFeedingBottleCmd)
			require.True(t, ok)
			b, found := (*deps.saved).Bottle(c.BottleID)
			require.True(t, found)
			require.Equal(t, tt.weeks, b.Weeks)
		})
	}
}

func TestChangeFeedingPlan_Handle(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, time.December, 7, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name        string
		cmd         cqs.Command
		errs        planErrs
		expectedErr error
		check       func(t *testing.T, p *care.FeedingPlan)
	}{
		{name: "an invalid command", cmd: app.DeleteFeedingPlanCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "a missing bottle", cmd: app.DeleteFeedingBottleCmd{PlanID: planID, BottleID: uuid.New(), OwnerID: careOwnerID, At: now}, expectedErr: care.ErrBottleNotFound},
		{
			name: "the calcium bottle deleted", cmd: app.DeleteFeedingBottleCmd{PlanID: planID, BottleID: calciumBottle, OwnerID: careOwnerID, At: now},
			check: func(t *testing.T, p *care.FeedingPlan) { t.Helper(); require.Len(t, p.Bottles(), 1) },
		},
		{
			name: "the first week skipped", cmd: app.SkipFeedingWeekCmd{PlanID: planID, OwnerID: careOwnerID, Year: 2027, Week: 1, Skip: true, At: now},
			check: func(t *testing.T, p *care.FeedingPlan) {
				t.Helper()
				current, _ := p.Current()
				require.Equal(t, 2, current.Week)
			},
		},
		{name: "a pending week restored", cmd: app.SkipFeedingWeekCmd{PlanID: planID, OwnerID: careOwnerID, Year: 2027, Week: 1, At: now}, expectedErr: care.ErrWeekNotPending},
		{
			name: "the current week postponed to tomorrow", cmd: app.PostponeFeedingWeekCmd{PlanID: planID, OwnerID: careOwnerID, Year: 2027, Week: 1, At: now},
			check: func(t *testing.T, p *care.FeedingPlan) {
				t.Helper()
				require.Equal(t, "2026-12-08", p.DueOn().String())
			},
		},
		{
			name: "the current week postponed to a date", cmd: app.PostponeFeedingWeekCmd{PlanID: planID, OwnerID: careOwnerID, Year: 2027, Week: 1, To: "2026-12-09", At: now},
			check: func(t *testing.T, p *care.FeedingPlan) {
				t.Helper()
				require.Equal(t, "2026-12-09", p.DueOn().String())
			},
		},
		{
			name: "an invalid postpone date", cmd: app.PostponeFeedingWeekCmd{PlanID: planID, OwnerID: careOwnerID, Year: 2027, Week: 1, To: "soon", At: now},
			expectedErr: care.ErrInvalidNextOn,
		},
		{
			name: "another week postponed", cmd: app.PostponeFeedingWeekCmd{PlanID: planID, OwnerID: careOwnerID, Year: 2027, Week: 2, At: now},
			expectedErr: care.ErrWeekNotPending,
		},
		{
			name: "the plan paused", cmd: app.PauseFeedingPlanCmd{PlanID: planID, OwnerID: careOwnerID, Paused: true, At: now},
			check: func(t *testing.T, p *care.FeedingPlan) {
				t.Helper()
				_, ok := p.Current()
				require.False(t, ok)
				require.True(t, p.Paused())
			},
		},
		{name: "a plan of another owner", cmd: app.SkipFeedingWeekCmd{PlanID: planID, OwnerID: uuid.New(), Year: 2027, Week: 1, Skip: true}, expectedErr: care.ErrPlanNotFound},
		{
			name: "a failing write", cmd: app.SkipFeedingWeekCmd{PlanID: planID, OwnerID: careOwnerID, Year: 2027, Week: 1, Skip: true, At: now},
			errs: planErrs{write: errTest}, expectedErr: errTest,
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newPlanDeps(&tt.errs)

			_, err := app.NewChangeFeedingPlan(deps.users, deps.plans, tracer()).Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			tt.check(t, *deps.saved)
		})
	}
}

func TestDoFeedingWeek_Handle(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, time.December, 7, 10, 0, 0, 0, time.UTC)
	cmd := app.DoFeedingWeekCmd{PlanID: planID, OwnerID: careOwnerID, Year: 2027, Week: 1, ApplicationID: uuid.New(), DoneOn: "2026-12-07", At: now}
	wrongTree := cmd
	wrongTree.TreeIDs = []uuid.UUID{soldJuniper}
	badDate := cmd
	badDate.DoneOn = "yesterday"
	today := cmd
	today.DoneOn = ""
	tests := []struct {
		name        string
		cmd         cqs.Command
		errs        planErrs
		expectedErr error
		doneOn      string
	}{
		{name: "an invalid command", cmd: app.DeleteFeedingPlanCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "a missing plan", cmd: app.DoFeedingWeekCmd{PlanID: uuid.New(), OwnerID: careOwnerID, Week: 1}, expectedErr: care.ErrPlanNotFound},
		{name: "a failing user lookup", cmd: cmd, errs: planErrs{careErrs: careErrs{user: errTest}}, expectedErr: errTest},
		{name: "an invalid date", cmd: badDate, expectedErr: care.ErrInvalidAppliedOn},
		{name: "a week without bottle", cmd: app.DoFeedingWeekCmd{PlanID: planID, OwnerID: careOwnerID, Year: 2027, Week: 4, At: now}, expectedErr: care.ErrWeekNotPending},
		{name: "a failing tree list", cmd: cmd, errs: planErrs{careErrs: careErrs{trees: errTest}}, expectedErr: errTest},
		{name: "no active trees", cmd: cmd, errs: planErrs{noTrees: true}, expectedErr: care.ErrNoTrees},
		{name: "a tree that is not active", cmd: wrongTree, expectedErr: care.ErrInvalidTrees},
		{name: "a failing write", cmd: cmd, errs: planErrs{write: errTest}, expectedErr: errTest},
		{name: "the first week done", cmd: cmd, doneOn: "2026-12-07"},
		{name: "the first week done today", cmd: today, doneOn: "2026-12-07"},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newPlanDeps(&tt.errs)

			_, err := app.NewDoFeedingWeek(deps.users, deps.trees, deps.plans, tracer()).Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			a := *deps.completed
			d := a.Details()
			require.Equal(t, tt.doneOn, d.AppliedOn.String())
			require.Equal(t, care.Bottle, d.Method)
			require.Equal(t, []uuid.UUID{bigJuniper, smallJuniper, balconyOlive}, a.TreeIDs())
			current, _ := (*deps.saved).Current()
			require.Equal(t, 2, current.Week)
		})
	}
}

func TestFeedingPlanQueries(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		query       cqs.Query
		errs        planErrs
		expectedErr error
		expected    int
	}{
		{name: "an invalid list query", query: app.FindFeedingPlanQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "a failing list", query: app.ListFeedingPlansQuery{OwnerID: careOwnerID}, errs: planErrs{list: errTest}, expectedErr: errTest},
		{name: "a failing name lookup", query: app.ListFeedingPlansQuery{OwnerID: careOwnerID}, errs: planErrs{careErrs: careErrs{species: errTest}}, expectedErr: errTest},
		{name: "every plan", query: app.ListFeedingPlansQuery{OwnerID: careOwnerID, Locale: "ca"}, expected: 1},
		{name: "plans due with calcium", query: app.ListFeedingPlansQuery{OwnerID: careOwnerID, ProductID: calciumID}, expected: 1},
		{name: "plans due with soap", query: app.ListFeedingPlansQuery{OwnerID: careOwnerID, ProductID: soapID}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the list is asked,
		then it returns the expected plans`, func(t *testing.T) {
			t.Parallel()
			deps := newPlanDeps(&tt.errs)

			result, err := app.NewListFeedingPlans(deps.species, deps.products, deps.trees, deps.plans, tracer()).Handle(t.Context(), tt.query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			views, ok := result.([]app.FeedingPlanView)
			require.True(t, ok)
			require.Len(t, views, tt.expected)
		})
	}
	t.Run(`Given a plan with calcium on weeks 1 and 3 and soap on week 2,
	when it is found,
	then the view lists its weeks, bottles and the first week on the agenda`, func(t *testing.T) {
		t.Parallel()
		deps := newPlanDeps(&planErrs{})
		find := app.NewFindFeedingPlan(deps.users, deps.species, deps.products, deps.trees, deps.plans, tracer())

		result, err := find.Handle(t.Context(), app.FindFeedingPlanQuery{ID: planID, OwnerID: careOwnerID, Locale: "ca"})

		require.NoError(t, err)
		v, ok := result.(app.FeedingPlanView)
		require.True(t, ok)
		require.Equal(t, 2027, v.Year)
		require.Equal(t, 2026, v.PrevYear)
		require.Equal(t, 2028, v.NextYear)
		require.Equal(t, 1, v.PrepDay)
		require.Equal(t, 3, v.TotalWeeks)
		require.Equal(t, "2026-12-28", v.Weeks[0].From)
		require.Equal(t, "2027-01-03", v.Weeks[0].To)
		require.Equal(t, "1, 3", v.Bottles[0].WeeksText)
		require.InDelta(t, 407, v.Bottles[0].Recipe.WaterMl, 1e-9)
		require.True(t, v.Weeks[0].Current)
		require.Equal(t, "Sabó potàssic", v.Weeks[1].Products.Names())
		require.NotNil(t, v.Agenda)
		require.Equal(t, app.UnitPlan, v.Agenda.Unit)
		require.Equal(t, &app.PlanRef{ID: planID, Name: "Adob", Year: 2027, Week: 1}, v.Agenda.Plan)
		require.Equal(t, []string{"2026-12-28", "2027-01-04", "2027-01-11", "2027-12-27"}, v.Agenda.Upcoming[:4])
		require.Equal(t, []app.NamedRef{
			{ID: bigJuniper, Name: "Savina gran"}, {ID: smallJuniper, Name: "Savina petita"}, {ID: balconyOlive, Name: "Ullastre del balcó"},
		}, v.Agenda.Trees)
		require.Len(t, v.Agenda.TreeGroups, 2)
		result, err = find.Handle(t.Context(), app.FindFeedingPlanQuery{ID: planID, OwnerID: careOwnerID, Year: 2026})
		require.NoError(t, err)
		v, ok = result.(app.FeedingPlanView)
		require.True(t, ok)
		require.Empty(t, v.Weeks)
		require.Zero(t, v.PrevYear)
		_, err = find.Handle(t.Context(), app.FindFeedingPlanQuery{ID: planID, OwnerID: careOwnerID, Year: 1990})
		require.ErrorIs(t, err, care.ErrInvalidWeek)
		paused := newPlanDeps(&planErrs{stored: fixtures.FeedingPlanBuilder{ID: &planID, OwnerID: &careOwnerID, Paused: new(true)}.Build()})
		result, err = app.NewFindFeedingPlan(paused.users, paused.species, paused.products, paused.trees, paused.plans, tracer()).
			Handle(t.Context(), app.FindFeedingPlanQuery{ID: planID, OwnerID: careOwnerID, At: time.Date(2028, time.March, 1, 9, 0, 0, 0, time.UTC)})
		require.NoError(t, err)
		v, ok = result.(app.FeedingPlanView)
		require.True(t, ok)
		require.Equal(t, 2028, v.Year)
		require.Nil(t, v.Agenda)
		_, err = app.NewFindFeedingPlan(paused.users, paused.species, paused.products, paused.trees, paused.plans, tracer()).
			Handle(t.Context(), app.FindFeedingPlanQuery{ID: planID, OwnerID: careOwnerID})
		require.NoError(t, err)
		_, err = find.Handle(t.Context(), app.FindFeedingPlanQuery{ID: planID, OwnerID: uuid.New()})
		require.ErrorIs(t, err, care.ErrPlanNotFound)
		_, err = find.Handle(t.Context(), app.ListFeedingPlansQuery{})
		require.IsType(t, cqs.InvalidQueryError{}, err)
		failing := newPlanDeps(&planErrs{careErrs: careErrs{species: errTest}})
		_, err = app.NewFindFeedingPlan(failing.users, failing.species, failing.products, failing.trees, failing.plans, tracer()).
			Handle(t.Context(), app.FindFeedingPlanQuery{ID: planID, OwnerID: careOwnerID})
		require.ErrorIs(t, err, errTest)
	})
}

func TestYearWeeks(t *testing.T) {
	t.Parallel()
	t.Run(`Given 2028, a year of 53 weeks,
	when its weeks are listed,
	then the first one starts on the Monday before the first of January and every week belongs to the month of its Sunday`, func(t *testing.T) {
		t.Parallel()

		weeks := app.YearWeeks(2028)

		require.Len(t, weeks, 53)
		require.Equal(t, app.CalendarWeekView{Week: 1, From: "2027-12-27", To: "2028-01-02", Month: 1}, weeks[0])
		require.Equal(t, app.CalendarWeekView{Week: 53, From: "2028-12-25", To: "2028-12-31", Month: 12}, weeks[52])
	})
}

func TestFormatWeeks(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		weeks    []int
		expected string
	}{
		"no weeks":         {expected: ""},
		"single weeks":     {weeks: []int{2, 5, 10}, expected: "2, 5, 10"},
		"two weeks in row": {weeks: []int{3, 4}, expected: "3, 4"},
		"a run of weeks":   {weeks: []int{1, 6, 7, 8, 9, 12}, expected: "1, 6-9, 12"},
	}
	for name, tt := range tests {
		t.Run(`Given `+name+`,
		when they are formatted,
		then they read back the same`, func(t *testing.T) {
			t.Parallel()

			text := app.FormatWeeks(tt.weeks)

			require.Equal(t, tt.expected, text)
			if len(tt.weeks) > 0 {
				parsed, err := app.ParseWeeks(text)
				require.NoError(t, err)
				require.Equal(t, tt.weeks, parsed)
			}
		})
	}
}
