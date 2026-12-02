//go:build functional

package functional_test

import (
	"net/http"
	"net/url"
	"regexp"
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

		page := owner.Post(t, app.BaseURL+"/works/new", url.Values{"tree": {bigJuniper}, "kind": {"maintenance_pruning"}, "on": {date(1)}})
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		require.Contains(t, page.Body, "que no sigui futura")
		page = owner.Post(t, app.BaseURL+"/works/new", url.Values{
			"tree": {bigJuniper}, "kind": {"maintenance_pruning"}, "on": {date(-2)}, "notes": {"Long shoots."}, "back": {"tree:" + bigJuniper},
		})
		require.Equal(t, "/trees/"+bigJuniper+"?saved=logged", page.Path)
		require.Contains(t, page.Body, "S&#39;ha registrat el treball.")
		require.Contains(t, page.Body, "Poda de manteniment")
		require.Contains(t, page.Body, "Long shoots.")
		require.Equal(t, http.StatusUnprocessableEntity, anna.Post(t, app.BaseURL+"/works/new", url.Values{
			"tree": {bigJuniper}, "kind": {"pinching"}, "on": {date(0)},
		}).Status)

		page = owner.Post(t, app.BaseURL+"/planned-works/new", url.Values{"tree": {bigJuniper}, "kind": {"transplant"}, "on": {date(-1)}})
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		require.Contains(t, page.Body, "a partir d&#39;avui")
		page = owner.Post(t, app.BaseURL+"/planned-works/new", url.Values{
			"tree": {bigJuniper}, "kind": {"transplant"}, "on": {date(0)}, "notes": {"Bigger pot."}, "back": {"agenda"},
		})
		require.Equal(t, "/schedules?saved=planned", page.Path)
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

		works := owner.Get(t, app.BaseURL+"/works").Body
		require.Contains(t, works, "2 treballs")
		require.Contains(t, works, "Trasplantament")
		require.Contains(t, owner.Get(t, app.BaseURL+"/works?kind=transplant").Body, "1 treballs")
		require.Contains(t, anna.Get(t, app.BaseURL+"/works").Body, "Encara no has registrat cap treball.")

		page = owner.Post(t, app.BaseURL+"/planned-works/new", url.Values{"tree": {olive}, "kind": {"structural_pruning"}, "on": {date(30)}})
		require.Equal(t, "/schedules?saved=planned", page.Path)
		require.Contains(t, page.Body, "Poda d&#39;estructura")
		owner.Post(t, app.BaseURL+"/trees/"+olive+"/edit", url.Values{"name": {"Ullastre"}, "species": {juniper}, "source": {"nursery"}, "status": {"sold"}})
		require.NotContains(t, owner.Get(t, app.BaseURL+"/schedules").Body, "Poda d&#39;estructura")
		page = owner.Post(t, app.BaseURL+"/planned-works/new", url.Values{"tree": {olive}, "kind": {"structural_pruning"}, "on": {date(30)}})
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		require.Contains(t, page.Body, "arbres actius")

		owner.Post(t, treeURL+"/delete", url.Values{})
		require.Contains(t, owner.Get(t, app.BaseURL+"/works").Body, "Encara no has registrat cap treball.")
	})
}
