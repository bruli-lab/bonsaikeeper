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

type otherEvent struct{ event.BasicEvent }

func dueReminder(locale string, repeated bool, products ...app.ProductDoseView) app.ReminderDue {
	if len(products) == 0 {
		products = app.ProductDoses{{Name: "Calci", Dose: "5 ml/L"}}
	}
	id := uuid.MustParse("7e9a1c3b-5d2f-4e6a-9b8c-0d1e2f3a4b5c")
	return app.ReminderDue{
		BasicEvent: event.NewBasicEvent(app.ReminderDueEventName, uuid.New(), id.String()),
		OwnerID:    uuid.MustParse("6f1c2d3e-4b5a-4c7d-8e9f-0a1b2c3d4e5f"), Topic: "bonsai-pau", Locale: locale, Repeated: repeated,
		Slot: time.Date(2026, time.December, 5, 9, 0, 0, 0, time.UTC),
		Schedule: app.ScheduleView{
			ID: id, Products: products, Method: "watering", Notes: "Evening *only*\nNo wind.", DueOn: "2026-12-05",
			Species: []app.NamedRef{{Name: "Savina"}, {Name: "Ullastre"}},
			Trees:   []app.NamedRef{{Name: "Savina gran"}},
		},
	}
}

func TestPublishReminder_Listen(t *testing.T) {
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
		{name: "a failing publisher", ev: dueReminder("ca", false), publishErr: errTest, expectedErr: errTest},
		{
			name: "a first reminder in Catalan with a public URL", ev: dueReminder("ca", false), publicURL: "https://bonsai.example.com/",
			expected: &listener.Reminder{
				Topic: "bonsai-pau", Title: "🌱 Calci",
				Body:  "Reg · 5 ml/L  \nEspècies: Savina, Ullastre  \nArbres: Savina gran\n\nEvening \\*only\\*  \nNo wind.\n\n_Programada per al 05/12/2026_",
				Click: "https://bonsai.example.com/schedules/7e9a1c3b-5d2f-4e6a-9b8c-0d1e2f3a4b5c", DueOn: "2026-12-05",
				DoneLabel: "Fet", PostponeLabel: "Demà", OpenLabel: "Obre",
			},
		},
		{
			name: "a reminder with a mix of products",
			ev:   dueReminder("ca", false, app.ProductDoseView{Name: "Sulfatodyo", Dose: "2 ml/L"}, app.ProductDoseView{Name: "Biorend"}),
			expected: &listener.Reminder{
				Topic: "bonsai-pau", Title: "🌱 Sulfatodyo + Biorend",
				Body: "Reg  \nSulfatodyo · 2 ml/L  \nBiorend  \nEspècies: Savina, Ullastre  \nArbres: Savina gran\n\nEvening \\*only\\*  \nNo wind.\n\n" +
					"_Programada per al 05/12/2026_",
				DueOn: "2026-12-05", DoneLabel: "Fet", PostponeLabel: "Demà",
			},
		},
		{
			name: "an automated watering with its recipe",
			ev: func() app.ReminderDue {
				due := dueReminder("ca", false, app.ProductDoseView{Name: "Bio-Rend", Dose: "2,5 ml/L"})
				due.Schedule.Method = "fertigation"
				due.Schedule.Recipe = &app.RecipeView{
					WaterLitres: 10, MixMl: 60, MaxRate: 6, WaterMl: 35, Items: []app.RecipeItemView{{Name: "Bio-Rend", Amount: 25, Unit: "ml"}},
				}
				return due
			}(),
			expected: &listener.Reminder{
				Topic: "bonsai-pau", Title: "🌱 Bio-Rend",
				Body: "Rec automatitzat · 2,5 ml/L  \nBarreja per a la bomba: 60 ml per a 10 L de rec  \n· Bio-Rend: 25 ml  \n· Aigua: 35 ml  \n" +
					"Espècies: Savina, Ullastre  \nArbres: Savina gran\n\nEvening \\*only\\*  \nNo wind.\n\n_Programada per al 05/12/2026_",
				DueOn: "2026-12-05", DoneLabel: "Fet", PostponeLabel: "Demà",
			},
		},
		{
			name: "a step of a treatment",
			ev: func() app.ReminderDue {
				due := dueReminder("ca", false)
				due.Schedule.CaseID = uuid.New()
				return due
			}(),
			expected: &listener.Reminder{
				Topic: "bonsai-pau", Title: "🌱 Calci",
				Body:  "**Tractament**  \nReg · 5 ml/L  \nEspècies: Savina, Ullastre  \nArbres: Savina gran\n\nEvening \\*only\\*  \nNo wind.\n\n_Programada per al 05/12/2026_",
				DueOn: "2026-12-05", DoneLabel: "Fet", PostponeLabel: "Demà",
			},
		},
		{
			name: "a repeated reminder in English", ev: dueReminder("en", true),
			expected: &listener.Reminder{
				Topic: "bonsai-pau", Title: "🔁 Calci",
				Body:  "Watering · 5 ml/L  \nSpecies: Savina, Ullastre  \nTrees: Savina gran\n\nEvening \\*only\\*  \nNo wind.\n\n_Due Sat, Dec 5_",
				DueOn: "2026-12-05", DoneLabel: "Done", PostponeLabel: "Tomorrow",
			},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Listen method is called,
		then it publishes the expected reminder`, func(t *testing.T) {
			t.Parallel()
			publisher := &ReminderPublisherMock{PublishReminderFunc: func(context.Context, *listener.Reminder) error { return tt.publishErr }}
			l := listener.NewPublishReminder(publisher, bundle, tt.publicURL, noop.NewTracerProvider().Tracer("test"))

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
			got := publisher.PublishReminderCalls()[0].R
			tt.expected.ScheduleID, tt.expected.OwnerID = got.ScheduleID, got.OwnerID
			require.Equal(t, tt.expected, got)
		})
	}
}
