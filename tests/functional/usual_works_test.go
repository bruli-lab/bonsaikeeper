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

const hanukiTemplate = "14000000-0000-4000-8000-000000000003"

func TestUsualWorks(t *testing.T) {
	t.Parallel()
	t.Run(`Given two Japanese black pines,
	when the owner plans the Hanuki for both from their pages and does it for one pine and then for the other,
	then the first pine stays done for the year and, once both are done, the plan moves to next year with both pines`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL)})
		owner := setUpOwner(t, app)
		form := owner.Get(t, app.BaseURL+"/trees/new").Body
		first := addTree(t, owner, app, "Pi gran", speciesOption(t, form, "Pi negre japonès"), "active")
		second := addTree(t, owner, app, "Pi petit", speciesOption(t, form, "Pi negre japonès 'Kotobuki'"), "active")
		juniper := addTree(t, owner, app, "Savina", speciesOption(t, form, "Savina pudenta"), "active")
		day := today(t)
		date := func(years, days int) string { return day.AddDate(years, 0, days).Format(time.DateOnly) }
		firstURL, secondURL := app.BaseURL+"/trees/"+first, app.BaseURL+"/trees/"+second

		page := owner.Get(t, firstURL)
		require.Contains(t, page.Body, "Feines habituals de Pi gran")
		require.Contains(t, page.Body, "Mekiri")
		require.Contains(t, page.Body, "Hanuki / Sukashi")
		require.NotContains(t, owner.Get(t, app.BaseURL+"/trees/"+juniper).Body, "Hanuki")
		page = owner.Post(t, firstURL+"/usual-works", url.Values{"template": {hanukiTemplate}, "on": {date(0, 0)}})
		require.Equal(t, "/trees/"+first+"?saved=usual_planned", page.Path)
		require.Contains(t, page.Body, "Feina habitual planificada.")
		match := plannedWorkLink.FindStringSubmatch(page.Body)
		require.NotNil(t, match)
		plannedURL := app.BaseURL + "/planned-works/" + match[1]
		require.Contains(t, page.Body, "Cada any")

		require.Contains(t, owner.Get(t, secondURL).Body, "Ja la tens planificada per a altres arbres")
		wrong := owner.Post(t, app.BaseURL+"/trees/"+juniper+"/usual-works", url.Values{"template": {hanukiTemplate}, "on": {date(0, 0)}})
		require.Equal(t, http.StatusUnprocessableEntity, wrong.Status)
		page = owner.Post(t, secondURL+"/usual-works", url.Values{"template": {hanukiTemplate}, "on": {date(0, 10)}})
		require.Equal(t, "/trees/"+second+"?saved=usual_planned", page.Path)
		plan := owner.Get(t, plannedURL).Body
		require.Contains(t, plan, "Feina habitual:")
		require.Contains(t, plan, `id="page-tree-`+first+`"`)
		require.Contains(t, plan, `id="page-tree-`+second+`"`)
		require.Contains(t, plan, `name="yearly" value="true" aria-describedby="yearly-hint" checked`)

		page = owner.Post(t, plannedURL+"/done", url.Values{"done_on": {date(0, 0)}, "trees_listed": {"true"}, "trees": {first}, "back": {"agenda"}})
		require.Equal(t, "/schedules?show=works&saved=work_done", page.Path)
		plan = owner.Get(t, plannedURL).Body
		require.NotContains(t, plan, `id="page-tree-`)
		require.Contains(t, plan, "Ja fet aquest any: Pi gran")
		require.Contains(t, plan, `id="work-tree-`+first+`" value="`+first+`" checked>`)
		require.Contains(t, plan, `name="on" value="`+date(0, 0)+`"`)
		require.Contains(t, owner.Get(t, firstURL).Body, "Feta aquest any.")

		page = owner.Post(t, plannedURL+"/done", url.Values{"done_on": {date(0, 0)}, "back": {"agenda"}})
		require.Equal(t, "/schedules?show=works&saved=work_done", page.Path)
		plan = owner.Get(t, plannedURL).Body
		require.Contains(t, plan, `name="on" value="`+date(1, 0)+`"`)
		require.Contains(t, plan, `id="page-tree-`+first+`"`)
		require.Contains(t, plan, `id="page-tree-`+second+`"`)
		require.NotContains(t, plan, "Ja fet aquest any")
		require.Contains(t, owner.Get(t, app.BaseURL+"/applications?what=maintenance_pruning").Body, "2 registres")
	})
}

func TestUsualWorksAlert(t *testing.T) {
	t.Parallel()
	t.Run(`Given a Japanese black pine and a juniper,
	when the owner follows the usual works alerts, plans the Mekiri for the pine and says no to the rest and to the juniper,
	then the usual works alerts go away, the Mekiri is due today and the tree page still lets plan the works said no to`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL)})
		owner := setUpOwner(t, app)
		form := owner.Get(t, app.BaseURL+"/trees/new").Body
		pine := addTree(t, owner, app, "Pi gran", speciesOption(t, form, "Pi negre japonès"), "active")
		juniper := addTree(t, owner, app, "Savina", speciesOption(t, form, "Savina pudenta"), "active")
		on := today(t).Format(time.DateOnly)

		alerts := owner.Get(t, app.BaseURL+"/alerts").Body
		require.Contains(t, alerts, `href="/trees/`+pine+`/usual-works">Pi gran té feines habituals per planificar (3)</a>`)
		require.Contains(t, alerts, `href="/trees/`+juniper+`/usual-works">Savina té feines habituals per planificar (1)</a>`)

		page := owner.Get(t, app.BaseURL+"/trees/"+pine+"/usual-works").Body
		require.Contains(t, page, "Planifica les marcades")
		mekiri := "14000000-0000-4000-8000-000000000001"
		answer := url.Values{
			"offered": {mekiri, "14000000-0000-4000-8000-000000000002", hanukiTemplate}, "plan": {mekiri}, "on-" + mekiri: {on}, "answer": {"plan"},
		}
		done := owner.Post(t, app.BaseURL+"/trees/"+pine+"/usual-works/answer", answer)
		require.Equal(t, "/trees/"+pine+"?saved=usual_answered", done.Path)
		require.Contains(t, done.Body, "Planificada per al ")
		require.Contains(t, done.Body, "Vas dir que no a aquesta feina.")
		require.Contains(t, owner.Get(t, app.BaseURL+"/trees/"+pine+"/usual-works").Body, "No queda cap feina habitual per planificar")

		done = owner.Post(t, app.BaseURL+"/trees/"+juniper+"/usual-works/answer", url.Values{
			"offered": {"14000000-0000-4000-8000-000000000008"}, "plan": {"14000000-0000-4000-8000-000000000008"}, "answer": {"decline"},
		})
		require.Equal(t, "/trees/"+juniper+"?saved=usual_declined", done.Path)
		alerts = owner.Get(t, app.BaseURL+"/alerts").Body
		require.NotContains(t, alerts, "feines habituals per planificar")
		require.Contains(t, alerts, "Avui toca: Descandelat")
	})
}
