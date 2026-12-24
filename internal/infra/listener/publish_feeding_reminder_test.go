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

var duePlanID = uuid.MustParse("4c6e8a0b-2d4f-4a6c-8e0a-2b4d6f8a0c2e")

func duePlan(locale string, change func(*app.ScheduleView)) app.FeedingReminderDue {
	s := app.ScheduleView{
		ID: duePlanID, Method: "bottle", DueOn: "2026-12-28", Unit: app.UnitPlan,
		Products: app.ProductDoses{{Name: "Adob", Dose: "8 ml"}, {Name: "Sal d'Epsom", Dose: "5,4 g"}},
		Recipe: &app.RecipeView{
			BottleMl: 450, MixMl: 450, WaterMl: 442,
			Items: []app.RecipeItemView{{Name: "Adob", Amount: 8, Unit: "ml"}, {Name: "Sal d'Epsom", Amount: 5.4, Unit: "g"}},
		},
		Species: []app.NamedRef{{Name: "Juniperus"}, {Name: "Olea"}},
		Trees:   []app.NamedRef{{Name: "Big juniper"}, {Name: "Small juniper"}, {Name: "Balcony olive"}},
		Plan:    &app.PlanRef{ID: duePlanID, Name: "Adob 2027", Year: 2027, Week: 1},
	}
	if change != nil {
		change(&s)
	}
	return app.FeedingReminderDue{
		BasicEvent: event.NewBasicEvent(app.FeedingReminderDueEventName, uuid.New(), duePlanID.String()),
		OwnerID:    dueWorkOwner, Topic: "bonsai-pau", Locale: locale,
		Slot: time.Date(2026, time.December, 28, 9, 0, 0, 0, time.UTC), Plan: s,
	}
}

func TestPublishFeedingReminder_Listen(t *testing.T) {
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
		{name: "a failing publisher", ev: duePlan("ca", nil), publishErr: errTest, expectedErr: errTest},
		{
			name: "a week with two products in Catalan with a public URL", ev: duePlan("ca", nil), publicURL: "https://bonsai.example.com/",
			expected: &listener.Reminder{
				OwnerID: dueWorkOwner, Topic: "bonsai-pau", Title: "🌱 Adob 2027",
				Body: "**Pla d'adob · setmana 1**  \nArbres: tots els actius (3)  \nAmpolla setmanal  \nAdob · 8 ml  \nSal d'Epsom · 5,4 g  \n" +
					"Ampolla de 450 ml  \n· Adob: 8 ml  \n· Sal d'Epsom: 5,4 g  \n· Aigua: 442 ml\n\n_Programada per al 28/12/2026_",
				Click: "https://bonsai.example.com/plans/" + duePlanID.String() + "?year=2027", PlanID: duePlanID, OpenLabel: "Obre",
			},
		},
		{
			name: "a week with one product and notes in English",
			ev: duePlan("en", func(s *app.ScheduleView) {
				s.Products, s.Recipe, s.Notes = app.ProductDoses{{Name: "Calci", Dose: "43 ml"}}, nil, "Osmosis *water* only"
				s.Plan.Week = 2
			}),
			expected: &listener.Reminder{
				OwnerID: dueWorkOwner, Topic: "bonsai-pau", Title: "🌱 Adob 2027",
				Body:   "**Feeding plan · week 2**  \nTrees: every active tree (3)  \nWeekly bottle · 43 ml\n\nOsmosis \\*water\\* only\n\n_Due Mon, Dec 28_",
				PlanID: duePlanID,
			},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Listen method is called,
		then it publishes the expected reminder`, func(t *testing.T) {
			t.Parallel()
			publisher := &ReminderPublisherMock{PublishReminderFunc: func(context.Context, *listener.Reminder) error { return tt.publishErr }}
			l := listener.NewPublishFeedingReminder(publisher, bundle, tt.publicURL, noop.NewTracerProvider().Tracer("test"))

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
