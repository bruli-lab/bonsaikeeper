//go:build infra

package ntfy_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/infra/listener"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/ntfy"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestPublisher_PublishReminder(t *testing.T) {
	serverURL := startNtfy(t)
	scheduleID := uuid.MustParse("7e9a1c3b-5d2f-4e6a-9b8c-0d1e2f3a4b5c")
	tests := []struct {
		name, topic, click string
		expectedButtons    int
	}{
		{name: "without link, then it delivers the markdown reminder without buttons", topic: "reminders-plain"},
		{
			name: "with a link, then its only button is Obre, which opens the schedule", topic: "reminders-open",
			click: "https://bonsai.example.com/schedules/" + scheduleID.String(), expectedButtons: 1,
		},
	}
	for _, tt := range tests {
		t.Run(`Given a ntfy Publisher,
		when PublishReminder method is called `+tt.name, func(t *testing.T) {
			t.Parallel()
			pub, err := ntfy.NewPublisher(options(serverURL), tracer())
			require.NoError(t, err)
			reminder := &listener.Reminder{
				Topic: tt.topic, Title: "🌱 Calci", Body: "**Al vespre**", Click: tt.click, ScheduleID: scheduleID, OpenLabel: "Obre",
			}

			require.NoError(t, pub.PublishReminder(t.Context(), reminder))

			messages := pollMessages(t.Context(), t, serverURL, tt.topic)
			require.Len(t, messages, 1)
			msg := messages[0]
			require.Equal(t, "🌱 Calci", msg.Title)
			require.Equal(t, "**Al vespre**", msg.Message)
			require.Equal(t, "text/markdown", msg.ContentType)
			require.Equal(t, tt.click, msg.Click)
			require.Len(t, msg.Actions, tt.expectedButtons)
			if tt.click != "" {
				require.Equal(t, ntfyAction{Action: "view", Label: "Obre", URL: tt.click}, msg.Actions[0])
			}
		})
	}

	t.Run(`Given a ntfy Publisher pointing to an unreachable server,
	when PublishReminder method is called,
	then it returns an error`, func(t *testing.T) {
		t.Parallel()
		pub, err := ntfy.NewPublisher(options("http://127.0.0.1:1"), tracer())
		require.NoError(t, err)

		require.Error(t, pub.PublishReminder(t.Context(), &listener.Reminder{Topic: "reminders", Title: "title", Body: "body"}))
	})
}

func TestPublisher_PublishReminder_Status(t *testing.T) {
	t.Parallel()
	tests := []struct {
		status   int
		rejected bool
	}{
		{status: http.StatusUnauthorized, rejected: true},
		{status: http.StatusForbidden, rejected: true},
		{status: http.StatusTooManyRequests},
		{status: http.StatusBadGateway},
	}
	for _, tt := range tests {
		t.Run(`Given a ntfy server that answers `+http.StatusText(tt.status)+`,
		when PublishReminder method is called,
		then the error tells whether ntfy rejected the reminder`, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(tt.status) }))
			t.Cleanup(server.Close)
			pub, err := ntfy.NewPublisher(options(server.URL), tracer())
			require.NoError(t, err)

			err = pub.PublishReminder(t.Context(), &listener.Reminder{Topic: "reminders", Title: "title", Body: "body"})

			require.Error(t, err)
			var rejected listener.RejectedError
			require.Equal(t, tt.rejected, errors.As(err, &rejected))
		})
	}
}
