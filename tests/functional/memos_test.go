//go:build functional

package functional_test

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/tests/harness"
	"github.com/stretchr/testify/require"
)

var memoLink = regexp.MustCompile(`href="/reminders/([0-9a-f-]{36})`)

func memoOf(t *testing.T, body string) string {
	t.Helper()
	match := memoLink.FindStringSubmatch(body)
	require.NotNil(t, match)
	return match[1]
}

func TestTreeMemo(t *testing.T) {
	t.Parallel()
	t.Run(`Given the owner with a juniper,
	when the owner adds a weekly reminder for it from the tree page and does it today,
	then it shows on the agenda, the calendar and the tree, moves to next week, is listed as done and never goes to the history`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL)})
		owner := setUpOwner(t, app)
		juniper := speciesOption(t, owner.Get(t, app.BaseURL+"/trees/new").Body, "Savina pudenta")
		bigJuniper := addTree(t, owner, app, "Savina gran", juniper, "active")
		day := today(t)
		date := func(days int) string { return day.AddDate(0, 0, days).Format(time.DateOnly) }
		require.Contains(t, owner.Get(t, app.BaseURL+"/trees/"+bigJuniper).Body, `href="/reminders/new?tree=`+bigJuniper)

		page := owner.Post(t, app.BaseURL+"/reminders/new", url.Values{
			"title": {"Mirar les arrels"}, "next_on": {date(0)}, "repeat": {"weekly"}, "trees": {bigJuniper}, "back": {"tree:" + bigJuniper},
			"notes": {"Per sota del test."},
		})
		require.Equal(t, "/trees/"+bigJuniper+"?saved=memo_created", page.Path)
		require.Contains(t, page.Body, "Recordatori afegit.")
		require.Contains(t, page.Body, "Mirar les arrels")
		agenda := owner.Get(t, app.BaseURL+"/schedules?show=reminders").Body
		require.Contains(t, agenda, "Mirar les arrels")
		memoID := memoOf(t, agenda)
		require.Contains(t, owner.Get(t, app.BaseURL+"/schedules/calendar").Body, "bk-calendar-memo")
		require.Contains(t, owner.Get(t, app.BaseURL+"/trees/"+bigJuniper).Body, `bk-calendar-memo" href="/reminders/`+memoID+`"`)

		page = owner.Post(t, app.BaseURL+"/reminders/"+memoID+"/done", url.Values{"done_on": {date(0)}})
		require.Equal(t, "/schedules?show=reminders&saved=memo_done", page.Path)
		require.Contains(t, page.Body, "Recordatori fet.")
		require.Contains(t, page.Body, `action="/reminders/done/`)
		require.Contains(t, owner.Get(t, app.BaseURL+"/reminders/"+memoID).Body, `name="next_on" value="`+date(7)+`"`)
		require.NotContains(t, owner.Get(t, app.BaseURL+"/applications").Body, "Mirar les arrels")

		page = owner.Post(t, app.BaseURL+"/reminders/"+memoID+"/delete", url.Values{})
		require.Equal(t, "/schedules?show=reminders&saved=memo_deleted", page.Path)
		require.NotContains(t, page.Body, `href="/reminders/`+memoID)
		require.Contains(t, page.Body, "Per sota del test.")
		treePage := owner.Get(t, app.BaseURL+"/trees/"+bigJuniper).Body
		require.NotContains(t, treePage, `href="/reminders/`+memoID)
		require.Contains(t, treePage, `bk-calendar-done bk-calendar-memo" href="/schedules?show=reminders#done-reminders"`)
	})
}

func TestCaseMemo(t *testing.T) {
	t.Parallel()
	t.Run(`Given a pine with yellow tips in an open case and another tree,
	when the owner adds a reminder from the case for the other tree, then for the pine, and closes the case,
	then only the pine is accepted, the reminder shows on the case and closing the case deletes it`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL)})
		owner := setUpOwner(t, app)
		juniper := speciesOption(t, owner.Get(t, app.BaseURL+"/trees/new").Body, "Savina pudenta")
		pine := addTree(t, owner, app, "Pi", juniper, "active")
		other := addTree(t, owner, app, "Savina", juniper, "active")
		day := today(t)
		date := func(days int) string { return day.AddDate(0, 0, days).Format(time.DateOnly) }
		page := owner.Post(t, app.BaseURL+"/health/new", url.Values{
			"trees": {pine}, "noticed_on": {date(-10)}, "symptoms": {"Yellow tips."}, "problem_name": {"Puntes grogues"}, "kind": {"abiotic"}, "certainty": {"suspected"},
		})
		match := openedCase.FindStringSubmatch(page.Path)
		require.NotNil(t, match, page.Path)
		caseID := match[1]
		require.Contains(t, page.Body, `href="/reminders/new?case=`+caseID)

		form := owner.Get(t, app.BaseURL+"/reminders/new?case="+caseID).Body
		require.NotContains(t, form, `value="`+other+`"`)
		page = owner.Post(t, app.BaseURL+"/reminders/new", url.Values{
			"case": {caseID}, "back": {"case"}, "title": {"Inspecció"}, "next_on": {date(60)}, "repeat": {"once"}, "trees": {other},
		})
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		page = owner.Post(t, app.BaseURL+"/reminders/new", url.Values{
			"case": {caseID}, "back": {"case"}, "title": {"Inspecció"}, "next_on": {date(60)}, "repeat": {"once"}, "trees": {pine},
			"notes": {"Better or not before the transplant?"},
		})
		require.Equal(t, "/health/"+caseID+"?saved=memo_created", page.Path)
		require.Contains(t, page.Body, "Better or not before the transplant?")
		require.Contains(t, owner.Get(t, app.BaseURL+"/schedules?show=reminders").Body, "Better or not before the transplant?")

		page = owner.Post(t, app.BaseURL+"/health/"+caseID+"/close", url.Values{"closed_on": {date(0)}, "result-" + pine: {"improved"}})
		require.Equal(t, "/health/"+caseID+"?saved=closed", page.Path)
		require.NotContains(t, owner.Get(t, app.BaseURL+"/schedules?show=reminders").Body, "Better or not before the transplant?")
	})
}

func TestMemoAlert(t *testing.T) {
	t.Parallel()
	t.Run(`Given the owner with a reminder for today without trees,
	when the owner opens the alerts and does it from the alert,
	then the alert shows with its title and goes away once it is done`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL)})
		owner := setUpOwner(t, app)
		day := today(t).Format(time.DateOnly)
		page := owner.Post(t, app.BaseURL+"/reminders/new", url.Values{"title": {"Comprar akadama"}, "next_on": {day}, "repeat": {"once"}})
		require.Equal(t, "/schedules?show=reminders&saved=memo_created", page.Path)

		page = owner.Get(t, app.BaseURL+"/alerts")
		require.Contains(t, page.Body, "Avui toca: Comprar akadama")
		memoID := strings.TrimPrefix(fingerprintOf(t, page.Body, "task_due:"), "task_due:")
		memoID, _, _ = strings.Cut(memoID, ":")
		require.Contains(t, page.Body, `action="/reminders/`+memoID+`/done"`)

		page = owner.Post(t, app.BaseURL+"/reminders/"+memoID+"/done", url.Values{"back": {"alerts"}, "done_on": {day}})
		require.Equal(t, "/alerts?saved=memo_done", page.Path)
		require.NotContains(t, page.Body, "Avui toca: Comprar akadama")
		require.Contains(t, owner.Get(t, app.BaseURL+"/schedules?show=reminders").Body, "Comprar akadama")
	})
}
