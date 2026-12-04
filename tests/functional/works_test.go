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

var plannedWorkLink = regexp.MustCompile(`href="/planned-works/([0-9a-f-]{36})\?back=`)

func TestTreeWork(t *testing.T) {
	t.Parallel()
	t.Run(`Given the owner with a juniper and an olive and a member,
	when the owner logs a pruning, plans a transplant, postpones it, does it and sells the olive with a planned work,
	then the works show on the tree page, the agenda, the calendar and the works tab, and the member sees none of it`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL), Registration: true})
		owner := setUpOwner(t, app)
		anna := harness.NewBrowser(t)
		anna.Post(t, app.BaseURL+"/register", url.Values{"name": {"Anna"}, "email": {"anna@example.com"}, "password": {ownerPassword}})
		juniper := speciesOption(t, owner.Get(t, app.BaseURL+"/trees/new").Body, "Savina pudenta")
		bigJuniper := addTree(t, owner, app, "Savina gran", juniper, "active")
		olive := addTree(t, owner, app, "Ullastre", juniper, "active")
		day := today(t)
		date := func(days int) string { return day.AddDate(0, 0, days).Format(time.DateOnly) }
		treeURL := app.BaseURL + "/trees/" + bigJuniper

		page := owner.Post(t, app.BaseURL+"/works/new", url.Values{"trees": {bigJuniper}, "kind": {"maintenance_pruning"}, "on": {date(1)}})
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		require.Contains(t, page.Body, "que no sigui futura")
		page = owner.Post(t, app.BaseURL+"/works/new", url.Values{
			"trees": {bigJuniper}, "kind": {"maintenance_pruning"}, "on": {date(-2)}, "notes": {"Long shoots."}, "back": {"tree:" + bigJuniper},
		})
		require.Equal(t, "/trees/"+bigJuniper+"?saved=work_logged", page.Path)
		require.Contains(t, page.Body, "S&#39;ha registrat el treball.")
		require.Contains(t, page.Body, "Poda de manteniment")
		require.Contains(t, page.Body, "Long shoots.")
		require.Equal(t, http.StatusUnprocessableEntity, anna.Post(t, app.BaseURL+"/works/new", url.Values{
			"trees": {bigJuniper}, "kind": {"pinching"}, "on": {date(0)},
		}).Status)

		page = owner.Post(t, app.BaseURL+"/planned-works/new", url.Values{"trees": {bigJuniper}, "kind": {"transplant"}, "on": {date(-1)}})
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		require.Contains(t, page.Body, "a partir d&#39;avui")
		page = owner.Post(t, app.BaseURL+"/planned-works/new", url.Values{
			"trees": {bigJuniper}, "kind": {"transplant"}, "on": {date(0)}, "notes": {"Bigger pot."}, "back": {"agenda"},
		})
		require.Equal(t, "/schedules?show=works&saved=planned", page.Path)
		require.Contains(t, page.Body, "Trasplantament")
		require.Contains(t, page.Body, `<span class="bk-work-chip">`)
		match := plannedWorkLink.FindStringSubmatch(page.Body)
		require.NotNil(t, match)
		plannedURL := app.BaseURL + "/planned-works/" + match[1]
		require.Equal(t, http.StatusNotFound, anna.Get(t, plannedURL).Status)
		require.NotContains(t, anna.Get(t, app.BaseURL+"/schedules").Body, "Trasplantament")
		require.Contains(t, owner.Get(t, app.BaseURL+"/").Body, "Trasplantament")
		calendar := owner.Get(t, app.BaseURL+"/schedules/calendar?month="+day.Format("2006-01")).Body
		require.Contains(t, calendar, `href="/planned-works/`+match[1]+`"`)
		require.Contains(t, calendar, "Trasplantament · Savina gran")

		page = owner.Post(t, plannedURL+"/postpone", url.Values{"to": {date(1)}, "back": {"tree:" + bigJuniper}})
		require.Equal(t, "/trees/"+bigJuniper+"?saved=work_postponed", page.Path)
		require.Contains(t, page.Body, "S&#39;ha ajornat el treball.")
		require.Contains(t, owner.Get(t, plannedURL).Body, `value="`+date(1)+`"`)

		page = owner.Post(t, plannedURL+"/done", url.Values{"done_on": {date(0)}, "back": {"tree:" + bigJuniper}})
		require.Equal(t, "/trees/"+bigJuniper+"?saved=work_done", page.Path)
		require.Contains(t, page.Body, "Bigger pot.")
		require.NotContains(t, page.Body, `action="/planned-works/`+match[1]+`/done"`)
		require.Equal(t, http.StatusNotFound, owner.Get(t, plannedURL).Status)
		require.NotContains(t, owner.Get(t, app.BaseURL+"/schedules").Body, "Trasplantament")

		works := owner.Get(t, app.BaseURL+"/works")
		require.Equal(t, "/applications?what=works", works.Path)
		require.Contains(t, works.Body, "2 registres")
		require.Contains(t, works.Body, "Trasplantament")
		require.Contains(t, owner.Get(t, app.BaseURL+"/applications").Body, "2 registres")
		require.Contains(t, owner.Get(t, app.BaseURL+"/applications?what=transplant").Body, "1 registres")
		require.Contains(t, anna.Get(t, app.BaseURL+"/applications").Body, "Encara no has apuntat cap aplicació ni cap treball.")

		page = owner.Post(t, app.BaseURL+"/planned-works/new", url.Values{"trees": {olive}, "kind": {"structural_pruning"}, "on": {date(30)}})
		require.Equal(t, "/schedules?show=works&saved=planned", page.Path)
		require.Contains(t, page.Body, "Poda d&#39;estructura")
		owner.Post(t, app.BaseURL+"/trees/"+olive+"/edit", url.Values{"name": {"Ullastre"}, "species": {juniper}, "source": {"nursery"}, "status": {"sold"}})
		require.NotContains(t, owner.Get(t, app.BaseURL+"/schedules").Body, "Poda d&#39;estructura")
		page = owner.Post(t, app.BaseURL+"/planned-works/new", url.Values{"trees": {olive}, "kind": {"structural_pruning"}, "on": {date(30)}})
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		require.Contains(t, page.Body, "arbres actius")

		history := owner.Get(t, app.BaseURL+"/applications").Body
		owner.Post(t, treeURL+"/delete", url.Values{})
		require.Equal(t, http.StatusNotFound, owner.Get(t, treeURL).Status)
		require.NotContains(t, owner.Get(t, app.BaseURL+"/trees").Body, treeURL[len(app.BaseURL):])
		require.NotZero(t, strings.Count(history, "bk-work-chip"))
		require.Equal(t, strings.Count(history, "bk-work-chip"), strings.Count(owner.Get(t, app.BaseURL+"/applications").Body, "bk-work-chip"))
	})
}

