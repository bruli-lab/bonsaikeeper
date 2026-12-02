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

func scheduleOf(t *testing.T, body, product string) string {
	t.Helper()
	match := regexp.MustCompile(`href="/schedules/([0-9a-f-]{36})">` + regexp.QuoteMeta(product) + `<`).FindStringSubmatch(body)
	require.NotNil(t, match, product)
	return match[1]
}

func groupOf(body, key string) string {
	start := strings.Index(body, `id="group-`+key+`"`)
	if start < 0 {
		return ""
	}
	end := strings.Index(body[start:], "</section>")
	return body[start : start+end]
}

func TestSchedules(t *testing.T) {
	t.Parallel()
	t.Run(`Given the owner with junipers and a wild olive, and a member,
	when the owner schedules products, marks them as done, postpones, pauses and deletes them,
	then the history gets the active trees of each day and the next date keeps the rhythm of the scheduled date`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL), Registration: true})
		owner := setUpOwner(t, app)
		anna := harness.NewBrowser(t)
		anna.Post(t, app.BaseURL+"/register", url.Values{"name": {"Anna"}, "email": {"anna@example.com"}, "password": {ownerPassword}})
		form := owner.Get(t, app.BaseURL+"/trees/new").Body
		juniper, olive := speciesOption(t, form, "Savina pudenta"), speciesOption(t, form, "Ullastre")
		bigJuniper := addTree(t, owner, app, "Savina gran", juniper, "active")
		balconyOlive := addTree(t, owner, app, "Ullastre del balcó", olive, "active")
		day := today(t)
		date := func(days int) string { return day.AddDate(0, 0, days).Format(time.DateOnly) }

		page := owner.Get(t, app.BaseURL+"/schedules")
		require.Contains(t, page.Body, "Encara no has programat cap aplicació.")
		page = owner.Get(t, app.BaseURL+"/schedules/new?species="+juniper)
		calcium, sulfatodyo := productOption(t, page.Body, "Calci"), productOption(t, page.Body, "Sulfatodyo")
		page = owner.Post(t, app.BaseURL+"/schedules/new", url.Values{
			"product": {calcium}, "method": {"watering"}, "species": {juniper}, "next_on": {date(-1)}, "repeat": {"custom"}, "unit": {"week"}, "every": {"0"},
		})
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		require.Contains(t, page.Body, "Revisa la repetició: cada quant es repeteix (entre 1 i 99) i que encaixi amb la data.")
		page = owner.Post(t, app.BaseURL+"/schedules/new", url.Values{
			"product": {calcium}, "method": {"watering"}, "dose": {"43 ml"}, "species": {juniper}, "next_on": {date(-1)}, "repeat": {"weekly"},
		})
		require.Equal(t, "/schedules?saved=created", page.Path)
		require.Contains(t, groupOf(page.Body, "overdue"), "Calci")
		require.Contains(t, page.Body, "Cada setmana")
		calciumSchedule := scheduleOf(t, page.Body, "Calci")
		scheduleURL := app.BaseURL + "/schedules/" + calciumSchedule

		require.Equal(t, http.StatusNotFound, anna.Get(t, scheduleURL).Status)
		require.Equal(t, http.StatusNotFound, anna.Post(t, scheduleURL+"/done", url.Values{"done_on": {date(0)}}).Status)
		require.NotContains(t, anna.Get(t, app.BaseURL+"/schedules").Body, "Calci")

		page = owner.Post(t, scheduleURL+"/done", url.Values{"done_on": {date(0)}, "back": {"agenda"}})
		require.Equal(t, "/schedules?saved=done", page.Path)
		require.Contains(t, groupOf(page.Body, "upcoming"), `<time datetime="`+date(6)+`">`)
		history := owner.Get(t, app.BaseURL+"/applications").Body
		require.Contains(t, history, "Calci")
		require.Contains(t, history, "Arbres (1)")

		newJuniper := addTree(t, owner, app, "Savina nova", juniper, "active")
		page = owner.Post(t, scheduleURL+"/postpone", url.Values{"to": {date(-1)}})
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		require.Contains(t, page.Body, "Per ajornar-la, no pot ser anterior a avui.")
		page = owner.Post(t, scheduleURL+"/postpone", url.Values{"to": {date(1)}, "back": {"tree:" + newJuniper}})
		require.Equal(t, "/trees/"+newJuniper+"?saved=postponed", page.Path)
		require.Contains(t, page.Body, "Properes aplicacions")
		require.Contains(t, page.Body, `<time datetime="`+date(1)+`">`)
		require.Contains(t, page.Body, `<span class="bk-postponed">ajornada</span>`)
		page = owner.Post(t, scheduleURL+"/done", url.Values{"done_on": {date(0)}, "back": {"schedule"}})
		require.Equal(t, "/schedules/"+calciumSchedule+"?saved=done", page.Path)
		require.Contains(t, page.Body, `name="next_on" value="`+date(13)+`"`)
		require.NotContains(t, page.Body, "bk-postponed")
		page = owner.Get(t, app.BaseURL+"/trees/"+newJuniper)
		require.Contains(t, treeApplications(page.Body), "Calci")

		page = owner.Get(t, scheduleURL)
		require.Contains(t, page.Body, "Arbres que la reben (2)")
		require.Contains(t, page.Body, `id="done-tree-`+bigJuniper+`" value="`+bigJuniper+`" checked>`)
		page = owner.Post(t, scheduleURL+"/done", url.Values{"done_on": {date(0)}, "back": {"schedule"}, "trees_listed": {"true"}})
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		require.Contains(t, page.Body, "Deixa marcat com a mínim un dels arbres de la llista.")
		page = owner.Post(t, scheduleURL+"/done", url.Values{"done_on": {date(0)}, "back": {"schedule"}, "trees_listed": {"true"}, "trees": {newJuniper}})
		require.Equal(t, "/schedules/"+calciumSchedule+"?saved=done", page.Path)
		require.Contains(t, treeApplications(owner.Get(t, app.BaseURL+"/trees/"+bigJuniper).Body), `Aplicacions <span class="bk-count">2</span>`)
		require.Contains(t, treeApplications(owner.Get(t, app.BaseURL+"/trees/"+newJuniper).Body), `Aplicacions <span class="bk-count">2</span>`)

		page = owner.Post(t, app.BaseURL+"/applications/new", url.Values{
			"applied_on": {date(0)}, "product": {sulfatodyo}, "method": {"spray"}, "species": {olive}, "repeat": {"monthly_day"},
		})
		require.Equal(t, "/schedules?saved=repeats", page.Path)
		require.Contains(t, groupOf(page.Body, "upcoming"), "Sulfatodyo")
		require.Contains(t, page.Body, "Cada mes")
		sulfatodyoSchedule := scheduleOf(t, page.Body, "Sulfatodyo")
		require.Contains(t, owner.Get(t, app.BaseURL+"/applications?tree="+balconyOlive).Body, "Sulfatodyo")

		page = owner.Post(t, app.BaseURL+"/schedules/"+sulfatodyoSchedule+"/pause", url.Values{"back": {"agenda"}})
		require.Equal(t, "/schedules?saved=paused", page.Path)
		require.Contains(t, groupOf(page.Body, "paused"), "Sulfatodyo")
		require.NotContains(t, owner.Get(t, app.BaseURL+"/trees/"+balconyOlive).Body, "/schedules/"+sulfatodyoSchedule+"/done")
		page = owner.Post(t, app.BaseURL+"/schedules/"+sulfatodyoSchedule+"/resume", url.Values{})
		require.Contains(t, groupOf(page.Body, "upcoming"), "Sulfatodyo")

		page = owner.Post(t, app.BaseURL+"/schedules/new", url.Values{
			"product": {sulfatodyo}, "method": {"spray"}, "species": {olive}, "next_on": {date(0)}, "repeat": {"once"},
		})
		once := scheduleOf(t, groupOf(page.Body, "today"), "Sulfatodyo")
		page = owner.Post(t, app.BaseURL+"/schedules/"+once+"/done", url.Values{"done_on": {date(0)}, "once": {"true"}})
		require.Equal(t, "/schedules?saved=finished", page.Path)
		require.Empty(t, groupOf(page.Body, "today"))
		require.Equal(t, http.StatusNotFound, owner.Get(t, app.BaseURL+"/schedules/"+once).Status)

		page = owner.Post(t, app.BaseURL+"/schedules/new", url.Values{
			"product": {sulfatodyo}, "method": {"spray"}, "species": {olive}, "next_on": {date(0)},
			"repeat": {"custom"}, "unit": {"day"}, "every": {"1"}, "ends": {"after"}, "count": {"2"},
		})
		require.Contains(t, page.Body, "Cada dia, 2 vegades")
		twice := scheduleOf(t, groupOf(page.Body, "today"), "Sulfatodyo")
		page = owner.Post(t, app.BaseURL+"/schedules/"+twice+"/done", url.Values{"done_on": {date(0)}, "back": {"agenda"}})
		require.Equal(t, "/schedules?saved=done", page.Path)
		require.Contains(t, groupOf(page.Body, "upcoming"), `<time datetime="`+date(1)+`">`)
		page = owner.Post(t, app.BaseURL+"/schedules/"+twice+"/done", url.Values{"done_on": {date(0)}, "back": {"agenda"}})
		require.Equal(t, "/schedules?saved=finished", page.Path)
		require.Equal(t, http.StatusNotFound, owner.Get(t, app.BaseURL+"/schedules/"+twice).Status)

		page = owner.Post(t, app.BaseURL+"/schedules/new", url.Values{
			"product": {sulfatodyo}, "method": {"spray"}, "species": {olive}, "next_on": {date(0)},
			"repeat": {"custom"}, "unit": {"week"}, "every": {"4"}, "ends": {"season"}, "season_end": {date(0)},
		})
		require.Contains(t, page.Body, "Cada 4 setmanes, cada any del")
		seasonal := scheduleOf(t, groupOf(page.Body, "today"), "Sulfatodyo")
		page = owner.Post(t, app.BaseURL+"/schedules/"+seasonal+"/done", url.Values{"done_on": {date(0)}, "back": {"agenda"}})
		require.Equal(t, "/schedules?saved=done", page.Path)
		require.Contains(t, groupOf(page.Body, "upcoming"), `<time datetime="`+day.AddDate(1, 0, 0).Format(time.DateOnly)+`">`)
		nextYear := day.AddDate(1, 0, 0)
		detail := owner.Get(t, app.BaseURL+"/schedules/"+seasonal)
		require.Contains(t, detail.Body, "Properes dates")
		require.Contains(t, detail.Body, `<ol class="bk-upcoming-list"><li>`+nextYear.Format("02/01/2006")+`</li>`)
		calendar := owner.Get(t, app.BaseURL+"/schedules/calendar?month="+nextYear.Format("2006-01")+"&product="+sulfatodyo)
		require.Contains(t, calendar.Body, `<a class="bk-calendar-entry bk-calendar-planned" href="/schedules/`+seasonal+`"`)
		calendar = owner.Get(t, app.BaseURL+"/schedules/calendar?product="+sulfatodyo)
		require.Contains(t, calendar.Body, `<a class="bk-calendar-entry bk-calendar-done" href="/applications/`)
		require.NotContains(t, calendar.Body, `href="/schedules/`+calciumSchedule+`"`)
		filtered := owner.Get(t, app.BaseURL+"/schedules?product="+sulfatodyo)
		require.Contains(t, filtered.Body, `href="/schedules/`+seasonal+`"`)
		require.NotContains(t, filtered.Body, `href="/schedules/`+calciumSchedule+`"`)
		owner.Post(t, app.BaseURL+"/schedules/"+seasonal+"/delete", url.Values{})
		require.Equal(t, http.StatusNotFound, owner.Get(t, app.BaseURL+"/schedules/"+seasonal).Status)

		page = owner.Post(t, scheduleURL, url.Values{
			"product": {calcium}, "method": {"watering"}, "species": {juniper, olive}, "next_on": {date(13)}, "repeat": {"biweekly"},
		})
		require.Equal(t, "/schedules/"+calciumSchedule+"?saved=updated", page.Path)
		require.Contains(t, page.Body, "Cada 2 setmanes")
		require.Contains(t, page.Body, "Arbres (3)")

		page = owner.Post(t, scheduleURL+"/delete", url.Values{})
		require.Equal(t, "/schedules?saved=deleted", page.Path)
		require.NotContains(t, page.Body, "Calci")
		require.Contains(t, owner.Get(t, app.BaseURL+"/applications").Body, "Calci")
	})
}
