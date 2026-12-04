package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var quietPlanID = uuid.MustParse("a1a1a1a1-0000-4000-8000-000000000004")

func remindedPlan() *work.Planned {
	p := fixtures.PlannedWorkBuilder{ID: &plannedID, OwnerID: &careOwnerID, TreeID: &bigJuniper, DueOn: new("2026-11-28")}.Build()
	p.MarkReminded(time.Date(2026, time.November, 28, 8, 0, 0, 0, time.UTC))
	return p
}

func reminderPlans(candidatesErr error) *PlannedWorkRepositoryMock {
	return &PlannedWorkRepositoryMock{
		FindReminderCandidatesFunc: func(context.Context, time.Time) ([]*work.Planned, error) {
			if candidatesErr != nil {
				return nil, candidatesErr
			}
			return []*work.Planned{
				fixtures.PlannedWorkBuilder{ID: &plannedID, OwnerID: &careOwnerID, TreeID: &bigJuniper, DueOn: new("2026-11-28")}.Build(),
				fixtures.PlannedWorkBuilder{ID: &quietPlanID, OwnerID: &quietOwner, TreeID: &bigJuniper, DueOn: new("2026-11-28")}.Build(),
				fixtures.PlannedWorkBuilder{ID: new(uuid.New()), OwnerID: &careOwnerID, TreeID: &bigJuniper, DueOn: new("2026-11-28")}.Build(),
			}, nil
		},
	}
}

func TestFindDueWorkReminders_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		query         cqs.Query
		candidatesErr error
		userErr       error
		expectedErr   error
		expectedCount int
	}{
		{name: "an invalid query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "a failing lookup", query: app.FindDueWorkRemindersQuery{Now: reminderNow}, candidatesErr: errTest, expectedErr: errTest},
		{name: "an unknown owner", query: app.FindDueWorkRemindersQuery{Now: reminderNow}, userErr: user.ErrNotFound, expectedErr: user.ErrNotFound},
		{name: "before the reminder time", query: app.FindDueWorkRemindersQuery{Now: reminderNow.Add(-time.Hour)}},
		{name: "two due plans and one of an owner without reminders", query: app.FindDueWorkRemindersQuery{Now: reminderNow}, expectedCount: 2},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			result, err := app.NewFindDueWorkReminders(reminderUsers(tt.userErr), reminderPlans(tt.candidatesErr), tracer()).Handle(t.Context(), tt.query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			ids, ok := result.([]uuid.UUID)
			require.True(t, ok)
			require.Len(t, ids, tt.expectedCount)
			if tt.expectedCount > 0 {
				require.Equal(t, plannedID, ids[0])
				require.NotContains(t, ids, quietPlanID)
			}
		})
	}
}

func TestSendWorkReminder_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name             string
		cmd              cqs.Command
		errs             workErrs
		stored           *work.Planned
		expectedErr      error
		expectedEvent    bool
		expectedRepeated bool
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{
			name: "an unknown plan", cmd: app.SendWorkReminderCmd{PlannedWorkID: plannedID, Now: reminderNow},
			errs: workErrs{find: work.ErrPlannedNotFound}, expectedErr: work.ErrPlannedNotFound,
		},
		{
			name: "an unknown owner", cmd: app.SendWorkReminderCmd{PlannedWorkID: plannedID, Now: reminderNow},
			errs: workErrs{user: user.ErrNotFound}, expectedErr: user.ErrNotFound,
		},
		{name: "a plan not due yet", cmd: app.SendWorkReminderCmd{PlannedWorkID: plannedID, Now: reminderNow.Add(-time.Hour)}},
		{
			name: "a failing name lookup", cmd: app.SendWorkReminderCmd{PlannedWorkID: plannedID, Now: reminderNow},
			errs: workErrs{trees: errTest}, expectedErr: errTest,
		},
		{name: "a due plan", cmd: app.SendWorkReminderCmd{PlannedWorkID: plannedID, Now: reminderNow}, expectedEvent: true},
		{
			name: "a plan reminded the day before", cmd: app.SendWorkReminderCmd{PlannedWorkID: plannedID, Now: reminderNow.AddDate(0, 0, 1)},
			stored: remindedPlan(), expectedEvent: true, expectedRepeated: true,
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newWorkDeps(&tt.errs)
			if tt.stored != nil {
				deps.planned.FindByIDFunc = func(context.Context, uuid.UUID) (*work.Planned, error) { return tt.stored, nil }
			}
			h := app.NewSendWorkReminder(reminderUsers(tt.errs.user), deps.trees, deps.planned, tracer())

			events, err := h.Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			if !tt.expectedEvent {
				require.Empty(t, events)
				return
			}
			require.Len(t, events, 1)
			due, ok := events[0].(app.WorkReminderDue)
			require.True(t, ok)
			require.Equal(t, app.WorkReminderDueEventName, due.EventName())
			require.Equal(t, plannedID.String(), due.AggregateRootID())
			require.Equal(t, careOwnerID, due.OwnerID)
			require.Equal(t, "bonsai-pau", due.Topic)
			require.Equal(t, "ca", due.Locale)
			require.Equal(t, tt.expectedRepeated, due.Repeated)
			require.Equal(t, "transplant", due.Work.Kind)
			require.Equal(t, "2026-11-28", due.Work.On)
			require.Equal(t, []app.NamedRef{{ID: bigJuniper, Name: "Savina gran"}}, due.Work.Trees)
			require.Equal(t, "09:00", due.Slot.Format("15:04"))
		})
	}
}

func TestMarkWorkReminderSent_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		cmd         cqs.Command
		markErr     error
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{
			name: "a deleted plan", cmd: app.MarkWorkReminderSentCmd{PlannedWorkID: plannedID, At: now},
			markErr: work.ErrPlannedNotFound, expectedErr: work.ErrPlannedNotFound,
		},
		{name: "a plan", cmd: app.MarkWorkReminderSentCmd{PlannedWorkID: plannedID, At: now}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			planned := &PlannedWorkRepositoryMock{MarkRemindedFunc: func(context.Context, uuid.UUID, time.Time) error { return tt.markErr }}

			_, err := app.NewMarkWorkReminderSent(planned, tracer()).Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			call := planned.MarkRemindedCalls()[0]
			require.Equal(t, plannedID, call.ID)
			require.Equal(t, now, call.At)
		})
	}
}