func TestCaseWork(t *testing.T) {
	t.Parallel()
	t.Run(`Given a pine with yellow tips in an open case,
	when the owner plans an inspection from the case, does a second one and closes the case with a third one pending,
	then the inspections show on the case, the agenda and the tree, the done one stays and closing drops the pending one`, func(t *testing.T) {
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
		caseURL := app.BaseURL + "/health/" + caseID

		form := owner.Get(t, app.BaseURL+"/planned-works/new?case="+caseID).Body
		require.Contains(t, form, `<option value="inspection" selected>Inspecció</option>`)
		require.NotContains(t, form, `<option value="`+other+`"`)
		page = owner.Post(t, app.BaseURL+"/planned-works/new", url.Values{
			"case": {caseID}, "back": {"case"}, "trees": {other}, "kind": {"inspection"}, "on": {date(90)},
		})
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		page = owner.Post(t, app.BaseURL+"/planned-works/new", url.Values{
			"case": {caseID}, "back": {"case"}, "trees": {pine}, "kind": {"inspection"}, "on": {date(90)}, "notes": {"Before the transplant: better or not?"},
		})
		require.Equal(t, "/health/"+caseID+"?saved=planned", page.Path)
		require.Contains(t, page.Body, "Before the transplant: better or not?")
		require.Contains(t, page.Body, "També s&#39;esborraran els treballs planificats del cas (1).")
		require.Contains(t, owner.Get(t, app.BaseURL+"/trees/"+pine).Body, `<a class="bk-treatment-chip" href="/health/`+caseID+`">`)

		page = owner.Post(t, app.BaseURL+"/planned-works/new", url.Values{"case": {caseID}, "back": {"case"}, "trees": {pine}, "kind": {"inspection"}, "on": {date(0)}})
		require.Equal(t, "/health/"+caseID+"?saved=planned", page.Path)
		agenda := owner.Get(t, app.BaseURL+"/schedules").Body
		require.Contains(t, agenda, "Inspecció")
		today := plannedWorkLink.FindStringSubmatch(page.Body)
		require.NotNil(t, today)
		page = owner.Post(t, app.BaseURL+"/planned-works/"+today[1]+"/done", url.Values{"back": {"case"}})
		require.Equal(t, "/health/"+caseID+"?saved=work_done", page.Path)
		require.Contains(t, page.Body, "S&#39;ha registrat el treball a l&#39;historial de l&#39;arbre.")
		require.Contains(t, page.Body, `href="/works/`)

		page = owner.Post(t, caseURL+"/close", url.Values{"closed_on": {date(0)}, "result-" + pine: {"improved"}})
		require.Equal(t, "/health/"+caseID+"?saved=closed", page.Path)
		require.NotContains(t, owner.Get(t, app.BaseURL+"/schedules").Body, "Inspecció")
		require.Contains(t, owner.Get(t, app.BaseURL+"/applications?what=inspection").Body, "1 registres")
		require.Contains(t, owner.Get(t, caseURL).Body, `href="/works/`)
		require.Equal(t, "/health/"+caseID, owner.Get(t, app.BaseURL+"/planned-works/new?case="+caseID).Path)
	})
}

