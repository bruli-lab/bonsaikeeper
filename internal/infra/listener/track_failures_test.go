package listener_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/alert"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/listener"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
)

func TestTrackFailures_PublishReminder(t *testing.T) {
	t.Parallel()
	errPublish, errWrite := errors.New("connection refused"), errors.New("database down")
	recorded := func(reason alert.FailureReason) cqs.Command {
		return app.RecordReminderFailureCmd{OwnerID: dueWorkOwner, Topic: "bonsai-pau", Reason: reason}
	}
	tests := []struct {
		name         string
		publishErr   error
		writeErr     error
		expected     cqs.Command
		expectedErrs []error
	}{
		{name: "a reminder that is sent", expected: app.ClearReminderFailureCmd{OwnerID: dueWorkOwner}},
		{name: "a reminder that is sent and a failing write", writeErr: errWrite, expected: app.ClearReminderFailureCmd{OwnerID: dueWorkOwner}},
		{name: "ntfy out of reach", publishErr: errPublish, expected: recorded(alert.Unreachable), expectedErrs: []error{errPublish}},
		{
			name: "ntfy not answering in time", publishErr: fmt.Errorf("failed: %w", context.DeadlineExceeded), expected: recorded(alert.Unreachable),
			expectedErrs: []error{context.DeadlineExceeded},
		},
		{
			name: "ntfy rejecting the topic", publishErr: listener.RejectedError{Status: http.StatusForbidden}, expected: recorded(alert.Rejected),
			expectedErrs: []error{listener.RejectedError{Status: http.StatusForbidden}},
		},
		{
			name: "ntfy out of reach and a failing write", publishErr: errPublish, writeErr: errWrite, expected: recorded(alert.Unreachable),
			expectedErrs: []error{errPublish, errWrite},
		},
		{name: "the app shutting down", publishErr: fmt.Errorf("failed: %w", context.Canceled), expectedErrs: []error{context.Canceled}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when PublishReminder method is called with a context that is already over,
		then the outcome is still tracked and only the publishing error comes back`, func(t *testing.T) {
			t.Parallel()
			publisher := &ReminderPublisherMock{PublishReminderFunc: func(context.Context, *listener.Reminder) error { return tt.publishErr }}
			var handled []cqs.Command
			commands := cqs.CommandHandlerFunc(func(ctx context.Context, cmd cqs.Command) ([]event.Event, error) {
				require.NoError(t, ctx.Err())
				if c, ok := cmd.(app.RecordReminderFailureCmd); ok {
					require.WithinDuration(t, time.Now(), c.At, time.Minute)
					c.At = time.Time{}
					cmd = c
				}
				handled = append(handled, cmd)
				return nil, tt.writeErr
			})
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			reminder := &listener.Reminder{OwnerID: dueWorkOwner, Topic: "bonsai-pau"}

			err := listener.NewTrackFailures(publisher, commands, noop.NewTracerProvider().Tracer("test")).PublishReminder(ctx, reminder)

			if len(tt.expectedErrs) == 0 {
				require.NoError(t, err)
			}
			for _, expected := range tt.expectedErrs {
				require.ErrorIs(t, err, expected)
			}
			require.Equal(t, reminder, publisher.PublishReminderCalls()[0].R)
			if tt.expected == nil {
				require.Empty(t, handled)
				return
			}
			require.Equal(t, []cqs.Command{tt.expected}, handled)
		})
	}
}
