//go:build functional

package functional_test

import (
	"net/url"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/tests/harness"
	"github.com/stretchr/testify/require"
)

func TestCaseAdvice(t *testing.T) {
	t.Parallel()
	t.Run(`Given two junipers on a Sulfatodyo rotation and a case of one of them,
	when the case is opened with the reminder and gets a Re-cobre step and a long Duaxo one,
	then the other juniper has a reminder in a week, the copper clashes until it is moved and the Duaxo goes over its limit`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL), Registration: true})
		owner := setUpOwner(t, app)
		juniper := speciesOption(t, owner.Get(t, app.BaseURL+"/trees/new").Body, "Savina pudenta")
		bigJuniper := addTree(t, owner, app, "Savina gran", juniper, "active")
		smallJuniper := addTree(t, owner, app, "Savina petita", juniper, "active")
		day := today(t)
		date := func(days int) string { return day.AddDate(0, 0, days).Format(time.DateOnly) }
		shown := func(days int) string { return day.AddDate(0, 0, days).Format("02/01/2006") }
		form := owner.Get(t, app.BaseURL+"/schedules/new").Body
		sulfatodyo, recobre, duaxo := productOption(t, form, "Sulfatodyo"), productOption(t, form, "Re-cobre"), productOption(t, form, "Duaxo (Compo)")
		owner.Post(t, app.BaseURL+"/schedules/new", url.Values{
			"species": {juniper}, "product": {sulfatodyo}, "method": {"spray"}, "next_on": {date(3)}, "repeat": {"once"},
		})

		page := owner.Post(t, app.BaseURL+"/health/new", url.Values{
			"trees": {bigJuniper}, "noticed_on": {date(0)}, "problem_name": {"Rust"}, "kind": {"fungus"}, "certainty": {"suspected"}, "check_species": {"true"},
		})
		match := openedCase.FindStringSubmatch(page.Path)
		require.NotNil(t, match, page.Path)
		caseID := match[1]
		caseURL := app.BaseURL + "/health/" + caseID
		require.Contains(t, page.Body, `<a href="/trees/`+smallJuniper+`">Savina petita</a>`)
		require.Contains(t, page.Body, "T&#39;ho recordarem el "+shown(7))
		require.Contains(t, owner.Get(t, app.BaseURL+"/schedules?show=reminders").Body, "Mira si altres arbres tenen: Rust")
		reminder := regexp.MustCompile(`/reminders/([0-9a-f-]{36})`).FindStringSubmatch(page.Body)
		require.NotNil(t, reminder)

		owner.Post(t, app.BaseURL+"/reminders/"+reminder[1]+"/done", url.Values{"done_on": {date(0)}})
		require.Contains(t, owner.Get(t, caseURL).Body, "Ho vas mirar el "+shown(0))

		copper := url.Values{"case": {caseID}, "trees": {bigJuniper}, "product": {recobre}, "method": {"spray"}, "next_on": {date(5)}, "repeat": {"once"}}
		page = owner.Post(t, app.BaseURL+"/schedules/new", copper)
		require.Equal(t, "/health/"+caseID+"?saved=step", page.Path)
		require.Contains(t, page.Body, "Xoca amb la rotació")
		require.Contains(t, page.Body, "Sulfatodyo ("+shown(3)+")")
		step := scheduleOf(t, page.Body, "Re-cobre")
		require.Contains(t, owner.Get(t, app.BaseURL+"/schedules/"+step).Body, "Coure i Sofre: cal deixar-hi 7 dies.")
		copper.Set("next_on", date(10))
		page = owner.Post(t, app.BaseURL+"/schedules/"+step, copper)
		require.Equal(t, "/schedules/"+step+"?saved=updated", page.Path)
		require.NotContains(t, page.Body, "Xoca amb la rotació")

		page = owner.Post(t, app.BaseURL+"/schedules/new", url.Values{
			"case": {caseID}, "trees": {bigJuniper}, "product": {duaxo}, "method": {"spray"}, "next_on": {strconv.Itoa(day.Year()+1) + "-02-01"}, "repeat": {"weekly"},
		})
		require.Contains(t, page.Body, "Duaxo, 0 de 4 aplicacions el "+strconv.Itoa(day.Year()+1))
		require.Contains(t, page.Body, "Passa del límit")
	})
}
