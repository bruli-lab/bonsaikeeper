//go:build functional

package functional_test

import (
	"net/url"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/tests/harness"
	"github.com/stretchr/testify/require"
)

var createdPlan = regexp.MustCompile(`^/plans/([0-9a-f-]{36})\?saved=created$`)

func TestFeedingPlanReminders(t *testing.T) {
	t.Parallel()
	t.Run(`Given the owner with reminders on ntfy and a feeding plan whose bottle of this week is prepared today,
	when the reminder time comes,
	then one notification arrives with the week, the bottle and only the Obre button to the plan`, func(t *testing.T) {
		t.Parallel()
		day := today(t)
		at := day.Add(reminderDelay)
		if at.Day() != day.Day() {
			t.Skip("too close to midnight")
		}
		week := care.WeekOf(care.DateOf(day))
		topic := harness.Topic()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL), Env: reminderEnv()})
		owner := setUpOwner(t, app)
		juniper := speciesOption(t, owner.Get(t, app.BaseURL+"/trees/new").Body, "Savina pudenta")
		addTree(t, owner, app, "Savina gran", juniper, "active")
		page := owner.Post(t, app.BaseURL+"/plans/new", url.Values{
			"name": {"Adob 2027"}, "prep_day": {strconv.Itoa(int(day.Weekday()))}, "bottle_ml": {"450"},
		})
		match := createdPlan.FindStringSubmatch(page.Path)
		require.NotEmpty(t, match, page.Path)
		plan := match[1]
		form := owner.Get(t, app.BaseURL+"/plans/"+plan+"/bottles/new").Body
		page = owner.Post(t, app.BaseURL+"/plans/"+plan+"/bottles/new", url.Values{
			"product": {productOption(t, form, "Calci")}, "dose": {"43 ml"}, "year": {strconv.Itoa(week.Year)}, "weeks": {strconv.Itoa(week.Week)},
		})
		require.Equal(t, "/plans/"+plan+"?saved=bottle_saved", page.Path)

		page = owner.Post(t, app.BaseURL+"/profile/reminders", url.Values{"ntfy_topic": {topic}, "reminders_at": {at.Format("15:04:05")}})
		require.Equal(t, "/profile?saved=reminders", page.Path)
		require.Empty(t, harness.Messages(t, ntfyURL, topic))

		msg := harness.WaitForMessage(t, ntfyURL, topic, func(m harness.Message) bool { return m.Title == "🌱 Adob 2027" })
		require.Contains(t, msg.Message, "**Pla d'adob · setmana "+strconv.Itoa(week.Week)+"**")
		require.Contains(t, msg.Message, "Arbres: tots els actius (1)")
		require.Contains(t, msg.Message, "Ampolla setmanal · 43 ml")
		require.Contains(t, msg.Message, "Ampolla de 450 ml")
		require.Contains(t, msg.Message, "_Programada per al "+day.Format("02/01/2006")+"_")
		requireOnlyOpen(t, &msg, "https://bonsai.example.com/plans/"+plan+"?year="+strconv.Itoa(week.Year))

		time.Sleep(time.Second)
		require.Len(t, harness.Messages(t, ntfyURL, topic), 1)
	})
}
