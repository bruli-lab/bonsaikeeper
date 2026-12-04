//go:build infra

package ntfy_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/ntfy"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestSubscriber_Run(t *testing.T) {
	serverURL := startNtfy(t)
	first, missing, last, plan := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	owner := uuid.New()
	action := func(id uuid.UUID, kind string) string {
		return `{"schedule_id":"` + id.String() + `","owner_id":"` + owner.String() + `","due_on":"2026-12-05","action":"` + kind + `"}`
	}
	workAction := func(id uuid.UUID, kind string) string {
		return `{"planned_work_id":"` + id.String() + `","owner_id":"` + owner.String() + `","due_on":"2026-12-05","action":"` + kind + `"}`
	}
	both := `{"schedule_id":"` + first.String() + `","planned_work_id":"` + plan.String() + `","owner_id":"` + owner.String() +
		`","due_on":"2026-12-05","action":"done"}`

	t.Run(`Given a ntfy Subscriber and actions published before and after it starts, including invalid ones and an outdated one,
	when Run method is called,
	then it executes a command for every valid action in order and keeps running`, func(t *testing.T) {
		t.Parallel()
		before := time.Now().Add(-time.Second)
		publishAction(t.Context(), t, serverURL, action(first, "done"))
		publishAction(t.Context(), t, serverURL, "not json")
		publishAction(t.Context(), t, serverURL, action(first, "dance"))
		bus := &cqs.CommandHandlerMock{
			HandleFunc: func(_ context.Context, cmd cqs.Command) ([]event.Event, error) {
				if co, ok := cmd.(app.DoScheduleCmd); ok && co.ID == missing {
					return nil, care.ErrReminderOutdated
				}
				return nil, nil
			},
		}
		sub, err := ntfy.NewSubscriber(options(serverURL), bus, tracer(), slog.New(slog.NewTextHandler(io.Discard, nil)))
		require.NoError(t, err)
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			sub.Run(ctx)
			close(done)
		}()

		require.Eventually(t, func() bool { return len(bus.HandleCalls()) == 1 }, 10*time.Second, 50*time.Millisecond)
		publishAction(t.Context(), t, serverURL, action(missing, "done"))
		publishAction(t.Context(), t, serverURL, action(last, "postpone"))
		publishAction(t.Context(), t, serverURL, both)
		publishAction(t.Context(), t, serverURL, workAction(plan, "done"))
		publishAction(t.Context(), t, serverURL, workAction(plan, "postpone"))
		require.Eventually(t, func() bool { return len(bus.HandleCalls()) == 5 }, 10*time.Second, 50*time.Millisecond)
		cancel()
		<-done

		calls := bus.HandleCalls()
		done1, ok := calls[0].Cmd.(app.DoScheduleCmd)
		require.True(t, ok)
		require.Equal(t, first, done1.ID)
		require.Equal(t, owner, done1.OwnerID)
		require.Equal(t, "2026-12-05", done1.ExpectedDueOn)
		require.Empty(t, done1.DoneOn)
		require.NotEqual(t, uuid.Nil, done1.ApplicationID)
		require.WithinRange(t, done1.At, before.Truncate(time.Second), time.Now())
		outdated, ok := calls[1].Cmd.(app.DoScheduleCmd)
		require.True(t, ok)
		require.Equal(t, missing, outdated.ID)
		postponed, ok := calls[2].Cmd.(app.PostponeScheduleCmd)
		require.True(t, ok)
		require.Equal(t, app.PostponeScheduleCmd{ID: last, OwnerID: owner, ExpectedDueOn: "2026-12-05", At: postponed.At}, postponed)
		workDone, ok := calls[3].Cmd.(app.DoPlannedWorkCmd)
		require.True(t, ok)
		require.Equal(t, app.DoPlannedWorkCmd{ID: plan, OwnerID: owner, ExpectedDueOn: "2026-12-05", At: workDone.At}, workDone)
		workPostponed, ok := calls[4].Cmd.(app.PostponePlannedWorkCmd)
		require.True(t, ok)
		require.Equal(t, app.PostponePlannedWorkCmd{ID: plan, OwnerID: owner, ExpectedDueOn: "2026-12-05", At: workPostponed.At}, workPostponed)
	})

	t.Run(`Given a ntfy Subscriber pointing to an unreachable server,
	when Run method is called and the context is cancelled,
	then it returns without executing commands`, func(t *testing.T) {
		t.Parallel()
		bus := &cqs.CommandHandlerMock{}
		sub, err := ntfy.NewSubscriber(options("http://127.0.0.1:1"), bus, tracer(), slog.New(slog.NewTextHandler(io.Discard, nil)))
		require.NoError(t, err)
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		defer cancel()

		sub.Run(ctx)

		require.Empty(t, bus.HandleCalls())
	})
}
