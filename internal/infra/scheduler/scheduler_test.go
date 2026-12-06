package scheduler_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/scheduler"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func requireTickErr(t *testing.T, err, errTest error, typed, expected bool) {
	t.Helper()
	switch {
	case typed:
		var unexpected scheduler.UnexpectedResultError
		require.ErrorAs(t, err, &unexpected)
	case expected:
		require.ErrorIs(t, err, errTest)
	default:
		require.NoError(t, err)
	}
}

func TestScheduler_Tick(t *testing.T) {
	t.Parallel()
	errTest := errors.New("test error")
	now := time.Date(2026, time.December, 5, 9, 0, 0, 0, time.UTC)
	a, b := uuid.MustParse("a0000000-0000-4000-8000-000000000001"), uuid.MustParse("b0000000-0000-4000-8000-000000000002")
	w := uuid.MustParse("c0000000-0000-4000-8000-000000000003")
	m := uuid.MustParse("d0000000-0000-4000-8000-000000000004")
	f := uuid.MustParse("e0000000-0000-4000-8000-000000000005")
	reminder := []event.Event{app.ReminderDue{}}
	tests := []struct {
		name              string
		result            any
		workResult        any
		memoResult        []uuid.UUID
		planResult        []uuid.UUID
		queryErr          error
		workQueryErr      error
		sendResults       map[uuid.UUID][]event.Event
		sendErrs          map[uuid.UUID]error
		markErr           error
		expectedErr       bool
		expectedTypedErr  bool
		expectedSends     []uuid.UUID
		expectedMarks     []uuid.UUID
		expectedWorkSends []uuid.UUID
		expectedWorkMarks []uuid.UUID
		expectedMemos     []uuid.UUID
		expectedPlans     []uuid.UUID
	}{
		{
			name:     "and the schedule query fails, then it returns that error and still reminds the planned works",
			queryErr: errTest, workResult: []uuid.UUID{w}, sendResults: map[uuid.UUID][]event.Event{w: reminder},
			expectedErr: true, expectedWorkSends: []uuid.UUID{w}, expectedWorkMarks: []uuid.UUID{w},
		},
		{
			name:   "and the work query fails, then it returns that error and still reminds the schedules",
			result: []uuid.UUID{a}, workQueryErr: errTest, sendResults: map[uuid.UUID][]event.Event{a: reminder},
			expectedErr: true, expectedSends: []uuid.UUID{a}, expectedMarks: []uuid.UUID{a},
		},
		{
			name:   "and a query returns an unexpected result, then it returns an unexpected result error",
			result: 42, workResult: []uuid.UUID{}, expectedTypedErr: true,
		},
		{name: "with no due reminders, then it sends nothing", result: []uuid.UUID{}, workResult: []uuid.UUID{}},
		{
			name:   "with due reminders, then it sends every reminder and marks only the ones that produced a reminder",
			result: []uuid.UUID{a, b}, workResult: []uuid.UUID{w}, memoResult: []uuid.UUID{m}, planResult: []uuid.UUID{f},
			sendResults:   map[uuid.UUID][]event.Event{a: reminder, w: reminder, m: reminder, f: reminder},
			expectedSends: []uuid.UUID{a, b}, expectedMarks: []uuid.UUID{a}, expectedWorkSends: []uuid.UUID{w}, expectedWorkMarks: []uuid.UUID{w},
			expectedMemos: []uuid.UUID{m}, expectedPlans: []uuid.UUID{f},
		},
		{
			name:   "with a reminder that fails to publish, then it does not mark it but keeps sending the others",
			result: []uuid.UUID{a, b}, workResult: []uuid.UUID{}, sendResults: map[uuid.UUID][]event.Event{b: reminder}, sendErrs: map[uuid.UUID]error{a: errTest},
			expectedErr: true, expectedSends: []uuid.UUID{a, b}, expectedMarks: []uuid.UUID{b},
		},
		{
			name:   "with a reminder that fails to be marked, then it returns an error",
			result: []uuid.UUID{a}, workResult: []uuid.UUID{w}, sendResults: map[uuid.UUID][]event.Event{a: reminder, w: reminder}, markErr: errTest,
			expectedErr: true, expectedSends: []uuid.UUID{a}, expectedMarks: []uuid.UUID{a}, expectedWorkSends: []uuid.UUID{w}, expectedWorkMarks: []uuid.UUID{w},
		},
	}
	for _, tt := range tests {
		t.Run(`Given a Scheduler,
		when Tick method is called `+tt.name, func(t *testing.T) {
			t.Parallel()
			queries := &cqs.QueryHandlerMock{
				HandleFunc: func(_ context.Context, query cqs.Query) (any, error) {
					switch query {
					case app.FindDueRemindersQuery{Now: now}:
						return tt.result, tt.queryErr
					case app.FindDueWorkRemindersQuery{Now: now}:
						return tt.workResult, tt.workQueryErr
					case app.FindDueMemoRemindersQuery{Now: now}:
						return append([]uuid.UUID{}, tt.memoResult...), nil
					case app.FindDueFeedingRemindersQuery{Now: now}:
						return append([]uuid.UUID{}, tt.planResult...), nil
					default:
						return nil, errTest
					}
				},
			}
			var sends, marks, workSends, workMarks, memoMarks, planMarks []uuid.UUID
			commands := &cqs.CommandHandlerMock{
				HandleFunc: func(_ context.Context, cmd cqs.Command) ([]event.Event, error) {
					switch co := cmd.(type) {
					case app.SendReminderCmd:
						require.Equal(t, now, co.Now)
						sends = append(sends, co.ScheduleID)
						return tt.sendResults[co.ScheduleID], tt.sendErrs[co.ScheduleID]
					case app.MarkReminderSentCmd:
						require.Equal(t, now, co.At)
						marks = append(marks, co.ScheduleID)
						return nil, tt.markErr
					case app.SendWorkReminderCmd:
						require.Equal(t, now, co.Now)
						workSends = append(workSends, co.PlannedWorkID)
						return tt.sendResults[co.PlannedWorkID], tt.sendErrs[co.PlannedWorkID]
					case app.MarkWorkReminderSentCmd:
						require.Equal(t, now, co.At)
						workMarks = append(workMarks, co.PlannedWorkID)
						return nil, nil
					case app.SendMemoReminderCmd:
						return tt.sendResults[co.MemoID], nil
					case app.MarkMemoReminderSentCmd:
						require.Equal(t, now, co.At)
						memoMarks = append(memoMarks, co.MemoID)
						return nil, nil
					case app.SendFeedingReminderCmd:
						require.Equal(t, now, co.Now)
						return tt.sendResults[co.PlanID], nil
					case app.MarkFeedingReminderSentCmd:
						require.Equal(t, now, co.At)
						planMarks = append(planMarks, co.PlanID)
						return nil, nil
					default:
						return nil, errTest
					}
				},
			}
			sch := scheduler.New(queries, commands, time.Minute, time.Second, slog.New(slog.NewTextHandler(io.Discard, nil)))

			err := sch.Tick(t.Context(), now)

			requireTickErr(t, err, errTest, tt.expectedTypedErr, tt.expectedErr)
			require.Equal(t, tt.expectedSends, sends)
			require.Equal(t, tt.expectedMarks, marks)
			require.Equal(t, tt.expectedWorkSends, workSends)
			require.Equal(t, tt.expectedWorkMarks, workMarks)
			require.Equal(t, tt.expectedMemos, memoMarks)
			require.Equal(t, tt.expectedPlans, planMarks)
		})
	}
}