func TestPlannedWorkForSeveralTrees(t *testing.T) {
	t.Parallel()
	t.Run(`Given three junipers,
	when the owner plans a transplant for all three, does it for one, takes another out of the plan and sells the last one,
	then each step keeps the rest pending and the plan goes away when no tree is left`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL)})
		owner := setUpOwner(t, app)
		juniper := speciesOption(t, owner.Get(t, app.BaseURL+"/trees/new").Body, "Savina pudenta")
		first := addTree(t, owner, app, "Savina A", juniper, "active")
		second := addTree(t, owner, app, "Savina B", juniper, "active")
		third := addTree(t, owner, app, "Savina C", juniper, "active")
		day := today(t)
		date := func(days int) string { return day.AddDate(0, 0, days).Format(time.DateOnly) }

		page := owner.Post(t, app.BaseURL+"/planned-works/new", url.Values{
			"trees": {first, second, third}, "kind": {"transplant"}, "on": {date(0)}, "back": {"agenda"},
		})
		require.Equal(t, "/schedules?show=works&saved=planned", page.Path)
		match := plannedWorkLink.FindStringSubmatch(page.Body)
		require.NotNil(t, match)
		plannedURL := app.BaseURL + "/planned-works/" + match[1]
		require.Contains(t, page.Body, `data-dialog-open="work-done-dialog-`+match[1]+`"`)
		require.Contains(t, owner.Get(t, app.BaseURL+"/schedules/calendar?month="+day.Format("2006-01")).Body, "Trasplantament · Savina A, Savina B, Savina C")

		page = owner.Post(t, plannedURL+"/done", url.Values{"done_on": {date(0)}, "trees_listed": {"true"}, "trees": {first}, "back": {"agenda"}})
		require.Equal(t, "/schedules?show=works&saved=work_done", page.Path)
		require.Contains(t, page.Body, "Trasplantament")
		plan := owner.Get(t, plannedURL).Body
		require.NotContains(t, plan, `id="page-tree-`+first+`"`)
		require.Contains(t, plan, `id="page-tree-`+second+`"`)
		require.Contains(t, owner.Get(t, app.BaseURL+"/trees/"+first).Body, "Trasplantament")
		require.Contains(t, owner.Get(t, app.BaseURL+"/applications?what=transplant").Body, "1 registres")

		page = owner.Post(t, plannedURL, url.Values{"trees": {second, third, first}, "kind": {"transplant"}, "on": {date(0)}, "back": {"agenda"}})
		require.Equal(t, "/schedules?show=works&saved=planned_updated", page.Path)
		page = owner.Post(t, plannedURL, url.Values{"trees": {second}, "kind": {"transplant"}, "on": {date(0)}, "back": {"agenda"}})
		require.Equal(t, "/schedules?show=works&saved=planned_updated", page.Path)
		plan = owner.Get(t, plannedURL).Body
		require.NotContains(t, plan, `id="page-tree-`)
		require.Contains(t, plan, `id="work-tree-`+second+`" value="`+second+`" checked>`)
		require.NotContains(t, plan, `id="work-tree-`+third+`" value="`+third+`" checked>`)

		owner.Post(t, app.BaseURL+"/trees/"+second+"/edit", url.Values{"name": {"Savina B"}, "species": {juniper}, "source": {"nursery"}, "status": {"sold"}})
		require.Equal(t, http.StatusNotFound, owner.Get(t, plannedURL).Status)
		require.NotContains(t, owner.Get(t, app.BaseURL+"/schedules").Body, "Trasplantament")

		page = owner.Post(t, app.BaseURL+"/works/new", url.Values{"trees": {first, third}, "kind": {"maintenance_pruning"}, "on": {date(0)}})
		require.Equal(t, "/applications?saved=work_logged", page.Path)
		require.Contains(t, owner.Get(t, app.BaseURL+"/applications?what=maintenance_pruning").Body, "2 registres")
	})
}
