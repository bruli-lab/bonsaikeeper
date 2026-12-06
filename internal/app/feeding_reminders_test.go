package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	planReminderNow = time.Date(2026, time.December, 28, 8, 30, 0, 0, time.UTC)
	otherPlanID     = uuid.MustParse("b0b0b0b0-0000-4000-8000-000000000009")
)

func remindedFeedingPlan() *care.FeedingPlan {
	p := storedPlan()
	p.MarkReminded(time.Date(2026, time.December, 28, 8, 0, 0, 0, time.UTC))
	return p
}

func TestFindDueFeedingReminders_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		query         cqs.Query
		candidatesErr error
		userErr       error
		expectedErr   error
		expected      []uuid.UUID
	}{
		{name: "an invalid query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "a failing lookup", query: app.FindDueFeedingRemindersQuery{Now: planReminderNow}, candidatesErr: errTest, expectedErr: errTest},
		{name: "an unknown owner", query: app.FindDueFeedingRemindersQuery{Now: planReminderNow}, userErr: user.ErrNotFound, expectedErr: user.ErrNotFound},
		{name: "before the reminder time", query: app.FindDueFeedingRemindersQuery{Now: planReminderNow.Add(-time.Hour)}, expected: []uuid.UUID{}},
		{
			name:  "a due plan, a plan of an owner without reminders and an already reminded one",
			query: app.FindDueFeedingRemindersQuery{Now: planReminderNow}, expected: []uuid.UUID{planID},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			plans := &FeedingPlanRepositoryMock{FindReminderCandidatesFunc: func(context.Context) ([]*care.FeedingPlan, error) {
				if tt.candidatesErr != nil {
					return nil, tt.candidatesErr
				}
				quiet := fixtures.FeedingPlanBuilder{ID: &otherPlanID, OwnerID: &quietOwner, StartOn: new("2026-12-07")}.Build()
				return []*care.FeedingPlan{storedPlan(), quiet, remindedFeedingPlan()}, nil
			}}

			result, err := app.NewFindDueFeedingReminders(reminderUsers(tt.userErr), plans, tracer()).Handle(t.Context(), tt.query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expected, result)
		})
	}
}

func TestSendFeedingReminder_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		cmd           cqs.Command
		errs          planErrs
		expectedErr   error
		expectedEvent bool
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "an unknown plan", cmd: app.SendFeedingReminderCmd{PlanID: uuid.New(), Now: planReminderNow}, expectedErr: care.ErrPlanNotFound},
		{
			name: "an unknown owner", cmd: app.SendFeedingReminderCmd{PlanID: planID, Now: planReminderNow},
			errs: planErrs{careErrs: careErrs{user: user.ErrNotFound}}, expectedErr: user.ErrNotFound,
		},
		{name: "a plan not due yet", cmd: app.SendFeedingReminderCmd{PlanID: planID, Now: planReminderNow.Add(-time.Hour)}},
		{name: "a plan already reminded", cmd: app.SendFeedingReminderCmd{PlanID: planID, Now: planReminderNow}, errs: planErrs{stored: remindedFeedingPlan()}},
		{
			name: "a failing name lookup", cmd: app.SendFeedingReminderCmd{PlanID: planID, Now: planReminderNow},
			errs: planErrs{careErrs: careErrs{trees: errTest}}, expectedErr: errTest,
		},
		{name: "a due plan", cmd: app.SendFeedingReminderCmd{PlanID: planID, Now: planReminderNow}, expectedEvent: true},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newPlanDeps(&tt.errs)
			h := app.NewSendFeedingReminder(reminderUsers(tt.errs.user), deps.species, deps.products, deps.trees, deps.plans, tracer())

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
			due, ok := events[0].(app.FeedingReminderDue)
			require.True(t, ok)
			require.Equal(t, app.FeedingReminderDueEventName, due.EventName())
			require.Equal(t, planID.String(), due.AggregateRootID())
			require.Equal(t, "bonsai-pau", due.Topic)
			require.Equal(t, "ca", due.Locale)
			require.Equal(t, "09:00", due.Slot.Format("15:04"))
			require.Equal(t, &app.PlanRef{ID: planID, Name: "Adob", Year: 2027, Week: 1}, due.Plan.Plan)
			require.Equal(t, "Calci", due.Plan.Products.Names())
			require.Equal(t, "2026-12-28", due.Plan.DueOn)
			require.Len(t, due.Plan.Trees, 3)
		})
	}
}

func TestMarkFeedingReminderSent_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		cmd         cqs.Command
		markErr     error
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "a deleted plan", cmd: app.MarkFeedingReminderSentCmd{PlanID: planID, At: now}, markErr: care.ErrPlanNotFound, expectedErr: care.ErrPlanNotFound},
		{name: "a plan", cmd: app.MarkFeedingReminderSentCmd{PlanID: planID, At: now}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			plans := &FeedingPlanRepositoryMock{MarkRemindedFunc: func(context.Context, uuid.UUID, time.Time) error { return tt.markErr }}

			_, err := app.NewMarkFeedingReminderSent(plans, tracer()).Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			call := plans.MarkRemindedCalls()[0]
			require.Equal(t, planID, call.ID)
			require.Equal(t, now, call.At)
		})
	}
}
