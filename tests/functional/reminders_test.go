//go:build functional

package functional_test

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/tests/harness"
	"github.com/stretchr/testify/require"
)

const reminderDelay = 8 * time.Second

func reminderEnv() []string {
	return []string{
		"NTFY_URL=" + ntfyURL, "NTFY_USER=bonsai", "NTFY_PASSWORD=secret", "REMINDER_TICK=200ms", "PUBLIC_URL=https://bonsai.example.com",
	}
}

func requireOnlyOpen(t *testing.T, msg *harness.Message, link string) {
	t.Helper()
	require.Equal(t, link, msg.Click)
	require.Equal(t, []harness.Action{{Action: "view", Label: "Obre", URL: link}}, msg.Actions)
}

func TestReminders(t *testing.T) {
	t.Parallel()
	t.Run(`Given the owner with reminders on ntfy and an application due today,
	when the reminder time comes,
	then one notification arrives with only the Obre button and the application stays pending`, func(t *testing.T) {
		t.Parallel()
		day := today(t)
		at := day.Add(reminderDelay)
		if at.Day() != day.Day() {
			t.Skip("too close to midnight")
		}
		date := day.Format(time.DateOnly)
		topic := harness.Topic()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL), Env: reminderEnv()})
		owner := setUpOwner(t, app)
		juniper := speciesOption(t, owner.Get(t, app.BaseURL+"/trees/new").Body, "Savina pudenta")
		addTree(t, owner, app, "Savina gran", juniper, "active")
		form := owner.Get(t, app.BaseURL+"/schedules/new?species="+juniper).Body
		page := owner.Post(t, app.BaseURL+"/schedules/new", url.Values{
			"product": {productOption(t, form, "Calci")}, "method": {"spray"}, "species": {juniper}, "next_on": {date}, "repeat": {"weekly"},
		})
		require.Equal(t, "/schedules?saved=created", page.Path)
		calcium := scheduleOf(t, owner.Get(t, app.BaseURL+"/schedules").Body, "Calci")

		page = owner.Post(t, app.BaseURL+"/profile/reminders", url.Values{"ntfy_topic": {topic}, "reminders_at": {at.Format("15:04:05")}})
		require.Equal(t, "/profile?saved=reminders", page.Path)
		require.Contains(t, page.Body, `value="`+topic+`"`)
		require.Empty(t, harness.Messages(t, ntfyURL, topic))

		msg := harness.WaitForMessage(t, ntfyURL, topic, func(m harness.Message) bool { return m.Title == "🌱 Calci" })
		require.Contains(t, msg.Message, "Espècies: Savina pudenta")
		require.Contains(t, msg.Message, "Arbres: Savina gran")
		require.Contains(t, msg.Message, "_Programada per al "+day.Format("02/01/2006")+"_")
		requireOnlyOpen(t, &msg, "https://bonsai.example.com/schedules/"+calcium)

		time.Sleep(time.Second)
		require.Len(t, harness.Messages(t, ntfyURL, topic), 1)
		require.Contains(t, owner.Get(t, app.BaseURL+"/schedules/"+calcium).Body, `name="next_on" value="`+date+`"`)
		require.NotContains(t, owner.Get(t, app.BaseURL+"/applications").Body, `class="bk-application-title"`)
	})
}

func TestWorkReminders(t *testing.T) {
	t.Parallel()
	t.Run(`Given the owner with reminders on ntfy and a pinching planned today for two trees,
	when the reminder time comes and the owner does it in the app for one tree only,
	then the notification only opens the planned work and the other tree stays pending on the plan`, func(t *testing.T) {
		t.Parallel()
		day := today(t)
		at := day.Add(reminderDelay)
		if at.Day() != day.Day() {
			t.Skip("too close to midnight")
		}
		date := day.Format(time.DateOnly)
		topic := harness.Topic()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL), Env: reminderEnv()})
		owner := setUpOwner(t, app)
		juniper := speciesOption(t, owner.Get(t, app.BaseURL+"/trees/new").Body, "Savina pudenta")
		bigJuniper := addTree(t, owner, app, "Savina gran", juniper, "active")
		smallJuniper := addTree(t, owner, app, "Savina petita", juniper, "active")
		page := owner.Post(t, app.BaseURL+"/planned-works/new", url.Values{
			"trees": {bigJuniper, smallJuniper}, "kind": {"pinching"}, "on": {date}, "notes": {"Before the sun."},
		})
		require.Equal(t, "/schedules?show=works&saved=planned", page.Path)
		match := plannedWorkLink.FindStringSubmatch(page.Body)
		require.NotEmpty(t, match)
		pinching := match[1]

		page = owner.Post(t, app.BaseURL+"/profile/reminders", url.Values{"ntfy_topic": {topic}, "reminders_at": {at.Format("15:04:05")}})
		require.Equal(t, "/profile?saved=reminders", page.Path)
		require.Empty(t, harness.Messages(t, ntfyURL, topic))

		msg := harness.WaitForMessage(t, ntfyURL, topic, func(m harness.Message) bool { return m.Title == "🌱 Pinçat" })
		require.Contains(t, msg.Message, "**Treball**")
		require.Contains(t, msg.Message, "Savina gran")
		require.Contains(t, msg.Message, "Savina petita")
		require.Contains(t, msg.Message, "Before the sun.")
		require.Contains(t, msg.Message, "_Planificat per al "+day.Format("02/01/2006")+"_")
		requireOnlyOpen(t, &msg, "https://bonsai.example.com/planned-works/"+pinching)

		page = owner.Post(t, app.BaseURL+"/planned-works/"+pinching+"/done", url.Values{
			"done_on": {date}, "trees_listed": {"true"}, "trees": {bigJuniper},
		})
		require.Equal(t, "/schedules?show=works&saved=work_done", page.Path)
		plan := owner.Get(t, app.BaseURL+"/planned-works/"+pinching)
		require.Equal(t, http.StatusOK, plan.Status)
		require.Contains(t, plan.Body, `value="`+smallJuniper+`" checked>`)
		require.Contains(t, plan.Body, `value="`+bigJuniper+`">`)
		require.Contains(t, owner.Get(t, app.BaseURL+"/trees/"+bigJuniper).Body, "Pinçat")
		require.Len(t, harness.Messages(t, ntfyURL, topic), 1)
	})
}
