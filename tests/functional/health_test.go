//go:build functional

package functional_test

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/tests/harness"
	"github.com/stretchr/testify/require"
)

var openedCase = regexp.MustCompile(`^/health/([0-9a-f-]{36})\?saved=opened$`)

func problemOption(t *testing.T, body, name string) string {
	t.Helper()
	match := regexp.MustCompile(`<option value="([0-9a-f-]{36})"[^>]*>` + regexp.QuoteMeta(name) + `</option>`).FindStringSubmatch(body)
	require.NotNil(t, match, name)
	return match[1]
}

func TestHealthCases(t *testing.T) {
	t.Parallel()
	t.Run(`Given the owner with two junipers and a member,
	when the owner opens a case, follows it up with photos, changes the diagnosis, closes it and reopens it,
	then the case, the trees and the dashboard tell the story and the member sees none of it`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL), Registration: true})
		owner := setUpOwner(t, app)
		anna := harness.NewBrowser(t)
		anna.Post(t, app.BaseURL+"/register", url.Values{"name": {"Anna"}, "email": {"anna@example.com"}, "password": {ownerPassword}})
		juniper := speciesOption(t, owner.Get(t, app.BaseURL+"/trees/new").Body, "Savina pudenta")
		bigJuniper := addTree(t, owner, app, "Savina gran", juniper, "active")
		smallJuniper := addTree(t, owner, app, "Savina petita", juniper, "active")
		day := today(t)
		date := func(days int) string { return day.AddDate(0, 0, days).Format(time.DateOnly) }

		page := owner.Get(t, app.BaseURL+"/health")
		require.Contains(t, page.Body, "Cap cas obert.")
		page = owner.Get(t, app.BaseURL+"/health/new?tree="+bigJuniper)
		mildew := problemOption(t, page.Body, "Oïdi")
		page = owner.Post(t, app.BaseURL+"/health/new", url.Values{"noticed_on": {date(-3)}, "kind": {"unknown"}, "certainty": {"suspected"}})
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		require.Contains(t, page.Body, "Tria almenys un dels teus arbres.")
		page = owner.Post(t, app.BaseURL+"/health/new", url.Values{
			"trees": {bigJuniper, smallJuniper}, "noticed_on": {date(-3)}, "symptoms": {"White powder on the new shoots."},
			"parts": {"needles", "shoots"}, "problem": {mildew}, "kind": {"unknown"}, "certainty": {"suspected"},
		})
		match := openedCase.FindStringSubmatch(page.Path)
		require.NotNil(t, match, page.Path)
		caseURL := app.BaseURL + "/health/" + match[1]
		require.Contains(t, page.Body, "<h1>Oïdi</h1>")
		require.Contains(t, page.Body, "Fong")
		require.Contains(t, page.Body, "3 dies obert")

		require.Equal(t, http.StatusNotFound, anna.Get(t, caseURL).Status)
		require.Equal(t, http.StatusNotFound, anna.Post(t, caseURL+"/observations", url.Values{"notes": {"Mine"}}).Status)
		require.NotContains(t, anna.Get(t, app.BaseURL+"/health").Body, "Oïdi")

		photo := []harness.File{{Field: "photos", Name: "mildew.png", Data: fixtures.PNG(300, 200)}}
		page = owner.PostFiles(t, app.BaseURL+"/trees/"+smallJuniper+"/photos?case="+match[1], photo, nil)
		require.Equal(t, "/health/"+match[1]+"?saved=photos", page.Path)
		require.Contains(t, page.Body, `href="/trees/`+smallJuniper+`/photos/`)
		require.Contains(t, owner.Get(t, app.BaseURL+"/trees/"+smallJuniper).Body, `<span class="bk-photo-case">`)
		require.Contains(t, owner.Get(t, app.BaseURL+"/").Body, "Tens 1 casos de salut oberts")

		page = owner.Post(t, caseURL+"/observations", url.Values{"on": {date(0)}})
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		require.Contains(t, page.Body, "Escriu alguna nota o marca l&#39;evolució.")
		page = owner.Post(t, caseURL+"/observations", url.Values{"on": {date(-1)}, "trend": {"worse"}, "notes": {"Sprayed sulphur."}})
		require.Equal(t, "/health/"+match[1]+"?saved=observed", page.Path)
		require.Contains(t, page.Body, "Sprayed sulphur.")
		page = owner.Post(t, caseURL+"/diagnose", url.Values{"problem_name": {"Needle cast"}, "kind": {"fungus"}, "certainty": {"confirmed"}, "on": {date(0)}})
		require.Equal(t, "/health/"+match[1]+"?saved=diagnosed", page.Path)
		require.Contains(t, page.Body, "<h1>Needle cast</h1>")
		require.Contains(t, page.Body, "Diagnòstic:")

		page = owner.Post(t, caseURL+"/close", url.Values{"closed_on": {date(0)}, "result-" + bigJuniper: {"cured"}, "lessons": {"Copper twice."}})
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		require.Contains(t, page.Body, "Tria el resultat de cada arbre.")
		page = owner.Post(t, caseURL+"/close", url.Values{
			"closed_on": {date(0)}, "result-" + bigJuniper: {"cured"}, "result-" + smallJuniper: {"lost"}, "lessons": {"Copper twice."},
		})
		require.Equal(t, "/health/"+match[1]+"?saved=closed", page.Path)
		require.Contains(t, page.Body, "Copper twice.")
		require.Contains(t, page.Body, `<span class="bk-result bk-result-lost">Perdut</span>`)
		page = owner.Post(t, caseURL+"/observations", url.Values{"notes": {"Late"}})
		require.Equal(t, "/health/"+match[1], page.Path)
		require.NotContains(t, page.Body, "Late")
		tree := owner.Get(t, app.BaseURL+"/trees/"+bigJuniper).Body
		require.Contains(t, tree, "Historial de salut")
		require.NotContains(t, owner.Get(t, app.BaseURL+"/").Body, "casos de salut oberts")

		page = owner.Post(t, caseURL+"/reopen", url.Values{})
		require.Equal(t, "/health/"+match[1]+"?saved=reopened", page.Path)
		require.NotContains(t, page.Body, "bk-result-lost")
		page = owner.Post(t, caseURL+"/delete", url.Values{})
		require.Equal(t, "/health?saved=deleted", page.Path)
		require.Contains(t, owner.Get(t, app.BaseURL+"/trees/"+smallJuniper).Body, `src="/photos/`)
	})

	t.Run(`Given the owner and the shared catalogue,
	when the owner adds an own problem and uses it in a case,
	then it is listed with the catalogue, the case takes its kind and it cannot be deleted while the case uses it`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL), Registration: true})
		owner := setUpOwner(t, app)
		juniper := speciesOption(t, owner.Get(t, app.BaseURL+"/trees/new").Body, "Savina pudenta")
		bigJuniper := addTree(t, owner, app, "Savina gran", juniper, "active")

		page := owner.Get(t, app.BaseURL+"/problems")
		require.Contains(t, page.Body, "Oïdi")
		require.Contains(t, page.Body, "Processionària del pi")
		page = owner.Post(t, app.BaseURL+"/problems/new", url.Values{
			"scope": {"private"}, "name_ca": {"Taques del balcó"}, "name_en": {"Balcony spots"}, "kind": {"abiotic"}, "advice_ca": {"Canvia'l de lloc."},
		})
		require.Regexp(t, `^/problems/[0-9a-f-]{36}\?saved=created$`, page.Path)
		require.Contains(t, page.Body, "Canvia&#39;l de lloc.")
		problemURL := app.BaseURL + page.Path[:len("/problems/")+36]
		problem := page.Path[len("/problems/") : len("/problems/")+36]

		page = owner.Post(t, app.BaseURL+"/health/new", url.Values{
			"trees": {bigJuniper}, "noticed_on": {today(t).Format(time.DateOnly)}, "problem": {problem}, "certainty": {"confirmed"},
		})
		require.NotNil(t, openedCase.FindStringSubmatch(page.Path), page.Path)
		require.Contains(t, page.Body, "No biòtic")
		page = owner.Post(t, problemURL+"/delete", url.Values{})
		require.Equal(t, http.StatusConflict, page.Status)
		require.Contains(t, page.Body, "No el pots esborrar: algun cas o alguna regla l&#39;utilitza.")
	})

	t.Run(`Given an open case of two junipers,
	when the owner adds a treatment step for one of them, does it and closes the case,
	then the application belongs to the case and that tree only, and closing deletes the step`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL), Registration: true})
		owner := setUpOwner(t, app)
		juniper := speciesOption(t, owner.Get(t, app.BaseURL+"/trees/new").Body, "Savina pudenta")
		bigJuniper := addTree(t, owner, app, "Savina gran", juniper, "active")
		smallJuniper := addTree(t, owner, app, "Savina petita", juniper, "active")
		day := today(t).Format(time.DateOnly)
		page := owner.Post(t, app.BaseURL+"/health/new", url.Values{
			"trees": {bigJuniper, smallJuniper}, "noticed_on": {day}, "problem_name": {"Scale"}, "kind": {"pest"}, "certainty": {"confirmed"},
		})
		match := openedCase.FindStringSubmatch(page.Path)
		require.NotNil(t, match, page.Path)
		caseID := match[1]
		caseURL := app.BaseURL + "/health/" + caseID

		page = owner.Get(t, app.BaseURL+"/schedules/new?case="+caseID)
		require.Contains(t, page.Body, "<h1>Nou pas de tractament</h1>")
		sulfatodyo := productOption(t, page.Body, "Sulfatodyo")
		step := url.Values{"case": {caseID}, "product": {sulfatodyo}, "method": {"spray"}, "next_on": {day}, "repeat": {"weekly"}}
		page = owner.Post(t, app.BaseURL+"/schedules/new", step)
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		step.Set("trees", bigJuniper)
		page = owner.Post(t, app.BaseURL+"/schedules/new", step)
		require.Equal(t, "/health/"+caseID+"?saved=step", page.Path)
		require.Contains(t, page.Body, "S&#39;ha afegit el pas al tractament.")
		stepID := scheduleOf(t, page.Body, "Sulfatodyo")
		require.Contains(t, owner.Get(t, app.BaseURL+"/schedules").Body, `<a class="bk-treatment-chip" href="/health/`+caseID+`">`)

		page = owner.Post(t, app.BaseURL+"/schedules/"+stepID+"/done", url.Values{"done_on": {day}, "back": {"case"}})
		require.Equal(t, "/health/"+caseID+"?saved=done", page.Path)
		require.Contains(t, page.Body, `Aplicacions fetes <span class="bk-count">1</span>`)
		require.Contains(t, owner.Get(t, app.BaseURL+"/applications").Body, `<a class="bk-treatment-chip" href="/health/`+caseID+`">`)
		require.Contains(t, owner.Get(t, app.BaseURL+"/trees/"+bigJuniper).Body, "Sulfatodyo")
		require.NotContains(t, owner.Get(t, app.BaseURL+"/trees/"+smallJuniper).Body, "Sulfatodyo")

		page = owner.Post(t, caseURL+"/close", url.Values{"closed_on": {day}, "result-" + bigJuniper: {"cured"}, "result-" + smallJuniper: {"cured"}})
		require.Equal(t, "/health/"+caseID+"?saved=closed", page.Path)
		require.NotContains(t, page.Body, "/schedules/"+stepID)
		require.Contains(t, page.Body, `Aplicacions fetes <span class="bk-count">1</span>`)
		require.Equal(t, http.StatusNotFound, owner.Get(t, app.BaseURL+"/schedules/"+stepID).Status)
		page = owner.Get(t, app.BaseURL+"/schedules/new?case="+caseID)
		require.Equal(t, "/health/"+caseID, page.Path)
	})

	t.Run(`Given a mildew case treated twice with Sulfatodyo and closed with both junipers better,
	when mildew shows up again,
	then the problem page sums the treatment up and the new case reuses it as a step`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL), Registration: true})
		owner := setUpOwner(t, app)
		juniper := speciesOption(t, owner.Get(t, app.BaseURL+"/trees/new").Body, "Savina pudenta")
		bigJuniper := addTree(t, owner, app, "Savina gran", juniper, "active")
		smallJuniper := addTree(t, owner, app, "Savina petita", juniper, "active")
		day := today(t)
		date := func(days int) string { return day.AddDate(0, 0, days).Format(time.DateOnly) }
		mildew := problemOption(t, owner.Get(t, app.BaseURL+"/health/new").Body, "Oïdi")
		openMildew := func(trees ...string) string {
			page := owner.Post(t, app.BaseURL+"/health/new", url.Values{"trees": trees, "noticed_on": {date(-20)}, "problem": {mildew}, "certainty": {"confirmed"}})
			match := openedCase.FindStringSubmatch(page.Path)
			require.NotNil(t, match, page.Path)
			return match[1]
		}

		first := openMildew(bigJuniper, smallJuniper)
		sulfatodyo := productOption(t, owner.Get(t, app.BaseURL+"/schedules/new?case="+first).Body, "Sulfatodyo")
		page := owner.Post(t, app.BaseURL+"/schedules/new", url.Values{
			"case": {first}, "trees": {bigJuniper, smallJuniper}, "product": {sulfatodyo}, "dose": {"2 ml/L"}, "method": {"spray"},
			"next_on": {date(-14)}, "repeat": {"weekly"},
		})
		step := scheduleOf(t, page.Body, "Sulfatodyo")
		owner.Post(t, app.BaseURL+"/schedules/"+step+"/done", url.Values{"done_on": {date(-14)}, "back": {"case"}})
		owner.Post(t, app.BaseURL+"/schedules/"+step+"/done", url.Values{"done_on": {date(-7)}, "back": {"case"}})
		page = owner.Post(t, app.BaseURL+"/health/"+first+"/close", url.Values{
			"closed_on": {date(0)}, "result-" + bigJuniper: {"cured"}, "result-" + smallJuniper: {"improved"}, "lessons": {"Two sprays a week apart."},
		})
		require.Equal(t, "/health/"+first+"?saved=closed", page.Path)

		page = owner.Get(t, app.BaseURL+"/problems/"+mildew)
		require.Contains(t, page.Body, "Sulfatodyo")
		require.Contains(t, page.Body, "2 cops, cada 7 dies")
		require.Contains(t, page.Body, "2 de 2 arbres curats o millorats · 1 casos")
		require.Contains(t, page.Body, "Two sprays a week apart.")

		second := openMildew(bigJuniper)
		page = owner.Get(t, app.BaseURL+"/health/"+second)
		reuse := regexp.MustCompile(`href="(/schedules/new\?case=` + second + `&amp;from=[0-9a-f-]{36}&amp;times=2&amp;every=7)"`).FindStringSubmatch(page.Body)
		require.NotNil(t, reuse)
		page = owner.Get(t, app.BaseURL+strings.ReplaceAll(reuse[1], "&amp;", "&"))
		require.Contains(t, page.Body, "Copiat d&#39;un tractament anterior.")
		require.Contains(t, page.Body, `name="every" value="7"`)
		require.Contains(t, page.Body, `name="count" value="2"`)
		page = owner.Post(t, app.BaseURL+"/schedules/new", url.Values{
			"case": {second}, "trees": {bigJuniper}, "product": {sulfatodyo}, "dose": {"2 ml/L"}, "method": {"spray"}, "next_on": {date(0)},
			"repeat": {"custom"}, "unit": {"day"}, "every": {"7"}, "ends": {"after"}, "count": {"2"},
		})
		require.Equal(t, "/health/"+second+"?saved=step", page.Path)
		require.Contains(t, page.Body, "Cada 7 dies, 2 vegades")
	})
}
