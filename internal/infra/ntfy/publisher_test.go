//go:build infra

package ntfy_test

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/infra/listener"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/ntfy"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestPublisher_PublishReminder(t *testing.T) {
	serverURL := startNtfy(t)
	basic := "Basic " + base64.StdEncoding.EncodeToString([]byte("user:pass"))
	scheduleID, ownerID := uuid.MustParse("7e9a1c3b-5d2f-4e6a-9b8c-0d1e2f3a4b5c"), uuid.MustParse("6f1c2d3e-4b5a-4c7d-8e9f-0a1b2c3d4e5f")
	tests := []struct {
		name, topic, token, click, publicURL, expectedAuth string
		expectedButtons                                    int
		work                                               bool
	}{
		{
			name:  "without action token nor link, then it delivers the markdown reminder with Fet and Demà authenticated with the user",
			topic: "reminders-basic", expectedAuth: basic, expectedButtons: 2,
		},
		{
			name:  "with an action token, a public URL and a link, then the buttons use the token and the public URL and Obre opens the schedule",
			topic: "reminders-token", token: "tk_actions", publicURL: "http://phone.example.com", click: "https://bonsai.example.com/schedules/" + scheduleID.String(),
			expectedAuth: "Bearer tk_actions", expectedButtons: 3,
		},
		{
			name:  "for a planned work, then the buttons carry the planned work instead of a schedule",
			topic: "reminders-work", expectedAuth: basic, expectedButtons: 2, work: true,
		},
	}
	for _, tt := range tests {
		t.Run(`Given a ntfy Publisher,
		when PublishReminder method is called `+tt.name, func(t *testing.T) {
			t.Parallel()
			opts := options(serverURL)
			opts.ActionToken, opts.PublicURL = tt.token, tt.publicURL
			actionsURL := serverURL + "/" + actionsTopic
			if tt.publicURL != "" {
				actionsURL = tt.publicURL + "/" + actionsTopic
			}
			pub, err := ntfy.NewPublisher(opts, tracer())
			require.NoError(t, err)

			reminder := &listener.Reminder{
				Topic: tt.topic, Title: "🌱 Calci", Body: "**Al vespre**", Click: tt.click, ScheduleID: scheduleID, OwnerID: ownerID, DueOn: "2026-12-05",
				DoneLabel: "Fet", PostponeLabel: "Demà", OpenLabel: "Obre",
			}
			payload := `{"schedule_id":"` + scheduleID.String() + `","owner_id":"` + ownerID.String() + `","due_on":"2026-12-05","action":"%s"}`
			if tt.work {
				reminder.ScheduleID, reminder.PlannedWorkID = uuid.Nil, scheduleID
				payload = `{"planned_work_id":"` + scheduleID.String() + `","owner_id":"` + ownerID.String() + `","due_on":"2026-12-05","action":"%s"}`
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
			expected := []struct{ label, kind string }{{label: "Fet", kind: "done"}, {label: "Demà", kind: "postpone"}}
			for i, want := range expected {
				action := msg.Actions[i]
				require.Equal(t, "http", action.Action)
				require.Equal(t, want.label, action.Label)
				require.Equal(t, actionsURL, action.URL)
				require.Equal(t, http.MethodPost, action.Method)
				require.Equal(t, tt.expectedAuth, action.Headers["Authorization"])
				require.JSONEq(t, fmt.Sprintf(payload, want.kind), action.Body)
				require.True(t, action.Clear)
			}
			if tt.click != "" {
				require.Equal(t, "view", msg.Actions[2].Action)
				require.Equal(t, "Obre", msg.Actions[2].Label)
				require.Equal(t, tt.click, msg.Actions[2].URL)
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
