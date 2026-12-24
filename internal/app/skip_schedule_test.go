package app_test

import (
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestSkipSchedule_Handle(t *testing.T) {
	t.Parallel()
	once := fixtures.ScheduleBuilder{ID: &scheduleID, OwnerID: &careOwnerID, Repeat: new(fixtures.MustRepeat("once", 0))}.Build()
	tests := []struct {
		name            string
		cmd             cqs.Command
		errs            scheduleErrs
		expectedErr     error
		expectedNextOn  string
		expectedDeleted bool
	}{
		{name: "another command", cmd: app.LogApplicationCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "an unknown schedule", cmd: app.SkipScheduleCmd{ID: uuid.New()}, expectedErr: care.ErrScheduleNotFound},
		{name: "a date already moved", cmd: app.SkipScheduleCmd{ID: scheduleID, ExpectedDueOn: "2026-11-14"}, expectedErr: care.ErrReminderOutdated},
		{
			name: "an unknown owner", cmd: app.SkipScheduleCmd{ID: scheduleID}, errs: scheduleErrs{careErrs: careErrs{user: user.ErrNotFound}},
			expectedErr: user.ErrNotFound,
		},
		{name: "a failing write", cmd: app.SkipScheduleCmd{ID: scheduleID}, errs: scheduleErrs{write: errTest}, expectedErr: errTest},
		{name: "a repeating schedule", cmd: app.SkipScheduleCmd{ID: scheduleID, ExpectedDueOn: "2026-11-28"}, expectedNextOn: "2026-12-12"},
		{name: "a schedule that does not repeat", cmd: app.SkipScheduleCmd{ID: scheduleID}, errs: scheduleErrs{stored: once}, expectedDeleted: true},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when it is skipped,
		then it moves to its next date, goes away or returns the error`, func(t *testing.T) {
			t.Parallel()
			cmd := tt.cmd
			if c, ok := cmd.(app.SkipScheduleCmd); ok {
				c.OwnerID, c.At = careOwnerID, now
				cmd = c
			}
			deps, schedules := newCareDeps(&tt.errs.careErrs), newScheduleRepo(&tt.errs)

			_, err := app.NewSkipSchedule(deps.users, schedules, tracer()).Handle(t.Context(), cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Empty(t, schedules.CompleteCalls())
			if tt.expectedDeleted {
				require.Len(t, schedules.DeleteCalls(), 1)
				require.Empty(t, schedules.UpdateCalls())
				return
			}
			require.Empty(t, schedules.DeleteCalls())
			require.Equal(t, tt.expectedNextOn, schedules.UpdateCalls()[0].S.DueOn().String())
		})
	}
}

func TestReplacedSchedules_Handle(t *testing.T) {
	t.Parallel()
	stored := storedSchedule()
	productID := stored.Plan().Products[0].ProductID
	valid := app.ReplacedSchedulesQuery{ProductID: productID, TreeIDs: []uuid.UUID{bigJuniper}, On: "2026-12-01"}
	with := func(change func(q *app.ReplacedSchedulesQuery)) app.ReplacedSchedulesQuery {
		q := valid
		change(&q)
		return q
	}
	tests := []struct {
		name         string
		query        cqs.Query
		errs         scheduleErrs
		expected     bool
		expectedLeft []app.NamedRef
		expectedErr  error
	}{
		{name: "another query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "an invalid date", query: with(func(q *app.ReplacedSchedulesQuery) { q.On = "soon" }), expectedErr: care.ErrInvalidAppliedOn},
		{name: "failing schedules", query: valid, errs: scheduleErrs{list: errTest}, expectedErr: errTest},
		{name: "failing trees", query: valid, errs: scheduleErrs{careErrs: careErrs{trees: errTest}}, expectedErr: errTest},
		{name: "another product", query: with(func(q *app.ReplacedSchedulesQuery) { q.ProductID = uuid.New() })},
		{name: "a date more than a week away", query: with(func(q *app.ReplacedSchedulesQuery) { q.On = "2026-12-06" })},
		{name: "none of its trees", query: with(func(q *app.ReplacedSchedulesQuery) { q.TreeIDs = []uuid.UUID{uuid.New()} })},
		{name: "one of its trees", query: valid, expected: true, expectedLeft: []app.NamedRef{{ID: smallJuniper, Name: "Savina petita"}}},
	}
	for _, tt := range tests {
		t.Run(`Given an application instead of a scheduled product with `+tt.name+`,
		when the replaced schedules are asked for,
		then it returns the ones near that share trees, with the trees left, or the error`, func(t *testing.T) {
			t.Parallel()
			query := tt.query
			if q, ok := query.(app.ReplacedSchedulesQuery); ok {
				q.OwnerID, q.Locale = careOwnerID, "ca"
				query = q
			}
			deps := newCareDeps(&tt.errs.careErrs)

			got, err := app.NewReplacedSchedules(deps.species, deps.products, deps.trees, newScheduleRepo(&tt.errs), tracer()).Handle(t.Context(), query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			views, ok := got.([]app.ReplacedScheduleView)
			require.True(t, ok)
			if !tt.expected {
				require.Empty(t, views)
				return
			}
			require.Len(t, views, 1)
			require.Equal(t, scheduleID, views[0].ID)
			require.Equal(t, "2026-11-28", views[0].DueOn)
			require.Subset(t, views[0].Left, tt.expectedLeft)
			require.NotContains(t, views[0].Left, app.NamedRef{ID: bigJuniper, Name: "Savina gran"})
			require.Len(t, views[0].Trees, len(views[0].Left)+1)
		})
	}
}

func TestLogApplication_Skips(t *testing.T) {
	t.Parallel()
	replaced := storedSchedule().Plan().Products[0].ProductID
	all := []uuid.UUID{bigJuniper, smallJuniper, balconyOlive}
	tests := []struct {
		name        string
		trees       []uuid.UUID
		skips       []uuid.UUID
		replaces    uuid.UUID
		errs        scheduleErrs
		expected    int
		expectedErr error
	}{
		{name: "every tree", trees: all, skips: []uuid.UUID{scheduleID, scheduleID}, replaces: replaced, expected: 1},
		{name: "every tree and no skip", trees: all, replaces: replaced},
		{name: "only some trees", trees: all[:1], skips: []uuid.UUID{scheduleID}, replaces: replaced, expectedErr: care.ErrCannotSkip},
		{name: "another product", trees: all, skips: []uuid.UUID{scheduleID}, replaces: uuid.New(), expectedErr: care.ErrCannotSkip},
		{name: "a schedule that is gone", trees: all, skips: []uuid.UUID{uuid.New()}, replaces: replaced, expectedErr: care.ErrCannotSkip},
		{name: "a failing search", trees: all, skips: []uuid.UUID{scheduleID}, replaces: replaced, errs: scheduleErrs{find: errTest}, expectedErr: errTest},
	}
	for _, tt := range tests {
		t.Run(`Given an application instead of a scheduled one for `+tt.name+`,
		when it is logged,
		then the scheduled one is skipped with it only when nothing is left to treat`, func(t *testing.T) {
			t.Parallel()
			deps := newCareDeps(&careErrs{})

			handler := app.NewLogApplication(deps.users, deps.products, deps.trees, deps.applications, newScheduleRepo(&tt.errs), tracer())

			_, err := handler.Handle(t.Context(), app.LogApplicationCmd{
				ID: uuid.New(), OwnerID: careOwnerID, Input: validCare, TreeIDs: tt.trees, SkipIDs: tt.skips, ReplacesID: tt.replaces, At: now,
			})

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				require.Empty(t, deps.applications.AddCalls())
				return
			}
			require.NoError(t, err)
			skipped := deps.applications.AddCalls()[0].Skipped
			require.Len(t, skipped, tt.expected)
			if tt.expected > 0 {
				require.False(t, skipped[0].Finished)
				require.Equal(t, "2026-12-12", skipped[0].Schedule.DueOn().String())
			}
		})
	}
}
