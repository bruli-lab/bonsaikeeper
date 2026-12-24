package listener_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/listener"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web/i18n"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
)

var dueMemoID = uuid.MustParse("9c4d5e6f-7a8b-4c9d-8e0f-2a3b4c5d6e7f")

func dueMemo(locale string, change func(*app.MemoView)) app.MemoReminderDue {
	m := app.MemoView{ID: dueMemoID, Title: "Buy akadama", Notes: "Small *grain*", DueOn: "2026-12-05", Unit: "once"}
	if change != nil {
		change(&m)
	}
	return app.MemoReminderDue{
		BasicEvent: event.NewBasicEvent(app.MemoReminderDueEventName, uuid.New(), dueMemoID.String()),
		OwnerID:    dueWorkOwner, Topic: "bonsai-pau", Locale: locale,
		Slot: time.Date(2026, time.December, 5, 9, 0, 0, 0, time.UTC), Memo: m,
	}
}

func TestPublishMemoReminder_Listen(t *testing.T) {
	t.Parallel()
	bundle, err := i18n.NewBundle("ca")
	require.NoError(t, err)
	errTest := errors.New("test error")
	tests := []struct {
		name, publicURL string
		ev              event.Event
		publishErr      error
		expectedErr     error
		expected        *listener.Reminder
	}{
		{name: "an unexpected event", ev: otherEvent{BasicEvent: event.NewBasicEvent("other", uuid.New(), "x")}, expectedErr: listener.InvalidEventError{}},
		{name: "a failing publisher", ev: dueMemo("ca", nil), publishErr: errTest, expectedErr: errTest},
		{
			name: "a reminder without trees in Catalan with a public URL", ev: dueMemo("ca", nil), publicURL: "https://bonsai.example.com/",
			expected: &listener.Reminder{
				OwnerID: dueWorkOwner, Topic: "bonsai-pau", Title: "🌱 Buy akadama", Body: "**Recordatori**\n\nSmall \\*grain\\*\n\n_Per al 05/12/2026_",
				Click: "https://bonsai.example.com/reminders/" + dueMemoID.String(), MemoID: dueMemoID, OpenLabel: "Obre",
			},
		},
		{
			name: "a reminder of a case for a tree in English",
			ev: dueMemo("en", func(m *app.MemoView) {
				m.CaseID, m.Notes, m.Trees = uuid.New(), "", []app.NamedRef{{Name: "Balcony pomegranate"}}
			}),
			expected: &listener.Reminder{
				OwnerID: dueWorkOwner, Topic: "bonsai-pau", Title: "🌱 Buy akadama", Body: "**Reminder · Case**  \nTrees: Balcony pomegranate\n\n_For Sat, Dec 5_", MemoID: dueMemoID,
			},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Listen method is called,
		then it publishes the expected reminder`, func(t *testing.T) {
			t.Parallel()
			publisher := &ReminderPublisherMock{PublishReminderFunc: func(context.Context, *listener.Reminder) error { return tt.publishErr }}
			l := listener.NewPublishMemoReminder(publisher, bundle, tt.publicURL, noop.NewTracerProvider().Tracer("test"))

			err := l.Listen(t.Context(), tt.ev)

			if tt.expectedErr != nil {
				if errors.Is(tt.expectedErr, errTest) {
					require.ErrorIs(t, err, errTest)
				} else {
					require.IsType(t, tt.expectedErr, err)
				}
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expected, publisher.PublishReminderCalls()[0].R)
		})
	}
}
