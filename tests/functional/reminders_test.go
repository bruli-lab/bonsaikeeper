//go:build functional

package functional_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/tests/harness"
	"github.com/stretchr/testify/require"
)

const reminderDelay = 8 * time.Second

func reminderEnv(actionsTopic string) []string {
	return []string{
		"NTFY_URL=" + ntfyURL, "NTFY_USER=bonsai", "NTFY_PASSWORD=secret", "NTFY_ACTIONS_TOPIC=" + actionsTopic,
		"REMINDER_TICK=200ms", "PUBLIC_URL=https://bonsai.example.com",
	}
}

func TestReminders(t *testing.T) {
	t.Parallel()
	t.Run(`Given the owner with reminders on ntfy and two applications due today,
	when the reminder time comes and the owner presses Fet on one and Demà on the other,
	then the first one moves to its next date with the application in the history, the second one is postponed to tomorrow
	and replaying the actions after a restart changes nothing`, func(t *testing.T) {
		t.Parallel()
		day := today(t)
		at := day.Add(reminderDelay)
		if at.Day() != day.Day() {
			t.Skip("too close to midnight")
		}
		date := func(days int) string { return day.AddDate(0, 0, days).Format(time.DateOnly) }
		topic, actionsTopic := harness.Topic(), harness.Topic()
		database := harness.NewDatabase(t, adminURL)
		app := harness.Start(t, &harness.Options{DatabaseURL: database, Env: reminderEnv(actionsTopic)})
		owner := setUpOwner(t, app)
		juniper := speciesOption(t, owner.Get(t, app.BaseURL+"/trees/new").Body, "Savina pudenta")
		addTree(t, owner, app, "Savina gran", juniper, "active")
		form := owner.Get(t, app.BaseURL+"/schedules/new?species="+juniper).Body
		for _, product := range []string{"Calci", "Sulfatodyo"} {
			page := owner.Post(t, app.BaseURL+"/schedules/new", url.Values{
				"product": {productOption(t, form, product)}, "method": {"spray"}, "species": {juniper}, "next_on": {date(0)}, "repeat": {"weekly"},
			})
			require.Equal(t, "/schedules?saved=created", page.Path)
		}
		page := owner.Get(t, app.BaseURL+"/schedules")
		calcium, sulfatodyo := scheduleOf(t, page.Body, "Calci"), scheduleOf(t, page.Body, "Sulfatodyo")

		page = owner.Post(t, app.BaseURL+"/profile/reminders", url.Values{"ntfy_topic": {topic}, "reminders_at": {at.Format("15:04:05")}})
		require.Equal(t, "/profile?saved=reminders", page.Path)
		require.Contains(t, page.Body, `value="`+topic+`"`)
		require.Empty(t, harness.Messages(t, ntfyURL, topic))

		calciumMsg := harness.WaitForMessage(t, ntfyURL, topic, func(m harness.Message) bool { return m.Title == "🌱 Calci" })
		sulfatodyoMsg := harness.WaitForMessage(t, ntfyURL, topic, func(m harness.Message) bool { return m.Title == "🌱 Sulfatodyo" })
		require.Contains(t, calciumMsg.Message, "Espècies: Savina pudenta")
		require.Contains(t, calciumMsg.Message, "Arbres: Savina gran")
		require.Contains(t, calciumMsg.Message, "_Programada per al "+day.Format("02/01/2006")+"_")
		require.Equal(t, "https://bonsai.example.com/schedules/"+calcium, calciumMsg.Click)
		harness.PressButton(t, &calciumMsg, "Fet")
		harness.PressButton(t, &sulfatodyoMsg, "Demà")

		require.Eventually(t, func() bool {
			agenda := owner.Get(t, app.BaseURL+"/schedules").Body
			return strings.Contains(agenda, `href="/schedules/`+calcium+`"`) &&
				strings.Contains(owner.Get(t, app.BaseURL+"/schedules/"+calcium).Body, `name="next_on" value="`+date(7)+`"`) &&
				strings.Contains(owner.Get(t, app.BaseURL+"/schedules/"+sulfatodyo).Body, `name="next_on" value="`+date(1)+`"`)
		}, 10*time.Second, 200*time.Millisecond)
		require.Contains(t, owner.Get(t, app.BaseURL+"/applications").Body, "Calci")
		time.Sleep(time.Second)
		require.Len(t, harness.Messages(t, ntfyURL, topic), 2)

		require.Zero(t, app.Stop())
		restarted := harness.Start(t, &harness.Options{DatabaseURL: database, Env: reminderEnv(actionsTopic)})
		browser, _ := logIn(t, restarted, ownerPassword)
		require.Eventually(t, func() bool {
			return strings.Contains(restarted.Logs(), "Skipping action")
		}, 10*time.Second, 200*time.Millisecond)
		require.Contains(t, browser.Get(t, restarted.BaseURL+"/schedules/"+calcium).Body, `name="next_on" value="`+date(7)+`"`)
		require.Contains(t, browser.Get(t, restarted.BaseURL+"/schedules/"+sulfatodyo).Body, `name="next_on" value="`+date(1)+`"`)
		require.Equal(t, 1, strings.Count(browser.Get(t, restarted.BaseURL+"/applications").Body, `class="bk-application-title"`))
	})
}

