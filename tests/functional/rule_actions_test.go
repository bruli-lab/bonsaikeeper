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

var (
	skipBox  = regexp.MustCompile(`name="skip" id="skip-[0-9a-f-]{36}" value="([0-9a-f-]{36})"( checked)?( disabled)?`)
	caseRule = regexp.MustCompile(`href="/health/new\?rule=([0-9a-f-]{36})"`)
	stepCase = regexp.MustCompile(`^/schedules/new\?case=([0-9a-f-]{36})&rule=`)
)

func TestRuleActions(t *testing.T) {
	t.Parallel()
	t.Run(`Given two olives with a weekly Sulfatodyo and a heat rule that replaces it,
	when the rule is applied to one olive and then to both,
	then the Sulfatodyo is skipped to its next date only when both are treated and it can be skipped by hand too`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL)})
		owner := setUpOwner(t, app)
		olive := speciesOption(t, owner.Get(t, app.BaseURL+"/trees/new").Body, "Ullastre")
		first := addTree(t, owner, app, "Ullastre gran", olive, "active")
		second := addTree(t, owner, app, "Ullastre petit", olive, "active")
		day := today(t)
		date := func(days int) string { return day.AddDate(0, 0, days).Format(time.DateOnly) }
		form := owner.Get(t, app.BaseURL+"/rules/new").Body
		sulfatodyo, bicarbonate := productOption(t, form, "Sulfatodyo"), productOption(t, form, "Bicarbonat potàssic")
		owner.Post(t, app.BaseURL+"/schedules/new", url.Values{
			"species": {olive}, "product": {sulfatodyo}, "method": {"spray"}, "next_on": {date(2)}, "repeat": {"weekly"},
		})
		schedule := scheduleOf(t, owner.Get(t, app.BaseURL+"/schedules").Body, "Sulfatodyo")
		page := owner.Post(t, app.BaseURL+"/rules/new", url.Values{
			"trigger": {"heat"}, "title": {"Més de 30 graus"}, "all_species": {"true"}, "product": {bicarbonate}, "dose": {"5 g/L"}, "method": {"spray"},
			"replaces": {sulfatodyo},
		})
		require.Equal(t, "/rules?saved=created", page.Path)
		require.Contains(t, page.Body, "En lloc de Sulfatodyo")
		match := ruleApply.FindStringSubmatch(page.Body)
		require.NotNil(t, match)

		page = owner.Get(t, app.BaseURL+"/applications/new?rule="+match[2]+"&tree="+first)
		box := skipBox.FindStringSubmatch(page.Body)
		require.NotNil(t, box)
		require.Equal(t, " disabled", box[3])
		require.Contains(t, page.Body, "?tree="+second+"#actions-title")
		apply := func(trees ...string) harness.Page {
			return owner.Post(t, app.BaseURL+"/applications/new", url.Values{
				"rule": {match[2]}, "trees": trees, "product": {bicarbonate}, "dose": {"5 g/L"}, "method": {"spray"}, "applied_on": {date(0)}, "skip": {box[1]},
			})
		}
		require.Equal(t, http.StatusUnprocessableEntity, apply(first).Status)
		require.Contains(t, owner.Get(t, app.BaseURL+"/schedules").Body, `datetime="`+date(2)+`"`)

		box = skipBox.FindStringSubmatch(owner.Get(t, app.BaseURL+"/applications/new?rule="+match[2]).Body)
		require.Equal(t, " checked", box[2])
		page = apply(first, second)
		require.Equal(t, "/applications?saved=logged_skipped", page.Path)
		applicationOf(t, page.Body, "Bicarbonat potàssic")
		require.NotRegexp(t, `href="/applications/[0-9a-f-]{36}">Sulfatodyo`, page.Body)
		agenda := owner.Get(t, app.BaseURL+"/schedules").Body
		require.Equal(t, schedule, scheduleOf(t, agenda, "Sulfatodyo"))
		require.Contains(t, agenda, `datetime="`+date(9)+`"`)

		page = owner.Post(t, app.BaseURL+"/schedules/"+schedule+"/skip", url.Values{"back": {"agenda"}, "due": {date(9)}})
		require.Equal(t, "/schedules?saved=skipped", page.Path)
		require.Contains(t, page.Body, `datetime="`+date(16)+`"`)
		page = owner.Post(t, app.BaseURL+"/schedules/"+schedule+"/skip", url.Values{"back": {"agenda"}, "due": {date(9)}})
		require.Contains(t, page.Body, `datetime="`+date(16)+`"`)

		owner.Post(t, app.BaseURL+"/schedules/new", url.Values{
			"species": {olive}, "product": {bicarbonate}, "method": {"spray"}, "next_on": {date(3)}, "repeat": {"once"},
		})
		once := scheduleOf(t, owner.Get(t, app.BaseURL+"/schedules").Body, "Bicarbonat potàssic")
		page = owner.Post(t, app.BaseURL+"/schedules/"+once+"/skip", url.Values{"back": {"agenda"}, "due": {date(3)}})
		require.Equal(t, "/schedules?saved=skipped_last", page.Path)
		require.Equal(t, http.StatusNotFound, owner.Get(t, app.BaseURL+"/schedules/"+once).Status)
	})

	t.Run(`Given a rule for the peacock spot of an olive,
	when a case is opened from it and its step is saved,
	then the case has the problem and the step and the rule is no longer suggested`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL)})
		owner := setUpOwner(t, app)
		olive := speciesOption(t, owner.Get(t, app.BaseURL+"/trees/new").Body, "Ullastre")
		sick := addTree(t, owner, app, "Ullastre gran", olive, "active")
		form := owner.Get(t, app.BaseURL+"/rules/new").Body
		copper, spot := productOption(t, form, "Re-cobre"), problemOption(t, form, "Ull de gall")
		page := owner.Post(t, app.BaseURL+"/rules/new", url.Values{
			"trigger": {"disease"}, "title": {"Taques de l'ullastre"}, "species": {olive}, "product": {copper}, "dose": {"5 ml/L"}, "method": {"spray"}, "problem": {spot},
		})
		match := caseRule.FindStringSubmatch(page.Body)
		require.NotNil(t, match)

		page = owner.Get(t, app.BaseURL+"/health/new?rule="+match[1])
		require.Contains(t, page.Body, `value="`+spot+`" selected`)
		require.Contains(t, page.Body, `value="`+sick+`" checked`)
		page = owner.Post(t, app.BaseURL+"/health/new", url.Values{
			"rule": {match[1]}, "trees": {sick}, "noticed_on": {today(t).Format(time.DateOnly)}, "problem": {spot}, "kind": {"fungus"}, "certainty": {"suspected"},
		})
		opened := stepCase.FindStringSubmatch(page.Path)
		require.NotNil(t, opened, page.Path)
		require.Contains(t, page.Body, "Pas omplert segons la regla.")
		require.Contains(t, page.Body, `value="5 ml/L"`)
		caseURL := app.BaseURL + "/health/" + opened[1]
		require.Contains(t, owner.Get(t, caseURL).Body, "Segons les teves regles")

		page = owner.Post(t, app.BaseURL+"/schedules/new", url.Values{
			"case": {opened[1]}, "trees": {sick}, "product": {copper}, "dose": {"5 ml/L"}, "method": {"spray"}, "next_on": {today(t).Format(time.DateOnly)}, "repeat": {"once"},
		})

		require.Contains(t, page.Path, "saved=step")
		scheduleOf(t, page.Body, "Re-cobre")
		require.NotContains(t, page.Body, "Segons les teves regles")
	})
}
