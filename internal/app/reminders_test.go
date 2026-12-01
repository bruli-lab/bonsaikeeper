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
	reminderNow = time.Date(2026, time.November, 28, 8, 30, 0, 0, time.UTC)
	quietOwner  = uuid.MustParse("6f1c2d3e-0000-4000-8000-000000000009")
)

func reminderUsers(findErr error) *UserRepositoryMock {
	return &UserRepositoryMock{FindByIDFunc: func(_ context.Context, id uuid.UUID) (*user.User, error) {
		if findErr != nil {
			return nil, findErr
		}
		reminders := fixtures.MustReminders("bonsai-pau", "09:00", "ca")
		if id == quietOwner {
			reminders = user.DefaultReminders()
		}
		return fixtures.UserBuilder{ID: &id, Reminders: &reminders}.Build(), nil
	}}
}

func TestUpdateReminders_Handle(t *testing.T) {
	t.Parallel()
	valid := app.UpdateRemindersCmd{UserID: uuid.New(), Topic: " bonsai-pau ", ReminderAt: "08:15", Locale: "en", At: now}
	tests := []struct {
		name        string
		cmd         cqs.Command
		findErr     error
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "an invalid time", cmd: app.UpdateRemindersCmd{Topic: "bonsai", ReminderAt: "8h"}, expectedErr: user.ErrInvalidReminderTime},
		{name: "an invalid topic", cmd: app.UpdateRemindersCmd{Topic: "bonsai pau", ReminderAt: "09:00"}, expectedErr: user.ErrInvalidTopic},
		{name: "an unknown user", cmd: valid, findErr: user.ErrNotFound, expectedErr: user.ErrNotFound},
		{name: "valid reminders", cmd: valid},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			u := fixtures.UserBuilder{}.Build()
			users := &UserRepositoryMock{
				FindByIDFunc: func(context.Context, uuid.UUID) (*user.User, error) { return u, tt.findErr },
				UpdateFunc:   func(context.Context, *user.User) error { return nil },
			}

			_, err := app.NewUpdateReminders(users, tracer()).Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				require.Empty(t, users.UpdateCalls())
				return
			}
			require.NoError(t, err)
			updated := users.UpdateCalls()[0].U.Reminders()
			require.Equal(t, "bonsai-pau", updated.Topic())
			require.Equal(t, "08:15", updated.At().String())
			require.Equal(t, "en", updated.Locale())
		})
	}
}

func reminderSchedules(candidatesErr error) *ScheduleRepositoryMock {
	repo := newScheduleRepo(&scheduleErrs{})
	repo.FindReminderCandidatesFunc = func(context.Context, time.Time) ([]*care.Schedule, error) {
		if candidatesErr != nil {
			return nil, candidatesErr
		}
		reminded := storedSchedule()
		reminded.MarkReminded(time.Date(2026, time.November, 28, 8, 0, 0, 0, time.UTC))
		return []*care.Schedule{
			storedSchedule(),
			fixtures.ScheduleBuilder{ID: &otherSchedule, OwnerID: &quietOwner, NextOn: new("2026-11-28")}.Build(),
			reminded,
		}, nil
	}
	repo.MarkRemindedFunc = func(context.Context, uuid.UUID, time.Time) error { return nil }
	return repo
}

func TestFindDueReminders_Handle(t *testing.T) {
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
		{name: "a failing lookup", query: app.FindDueRemindersQuery{Now: reminderNow}, candidatesErr: errTest, expectedErr: errTest},
		{name: "an unknown owner", query: app.FindDueRemindersQuery{Now: reminderNow}, userErr: user.ErrNotFound, expectedErr: user.ErrNotFound},
		{name: "before the reminder time", query: app.FindDueRemindersQuery{Now: reminderNow.Add(-time.Hour)}, expected: []uuid.UUID{}},
		{
			name: "a due schedule, a schedule of an owner without reminders and an already reminded one", query: app.FindDueRemindersQuery{Now: reminderNow},
			expected: []uuid.UUID{scheduleID},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			result, err := app.NewFindDueReminders(reminderUsers(tt.userErr), reminderSchedules(tt.candidatesErr), tracer()).Handle(t.Context(), tt.query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expected, result)
		})
	}
}

func TestSendReminder_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name             string
		cmd              cqs.Command
		errs             scheduleErrs
		expectedErr      error
		expectedEvent    bool
		expectedRepeated bool
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "an unknown schedule", cmd: app.SendReminderCmd{ScheduleID: uuid.New(), Now: reminderNow}, expectedErr: care.ErrScheduleNotFound},
		{
			name: "an unknown owner", cmd: app.SendReminderCmd{ScheduleID: scheduleID, Now: reminderNow},
			errs: scheduleErrs{careErrs: careErrs{user: user.ErrNotFound}}, expectedErr: user.ErrNotFound,
		},
		{name: "a schedule not due yet", cmd: app.SendReminderCmd{ScheduleID: scheduleID, Now: reminderNow.Add(-time.Hour)}},
		{
			name: "a failing name lookup", cmd: app.SendReminderCmd{ScheduleID: scheduleID, Now: reminderNow},
			errs: scheduleErrs{careErrs: careErrs{trees: errTest}}, expectedErr: errTest,
		},
		{name: "a due schedule", cmd: app.SendReminderCmd{ScheduleID: scheduleID, Now: reminderNow}, expectedEvent: true},
		{
			name: "a schedule reminded the day before", cmd: app.SendReminderCmd{ScheduleID: scheduleID, Now: reminderNow.AddDate(0, 0, 1)},
			errs: scheduleErrs{stored: func() *care.Schedule {
				s := storedSchedule()
				s.MarkReminded(time.Date(2026, time.November, 28, 8, 0, 0, 0, time.UTC))
				return s
			}()},
			expectedEvent: true, expectedRepeated: true,
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newCareDeps(&tt.errs.careErrs)
			users := reminderUsers(tt.errs.user)
			h := app.NewSendReminder(users, deps.species, deps.products, deps.trees, newScheduleRepo(&tt.errs), tracer())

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
			due, ok := events[0].(app.ReminderDue)
			require.True(t, ok)
			require.Equal(t, app.ReminderDueEventName, due.EventName())
			require.Equal(t, scheduleID.String(), due.AggregateRootID())
			require.Equal(t, "bonsai-pau", due.Topic)
			require.Equal(t, "ca", due.Locale)
			require.Equal(t, tt.expectedRepeated, due.Repeated)
			require.Equal(t, "Calci", due.Schedule.Products.Names())
			require.Equal(t, "2026-11-28", due.Schedule.DueOn)
			require.Equal(t, "09:00", due.Slot.Format("15:04"))
		})
	}
}

func TestMarkReminderSent_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		cmd         cqs.Command
		markErr     error
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "a deleted schedule", cmd: app.MarkReminderSentCmd{ScheduleID: scheduleID, At: now}, markErr: care.ErrScheduleNotFound, expectedErr: care.ErrScheduleNotFound},
		{name: "a schedule", cmd: app.MarkReminderSentCmd{ScheduleID: scheduleID, At: now}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			schedules := &ScheduleRepositoryMock{MarkRemindedFunc: func(context.Context, uuid.UUID, time.Time) error { return tt.markErr }}

			_, err := app.NewMarkReminderSent(schedules, tracer()).Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			call := schedules.MarkRemindedCalls()[0]
			require.Equal(t, scheduleID, call.ID)
			require.Equal(t, now, call.At)
		})
	}
}