func TestWorkReminders(t *testing.T) {
	t.Parallel()
	t.Run(`Given the owner with reminders on ntfy, a pinching planned today for two trees and a transplant planned today,
	when the reminder time comes and the owner presses Fet on the pinching and Demà on the transplant,
	then both trees get the pinching in their history, the transplant moves to tomorrow
	and replaying the actions after a restart changes nothing`, func(t *testing.T) {
		t.Parallel()
		day := today(t)
		at := day.Add(reminderDelay)
		if at.Day() != day.Day() {
			t.Skip("too close to midnight")
		}
		date := func(days int) string { return day.AddDate(0, 0, days).Format(time.DateOnly) }
		topic, actionsTopic := harness.Topic(), harness.Topic()
		database := harness.NewDatabase(t, adminURL)
		app := harness.Start(t, &harness.Options{DatabaseURL: database, Env: reminderEnv(actionsTopic)})
		owner := setUpOwner(t, app)
		juniper := speciesOption(t, owner.Get(t, app.BaseURL+"/trees/new").Body, "Savina pudenta")
		bigJuniper := addTree(t, owner, app, "Savina gran", juniper, "active")
		smallJuniper := addTree(t, owner, app, "Savina petita", juniper, "active")
		plan := func(kind string, trees ...string) string {
			page := owner.Post(t, app.BaseURL+"/planned-works/new", url.Values{"trees": trees, "kind": {kind}, "on": {date(0)}, "notes": {"Before the sun."}})
			require.Equal(t, "/schedules?show=works&saved=planned", page.Path)
			match := plannedWorkLink.FindAllStringSubmatch(page.Body, -1)
			require.NotEmpty(t, match)
			return match[len(match)-1][1]
		}
		pinching := plan("pinching", bigJuniper, smallJuniper)
		transplant := plan("transplant", smallJuniper)
		require.NotEqual(t, pinching, transplant)

		page := owner.Post(t, app.BaseURL+"/profile/reminders", url.Values{"ntfy_topic": {topic}, "reminders_at": {at.Format("15:04:05")}})
		require.Equal(t, "/profile?saved=reminders", page.Path)
		require.Empty(t, harness.Messages(t, ntfyURL, topic))

		pinchingMsg := harness.WaitForMessage(t, ntfyURL, topic, func(m harness.Message) bool { return m.Title == "🌱 Pinçat" })
		transplantMsg := harness.WaitForMessage(t, ntfyURL, topic, func(m harness.Message) bool { return m.Title == "🌱 Trasplantament" })
		require.Contains(t, pinchingMsg.Message, "**Treball**")
		require.Contains(t, pinchingMsg.Message, "Savina gran")
		require.Contains(t, pinchingMsg.Message, "Savina petita")
		require.Contains(t, pinchingMsg.Message, "Before the sun.")
		require.Contains(t, pinchingMsg.Message, "_Planificat per al "+day.Format("02/01/2006")+"_")
		require.Equal(t, "https://bonsai.example.com/planned-works/"+pinching, pinchingMsg.Click)
		harness.PressButton(t, &pinchingMsg, "Fet")
		harness.PressButton(t, &transplantMsg, "Demà")

		transplantURL := app.BaseURL + "/planned-works/" + transplant
		require.Eventually(t, func() bool {
			return owner.Get(t, app.BaseURL+"/planned-works/"+pinching).Status == http.StatusNotFound &&
				strings.Contains(owner.Get(t, transplantURL).Body, `name="on" value="`+date(1)+`"`)
		}, 10*time.Second, 200*time.Millisecond)
		require.Contains(t, owner.Get(t, app.BaseURL+"/trees/"+bigJuniper).Body, "Pinçat")
		require.Contains(t, owner.Get(t, app.BaseURL+"/trees/"+smallJuniper).Body, "Pinçat")
		require.Equal(t, 2, strings.Count(owner.Get(t, app.BaseURL+"/applications").Body, `class="bk-application-title"`))
		time.Sleep(time.Second)
		require.Len(t, harness.Messages(t, ntfyURL, topic), 2)

		require.Zero(t, app.Stop())
		restarted := harness.Start(t, &harness.Options{DatabaseURL: database, Env: reminderEnv(actionsTopic)})
		browser, _ := logIn(t, restarted, ownerPassword)
		require.Eventually(t, func() bool {
			return strings.Count(restarted.Logs(), "Skipping action") >= 2
		}, 10*time.Second, 200*time.Millisecond)
		require.Contains(t, browser.Get(t, restarted.BaseURL+"/planned-works/"+transplant).Body, `name="on" value="`+date(1)+`"`)
		require.Equal(t, 2, strings.Count(browser.Get(t, restarted.BaseURL+"/applications").Body, `class="bk-application-title"`))
	})
}
