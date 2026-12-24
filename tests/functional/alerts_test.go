//go:build functional

package functional_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/tests/harness"
	"github.com/stretchr/testify/require"
)

func TestAlerts(t *testing.T) {
	t.Parallel()
	t.Run(`Given the owner with a juniper, a pinching planned for today and a wire put on four months ago,
	when the owner opens the alerts, hides and shows again the pinching, does it from the alert and removes the wire,
	then the bell counts them and each alert goes away when it is solved`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL)})
		owner := setUpOwner(t, app)
		juniper := speciesOption(t, owner.Get(t, app.BaseURL+"/trees/new").Body, "Savina pudenta")
		bigJuniper := addTree(t, owner, app, "Savina gran", juniper, "active")
		day := today(t)
		date := func(days int) string { return day.AddDate(0, 0, days).Format(time.DateOnly) }
		wiredOn := day.AddDate(0, -4, 0)
		require.Contains(t, owner.Get(t, app.BaseURL+"/trees").Body, `<span class="bk-bell-count" aria-hidden="true">1</span>`)
		owner.Post(t, app.BaseURL+"/trees/"+bigJuniper+"/usual-works/answer", url.Values{
			"offered": {"14000000-0000-4000-8000-000000000008"}, "answer": {"decline"},
		})

		require.NotContains(t, owner.Get(t, app.BaseURL+"/trees").Body, "bk-bell-count")
		owner.Post(t, app.BaseURL+"/planned-works/new", url.Values{"trees": {bigJuniper}, "kind": {"pinching"}, "on": {date(0)}})
		owner.Post(t, app.BaseURL+"/works/new", url.Values{"trees": {bigJuniper}, "kind": {"wiring_on"}, "on": {wiredOn.Format(time.DateOnly)}})

		page := owner.Get(t, app.BaseURL+"/alerts")
		require.Contains(t, page.Body, `<span class="bk-bell-count" aria-hidden="true">2</span>`)
		require.Contains(t, page.Body, "Avui toca: Pinçat")
		require.Contains(t, page.Body, "Savina gran té filferro des del "+wiredOn.Format("02/01/2006"))
		pinching := fingerprintOf(t, page.Body, "task_due:")

		page = owner.Post(t, app.BaseURL+"/alerts/dismiss", url.Values{"fingerprint": {pinching}})
		require.Equal(t, "/alerts?saved=dismissed", page.Path)
		require.Contains(t, page.Body, `<span class="bk-bell-count" aria-hidden="true">1</span>`)
		require.Contains(t, page.Body, "<summary>Amagats (1)</summary>")
		require.Contains(t, owner.Get(t, app.BaseURL+"/schedules?show=works").Body, "Pinçat")

		page = owner.Post(t, app.BaseURL+"/alerts/restore", url.Values{"fingerprint": {pinching}})
		require.Contains(t, page.Body, `<span class="bk-bell-count" aria-hidden="true">2</span>`)
		planID := strings.Split(pinching, ":")[1]
		page = owner.Post(t, app.BaseURL+"/planned-works/"+planID+"/done", url.Values{"back": {"alerts"}, "done_on": {date(0)}})
		require.Equal(t, "/alerts?saved=work_done", page.Path)
		require.Contains(t, page.Body, "Fet: s&#39;ha apuntat a l&#39;historial.")
		require.NotContains(t, page.Body, "Avui toca: Pinçat")
		require.Contains(t, owner.Get(t, app.BaseURL+"/trees/"+bigJuniper).Body, "Pinçat")

		owner.Post(t, app.BaseURL+"/works/new", url.Values{"trees": {bigJuniper}, "kind": {"wiring_off"}, "on": {date(0)}})
		page = owner.Get(t, app.BaseURL+"/alerts")
		require.Contains(t, page.Body, "No tens cap avís. Tot al dia!")
		require.NotContains(t, page.Body, "bk-bell-count")
	})
}

func fingerprintOf(t *testing.T, body, prefix string) string {
	t.Helper()
	_, after, found := strings.Cut(body, `name="fingerprint" value="`+prefix)
	require.True(t, found)
	value, _, _ := strings.Cut(after, `"`)
	return prefix + value
}

func TestPostponedAlerts(t *testing.T) {
	t.Parallel()
	t.Run(`Given the owner with a reminder for today,
	when it is postponed three times, the threshold is raised in the profile and lowered again, and the reminder is done,
	then the alert follows the number of postponements and the threshold`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL)})
		owner := setUpOwner(t, app)
		day := today(t)
		date := func(days int) string { return day.AddDate(0, 0, days).Format(time.DateOnly) }
		owner.Post(t, app.BaseURL+"/reminders/new", url.Values{"title": {"Comprar akadama"}, "next_on": {date(0)}, "repeat": {"once"}})
		id := strings.Split(fingerprintOf(t, owner.Get(t, app.BaseURL+"/alerts").Body, "task_due:"), ":")[1]
		postpone := func(days int) string {
			return owner.Post(t, app.BaseURL+"/reminders/"+id+"/postpone", url.Values{"back": {"alerts"}, "to": {date(days)}}).Body
		}
		thresholds := func(postponements string) {
			page := owner.Post(t, app.BaseURL+"/profile/alerts", url.Values{
				"postponements": {postponements}, "wire_on_months": {"3"}, "case_quiet_days": {"14"}, "tree_forgotten_days": {"60"}, "tree_no_photo_months": {"6"},
			})
			require.Contains(t, page.Body, "S&#39;han desat els avisos.")
			require.Contains(t, page.Body, `name="postponements" value="`+postponements+`"`)
		}

		require.NotContains(t, postpone(1), "Comprar akadama")
		require.NotContains(t, postpone(2), "Comprar akadama")
		body := postpone(3)
		require.Contains(t, body, "Comprar akadama: ajornat 3 vegades, ara al "+day.AddDate(0, 0, 3).Format("02/01/2006"))
		require.Contains(t, body, `<span class="bk-bell-count" aria-hidden="true">1</span>`)

		thresholds("4")
		require.NotContains(t, owner.Get(t, app.BaseURL+"/alerts").Body, "Comprar akadama")
		thresholds("2")
		require.Contains(t, owner.Get(t, app.BaseURL+"/alerts").Body, "Comprar akadama: ajornat 3 vegades")

		page := owner.Post(t, app.BaseURL+"/reminders/"+id+"/done", url.Values{"back": {"alerts"}, "done_on": {date(0)}})
		require.NotContains(t, page.Body, "Comprar akadama")
	})
}
