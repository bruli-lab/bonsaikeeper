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

var (
	dueWorkID    = uuid.MustParse("8f0b2d4c-6e3a-4f7b-8c9d-1e2f3a4b5c6d")
	dueWorkOwner = uuid.MustParse("6f1c2d3e-4b5a-4c7d-8e9f-0a1b2c3d4e5f")
)

func dueWork(locale string, repeated bool, change func(*app.WorkView)) app.WorkReminderDue {
	w := app.WorkView{
		ID: dueWorkID, Kind: "pinching", On: "2026-12-05", Notes: "Only the *strong* shoots\nKeep two leaves.", Planned: true,
		Trees: []app.NamedRef{{Name: "Magraner del balcó"}, {Name: "Savina gran"}},
	}
	if change != nil {
		change(&w)
	}
	return app.WorkReminderDue{
		BasicEvent: event.NewBasicEvent(app.WorkReminderDueEventName, uuid.New(), dueWorkID.String()),
		OwnerID:    dueWorkOwner, Topic: "bonsai-pau", Locale: locale, Repeated: repeated,
		Slot: time.Date(2026, time.December, 5, 9, 0, 0, 0, time.UTC), Work: w,
	}
}

func TestPublishWorkReminder_Listen(t *testing.T) {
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
		{name: "a failing publisher", ev: dueWork("ca", false, nil), publishErr: errTest, expectedErr: errTest},
		{
			name: "a first reminder in Catalan with a public URL", ev: dueWork("ca", false, nil), publicURL: "https://bonsai.example.com/",
			expected: &listener.Reminder{
				Topic: "bonsai-pau", Title: "🌱 Pinçat",
				Body:          "**Treball**  \nArbres: Magraner del balcó, Savina gran\n\nOnly the \\*strong\\* shoots  \nKeep two leaves.\n\n_Planificat per al 05/12/2026_",
				Click:         "https://bonsai.example.com/planned-works/" + dueWorkID.String(),
				PlannedWorkID: dueWorkID, OwnerID: dueWorkOwner, DueOn: "2026-12-05", DoneLabel: "Fet", PostponeLabel: "Demà", OpenLabel: "Obre",
			},
		},
		{
			name: "a work of a health case without notes",
			ev: dueWork("ca", false, func(w *app.WorkView) {
				w.CaseID, w.Notes, w.Kind = uuid.New(), "", "inspection"
				w.Trees = w.Trees[:1]
			}),
			expected: &listener.Reminder{
				Topic: "bonsai-pau", Title: "🌱 Inspecció", Body: "**Treball · Cas**  \nArbres: Magraner del balcó\n\n_Planificat per al 05/12/2026_",
				PlannedWorkID: dueWorkID, OwnerID: dueWorkOwner, DueOn: "2026-12-05", DoneLabel: "Fet", PostponeLabel: "Demà",
			},
		},
		{
			name: "a repeated reminder in English", ev: dueWork("en", true, func(w *app.WorkView) { w.Notes = "" }),
			expected: &listener.Reminder{
				Topic: "bonsai-pau", Title: "🔁 Pinching", Body: "**Work**  \nTrees: Magraner del balcó, Savina gran\n\n_Planned for Sat, Dec 5_",
				PlannedWorkID: dueWorkID, OwnerID: dueWorkOwner, DueOn: "2026-12-05", DoneLabel: "Done", PostponeLabel: "Tomorrow",
			},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Listen method is called,
		then it publishes the expected reminder`, func(t *testing.T) {
			t.Parallel()
			publisher := &ReminderPublisherMock{PublishReminderFunc: func(context.Context, *listener.Reminder) error { return tt.publishErr }}
			l := listener.NewPublishWorkReminder(publisher, bundle, tt.publicURL, noop.NewTracerProvider().Tracer("test"))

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
