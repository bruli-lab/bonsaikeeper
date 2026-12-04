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
