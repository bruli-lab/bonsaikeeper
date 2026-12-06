package app_test

import (
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestAgendaCalendar_Handle(t *testing.T) {
	t.Parallel()
	month := app.AgendaCalendarQuery{From: "2026-11-15", To: "2026-12-20"}
	withProduct := month
	withProduct.ProductID = calciumID
	lateStart := month
	lateStart.From = "2026-11-25"
	forOlive := month
	forOlive.TreeID = balconyOlive
	forJuniper := month
	forJuniper.TreeID = bigJuniper
	forSold := month
	forSold.TreeID = soldJuniper
	forMissing := month
	forMissing.TreeID = uuid.New()
	tests := []struct {
		name            string
		query           cqs.Query
		errs            scheduleErrs
		workErrs        workErrs
		planErr         error
		expectedErr     error
		expectedEntries []string
	}{
		{name: "an invalid query", query: app.FindApplicationQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "an invalid start", query: app.AgendaCalendarQuery{From: "2026-13-01", To: "2026-12-20"}, expectedErr: app.ErrInvalidCalendarRange},
		{name: "an invalid end", query: app.AgendaCalendarQuery{From: "2026-11-15", To: "soon"}, expectedErr: app.ErrInvalidCalendarRange},
		{name: "an end before the start", query: app.AgendaCalendarQuery{From: "2026-11-15", To: "2026-11-14"}, expectedErr: app.ErrInvalidCalendarRange},
		{name: "a range too long", query: app.AgendaCalendarQuery{From: "2026-11-15", To: "2027-01-17"}, expectedErr: app.ErrInvalidCalendarRange},
		{name: "a failing schedule list", query: month, errs: scheduleErrs{list: errTest}, expectedErr: errTest},
		{name: "a failing application list", query: month, errs: scheduleErrs{careErrs: careErrs{list: errTest}}, expectedErr: errTest},
		{name: "a failing name lookup", query: month, errs: scheduleErrs{careErrs: careErrs{species: errTest}}, expectedErr: errTest},
		{name: "a failing work list", query: month, workErrs: workErrs{list: errTest}, expectedErr: errTest},
		{name: "a failing plan list", query: month, planErr: errTest, expectedErr: errTest},
		{name: "a failing tree list for the works", query: month, workErrs: workErrs{trees: errTest}, expectedErr: errTest},
		{name: "a failing tree lookup", query: forOlive, workErrs: workErrs{trees: errTest}, expectedErr: errTest},
		{name: "a missing tree", query: forMissing, expectedErr: tree.ErrNotFound},
		{
			name: "a tree filter for the olive", query: forOlive,
			expectedEntries: []string{
				"2026-11-25 done memo Look at the roots Ullastre del balcó", "2026-11-28 planned Calci", "2026-11-28 planned transplant Ullastre del balcó",
				"2026-11-30 done Sabó potàssic + Calci", "2026-12-01 planned memo Look at the roots Ullastre del balcó", "2026-12-02 planned Sabó potàssic",
				"2026-12-04 planned Sabó potàssic", "2026-12-07 planned Calci", "2026-12-12 planned Calci", "2026-12-14 planned Sabó potàssic",
				"2026-12-18 planned Sabó potàssic",
			},
		},
		{
			name: "a tree filter for the big juniper", query: forJuniper,
			expectedEntries: []string{
				"2026-11-20 done Calci", "2026-11-28 planned Calci", "2026-11-30 done Sabó potàssic + Calci", "2026-11-30 done maintenance_pruning Savina gran",
				"2026-12-07 planned Calci", "2026-12-12 planned Calci", "2026-12-14 planned Sabó potàssic",
			},
		},
		{name: "a tree filter for a sold tree", query: forSold, expectedEntries: []string{}},
		{
			name: "applications and schedules in the range", query: month,
			expectedEntries: []string{
				"2026-11-20 done Calci", "2026-11-25 done memo Look at the roots Ullastre del balcó", "2026-11-28 planned Calci",
				"2026-11-28 planned transplant Ullastre del balcó", "2026-11-30 done Sabó potàssic + Calci", "2026-11-30 done maintenance_pruning Savina gran",
				"2026-12-01 planned memo Look at the roots Ullastre del balcó", "2026-12-02 planned Sabó potàssic",
				"2026-12-04 planned Sabó potàssic", "2026-12-07 planned Calci", "2026-12-12 planned Calci", "2026-12-14 planned Sabó potàssic",
				"2026-12-18 planned Sabó potàssic",
			},
		},
		{
			name: "a product filter", query: withProduct,
			expectedEntries: []string{
				"2026-11-20 done Calci", "2026-11-28 planned Calci", "2026-11-30 done Sabó potàssic + Calci", "2026-12-07 planned Calci", "2026-12-12 planned Calci",
			},
		},
		{
			name: "a range that starts after the first application", query: lateStart,
			expectedEntries: []string{
				"2026-11-25 done memo Look at the roots Ullastre del balcó", "2026-11-28 planned Calci", "2026-11-28 planned transplant Ullastre del balcó",
				"2026-11-30 done Sabó potàssic + Calci", "2026-11-30 done maintenance_pruning Savina gran",
				"2026-12-01 planned memo Look at the roots Ullastre del balcó", "2026-12-02 planned Sabó potàssic", "2026-12-04 planned Sabó potàssic",
				"2026-12-07 planned Calci", "2026-12-12 planned Calci", "2026-12-14 planned Sabó potàssic", "2026-12-18 planned Sabó potàssic",
			},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			query := tt.query
			if q, ok := query.(app.AgendaCalendarQuery); ok {
				q.OwnerID, q.Locale = careOwnerID, "ca"
				query = q
			}
			deps := newCareDeps(&tt.errs.careErrs)
			works := newWorkDeps(&tt.workErrs)
			memos := newMemoDeps(&memoErrs{list: tt.workErrs.list})

			result, err := app.NewAgendaCalendar(
				deps.species, deps.products, works.trees, deps.applications, newScheduleRepo(&tt.errs), works.works, works.planned, memos.memos, memos.done,
				newPlanDeps(&planErrs{list: tt.planErr, stored: calendarPlan()}).plans, tracer(),
			).Handle(t.Context(), query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			entries, ok := result.([]app.CalendarEntry)
			require.True(t, ok)
			got := make([]string, 0, len(entries))
			for _, e := range entries {
				kind := "done"
				if e.Planned {
					kind = "planned"
				}
				if e.MemoID != uuid.Nil {
					got = append(got, e.On+" "+kind+" memo "+e.MemoTitle+" "+e.Tree.Name)
					continue
				}
				if e.WorkKind != "" {
					require.NotEqual(t, uuid.Nil, e.WorkID)
					got = append(got, e.On+" "+kind+" "+e.WorkKind+" "+e.Tree.Name)
					continue
				}
				if e.Planned {
					require.True(t, e.ScheduleID != uuid.Nil || e.PlanID != uuid.Nil)
				} else {
					require.NotEqual(t, uuid.Nil, e.ApplicationID)
				}
				require.NotEmpty(t, e.Species)
				got = append(got, e.On+" "+kind+" "+e.Products.Names())
			}
			require.Equal(t, tt.expectedEntries, got)
		})
	}
}

func calendarPlan() *care.FeedingPlan {
	return fixtures.FeedingPlanBuilder{
		ID: &planID, OwnerID: &careOwnerID, StartOn: new("2026-12-07"),
		Bottles: new([]care.FeedingBottle{
			{ID: calciumBottle, Products: []care.ProductDose{fixtures.ProductDose(calciumID, "43 ml")}, Weeks: []int{50}},
			{ID: soapBottle, Products: []care.ProductDose{fixtures.ProductDose(soapID, "8 ml")}, Weeks: []int{51}},
		}),
	}.Build()
}
