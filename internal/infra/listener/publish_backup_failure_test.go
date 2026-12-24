package listener_test

import (
	"context"
	"errors"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/listener"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web/i18n"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
)

func TestPublishBackupFailure_Listen(t *testing.T) {
	t.Parallel()
	bundle, err := i18n.NewBundle("ca")
	require.NoError(t, err)
	errTest := errors.New("test error")
	failed := func(topic string, first bool) app.BackupFailed {
		return app.BackupFailed{
			BasicEvent: event.NewBasicEvent(app.BackupFailedEventName, uuid.New(), "x"), OwnerID: dueWorkOwner, Topic: topic, Locale: "ca", Reason: "bucket", First: first,
		}
	}
	tests := []struct {
		name        string
		ev          event.Event
		publishErr  error
		expectedErr error
		expected    *listener.Reminder
	}{
		{name: "an unexpected event", ev: otherEvent{BasicEvent: event.NewBasicEvent("other", uuid.New(), "x")}, expectedErr: listener.InvalidEventError{}},
		{name: "a failing publisher", ev: failed("bonsai-pau", true), publishErr: errTest, expectedErr: errTest},
		{name: "a repeated failure", ev: failed("bonsai-pau", false)},
		{name: "an owner without topic", ev: failed("", true)},
		{name: "a first failure", ev: failed("bonsai-pau", true), expected: &listener.Reminder{
			OwnerID: dueWorkOwner, Topic: "bonsai-pau", Title: "🌱 La còpia de seguretat ha fallat", Body: "El bucket no existeix.",
			Click: "https://bonsai.example.com/profile#backup", OpenLabel: "Obre",
		}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Listen method is called,
		then it publishes only a first failure`, func(t *testing.T) {
			t.Parallel()
			publisher := &ReminderPublisherMock{PublishReminderFunc: func(context.Context, *listener.Reminder) error { return tt.publishErr }}
			err := listener.NewPublishBackupFailure(publisher, bundle, "https://bonsai.example.com/", noop.NewTracerProvider().Tracer("test")).Listen(t.Context(), tt.ev)
			if tt.expectedErr != nil {
				require.IsType(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			if tt.expected == nil {
				require.Empty(t, publisher.PublishReminderCalls())
				return
			}
			require.Equal(t, tt.expected, publisher.PublishReminderCalls()[0].R)
		})
	}
}
