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

func TestScheduler_Tick(t *testing.T) {
	t.Parallel()
	errTest := errors.New("test error")
	now := time.Date(2026, time.December, 5, 9, 0, 0, 0, time.UTC)
	a, b := uuid.MustParse("a0000000-0000-4000-8000-000000000001"), uuid.MustParse("b0000000-0000-4000-8000-000000000002")
	reminder := []event.Event{app.ReminderDue{}}
	tests := []struct {
		name             string
		result           any
		queryErr         error
		sendResults      map[uuid.UUID][]event.Event
		sendErrs         map[uuid.UUID]error
		markErr          error
		expectedErr      bool
		expectedTypedErr error
		expectedSends    []uuid.UUID
		expectedMarks    []uuid.UUID
	}{
		{name: "and the query fails, then it returns that error and sends nothing", queryErr: errTest, expectedErr: true},
		{name: "and the query returns an unexpected result, then it returns an unexpected result error", result: 42, expectedTypedErr: scheduler.UnexpectedResultError{}},
		{name: "with no due reminders, then it sends nothing", result: []uuid.UUID{}},
		{
			name:   "with due reminders, then it sends every reminder and marks only the ones that produced a reminder",
			result: []uuid.UUID{a, b}, sendResults: map[uuid.UUID][]event.Event{a: reminder},
			expectedSends: []uuid.UUID{a, b}, expectedMarks: []uuid.UUID{a},
		},
		{
			name:   "with a reminder that fails to publish, then it does not mark it but keeps sending the others",
			result: []uuid.UUID{a, b}, sendResults: map[uuid.UUID][]event.Event{b: reminder}, sendErrs: map[uuid.UUID]error{a: errTest},
			expectedErr: true, expectedSends: []uuid.UUID{a, b}, expectedMarks: []uuid.UUID{b},
		},
		{
			name:   "with a reminder that fails to be marked, then it returns an error",
			result: []uuid.UUID{a}, sendResults: map[uuid.UUID][]event.Event{a: reminder}, markErr: errTest,
			expectedErr: true, expectedSends: []uuid.UUID{a}, expectedMarks: []uuid.UUID{a},
		},
	}
	for _, tt := range tests {
		t.Run(`Given a Scheduler,
		when Tick method is called `+tt.name, func(t *testing.T) {
			t.Parallel()
			queries := &cqs.QueryHandlerMock{
				HandleFunc: func(_ context.Context, query cqs.Query) (any, error) {
					require.Equal(t, app.FindDueRemindersQuery{Now: now}, query)
					return tt.result, tt.queryErr
				},
			}
			var sends, marks []uuid.UUID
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
					default:
						return nil, errTest
					}
				},
			}
			sch := scheduler.New(queries, commands, time.Minute, time.Second, slog.New(slog.NewTextHandler(io.Discard, nil)))

			err := sch.Tick(t.Context(), now)

			switch {
			case tt.expectedTypedErr != nil:
				require.IsType(t, tt.expectedTypedErr, err)
			case tt.expectedErr:
				require.ErrorIs(t, err, errTest)
			default:
				require.NoError(t, err)
			}
			require.Equal(t, tt.expectedSends, sends)
			require.Equal(t, tt.expectedMarks, marks)
		})
	}
}
