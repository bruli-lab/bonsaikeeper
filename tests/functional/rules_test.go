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

var ruleApply = regexp.MustCompile(`href="(/applications/new\?rule=([0-9a-f-]{36})[^"]*)"`)

func TestRules(t *testing.T) {
	t.Parallel()
	t.Run(`Given two olives sprayed with Sulfatodyo three days ago and a rule to spray Re-cobre after pruning them,
	when one olive is pruned and the offered rule is applied,
	then the form warns about the sulphur, only the pruned olive gets the Re-cobre and a member does not see the rule`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL), Registration: true})
		owner := setUpOwner(t, app)
		anna := harness.NewBrowser(t)
		anna.Post(t, app.BaseURL+"/register", url.Values{"name": {"Anna"}, "email": {"anna@example.com"}, "password": {ownerPassword}})
		olive := speciesOption(t, owner.Get(t, app.BaseURL+"/trees/new").Body, "Ullastre")
		pruned := addTree(t, owner, app, "Ullastre gran", olive, "active")
		other := addTree(t, owner, app, "Ullastre petit", olive, "active")
		day := today(t)
		date := func(days int) string { return day.AddDate(0, 0, days).Format(time.DateOnly) }
		form := owner.Get(t, app.BaseURL+"/rules/new").Body
		sulfatodyo, recobre := productOption(t, form, "Sulfatodyo"), productOption(t, form, "Re-cobre")
		owner.Post(t, app.BaseURL+"/applications/new", url.Values{
			"species": {olive}, "product": {sulfatodyo}, "method": {"spray"}, "applied_on": {date(-3)}, "repeat": {"once"},
		})

		page := owner.Post(t, app.BaseURL+"/rules/new", url.Values{"trigger": {"pruning"}, "product": {recobre}, "method": {"spray"}})
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		page = owner.Post(t, app.BaseURL+"/rules/new", url.Values{
			"trigger": {"pruning"}, "title": {"Talls de l'ullastre"}, "species": {olive}, "product": {recobre}, "dose": {"3 ml/L"}, "method": {"spray"},
			"months": {day.Format("1")},
		})
		require.Equal(t, "/rules?saved=created", page.Path)
		require.Contains(t, owner.Get(t, app.BaseURL+"/schedules").Body, "Aquest mes, si cal…")

		page = owner.Post(t, app.BaseURL+"/works/new", url.Values{
			"trees": {pruned}, "kind": {"maintenance_pruning"}, "on": {date(0)}, "back": {"tree:" + pruned},
		})
		require.Contains(t, page.Path, "/rules/after?")
		match := ruleApply.FindStringSubmatch(page.Body)
		require.NotNil(t, match)
		applyURL := app.BaseURL + "/applications/new?rule=" + match[2] + "&tree=" + pruned
		page = owner.Get(t, applyURL)
		require.Contains(t, page.Body, "Xoca amb la rotació")
		require.Contains(t, page.Body, `value="`+pruned+`" checked`)
		require.NotContains(t, page.Body, `value="`+other+`" checked`)

		page = owner.Post(t, app.BaseURL+"/applications/new", url.Values{
			"rule": {match[2]}, "trees": {pruned}, "product": {recobre}, "dose": {"3 ml/L"}, "method": {"spray"}, "applied_on": {date(0)},
		})
		require.Equal(t, http.StatusOK, page.Status)
		require.Equal(t, "/applications?saved=logged", page.Path)
		applicationOf(t, owner.Get(t, app.BaseURL+"/applications?tree="+pruned).Body, "Re-cobre")
		require.NotRegexp(t, `href="/applications/[0-9a-f-]{36}">Re-cobre`, owner.Get(t, app.BaseURL+"/applications?tree="+other).Body)

		require.Contains(t, owner.Get(t, app.BaseURL+"/trees/"+other).Body, "Talls de l&#39;ullastre")
		require.NotContains(t, anna.Get(t, app.BaseURL+"/rules").Body, "Talls de l&#39;ullastre")
		require.Equal(t, http.StatusNotFound, anna.Get(t, app.BaseURL+"/rules/"+match[2]).Status)
		require.Equal(t, http.StatusNotFound, anna.Get(t, applyURL).Status)
		page = owner.Post(t, app.BaseURL+"/rules/"+match[2]+"/delete", url.Values{})
		require.Equal(t, "/rules?saved=deleted", page.Path)
	})
}
