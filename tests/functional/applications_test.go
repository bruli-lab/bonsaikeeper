//go:build functional

package functional_test

import (
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/tests/harness"
	"github.com/stretchr/testify/require"
)

func productOption(t *testing.T, body, name string) string {
	t.Helper()
	match := regexp.MustCompile(`<option value="([0-9a-f-]{36})" data-dose="[^"]*" data-methods="[^"]*"[^>]*>` +
		regexp.QuoteMeta(html.EscapeString(name)) + `</option>`).FindStringSubmatch(body)
	require.NotNil(t, match, name)
	return match[1]
}

func applicationOf(t *testing.T, body, product string) string {
	t.Helper()
	match := regexp.MustCompile(`href="/applications/([0-9a-f-]{36})">` + regexp.QuoteMeta(product) + `<`).FindStringSubmatch(body)
	require.NotNil(t, match, product)
	return match[1]
}

func treeApplications(body string) string {
	start := strings.Index(body, `id="history"`)
	if start < 0 {
		return ""
	}
	return body[start:]
}

func TestApplications(t *testing.T) {
	t.Parallel()
	t.Run(`Given the owner with junipers, a wild olive and an elm, and a member,
	when the owner logs products on some species, adds a tree later, filters, edits and deletes,
	then every application keeps the active trees it was logged on and only the owner sees it`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL), Registration: true})
		owner := setUpOwner(t, app)
		anna := harness.NewBrowser(t)
		anna.Post(t, app.BaseURL+"/register", url.Values{"name": {"Anna"}, "email": {"anna@example.com"}, "password": {ownerPassword}})
		form := owner.Get(t, app.BaseURL+"/trees/new").Body
		juniper, olive, elm := speciesOption(t, form, "Savina pudenta"), speciesOption(t, form, "Ullastre"), speciesOption(t, form, "Om")
		bigJuniper := addTree(t, owner, app, "Savina gran", juniper, "active")
		soldJuniper := addTree(t, owner, app, "Savina venuda", juniper, "sold")
		balconyOlive := addTree(t, owner, app, "Ullastre del balcó", olive, "active")
		fieldElm := addTree(t, owner, app, "Om del camp", elm, "active")
		day := today(t)
		todayDate, yesterday := day.Format(time.DateOnly), day.AddDate(0, 0, -1).Format(time.DateOnly)

		page := owner.Get(t, app.BaseURL+"/applications")
		require.Contains(t, page.Body, "Encara no has apuntat cap aplicació ni cap treball.")
		page = owner.Get(t, app.BaseURL+"/applications/new?species="+juniper)
		require.Contains(t, page.Body, `value="`+juniper+`" checked>`)
		require.Contains(t, page.Body, "Arbres (1): Savina gran")
		calcium, sulfatodyo, bioRend := productOption(t, page.Body, "Calci"), productOption(t, page.Body, "Sulfatodyo"), productOption(t, page.Body, "Bio-Rend")

		page = owner.Post(t, app.BaseURL+"/applications/new", url.Values{
			"applied_on": {day.Format("02/01/2006")}, "product": {calcium}, "method": {"watering"}, "species": {juniper},
		})
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		require.Contains(t, page.Body, "Posa una data vàlida.")
		page = owner.Post(t, app.BaseURL+"/applications/new", url.Values{"applied_on": {todayDate}, "product": {calcium}, "method": {"watering"}})
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		require.Contains(t, page.Body, "Tria com a mínim una espècie.")

		page = owner.Post(t, app.BaseURL+"/applications/new", url.Values{
			"applied_on": {yesterday}, "product": {calcium}, "method": {"watering"}, "dose": {"1 ml/L"}, "notes": {"Only junipers and olives."},
			"species": {juniper, olive},
		})
		require.Equal(t, "/applications?saved=logged", page.Path)
		require.Contains(t, page.Body, "S&#39;ha apuntat l&#39;aplicació.")
		require.Contains(t, page.Body, "Arbres (2)")
		calciumApplication := applicationOf(t, page.Body, "Calci")

		newJuniper := addTree(t, owner, app, "Savina nova", juniper, "active")
		page = owner.Post(t, app.BaseURL+"/applications/new", url.Values{
			"applied_on": {todayDate}, "product": {sulfatodyo, bioRend, sulfatodyo}, "dose": {"2 g/L", "1 ml/L", ""}, "method": {"spray"}, "species": {juniper},
		})
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		require.Contains(t, page.Body, "Has posat el mateix producte dues vegades.")
		page = owner.Post(t, app.BaseURL+"/applications/new", url.Values{
			"applied_on": {todayDate}, "product": {sulfatodyo, "", bioRend}, "dose": {"2 g/L", "", "1 ml/L"}, "method": {"spray"}, "species": {juniper},
		})
		require.Equal(t, "/applications?saved=logged", page.Path)
		sulfatodyoApplication := applicationOf(t, page.Body, "Sulfatodyo + Bio-Rend")
		require.Contains(t, page.Body, `<ul class="bk-application-products"><li>Sulfatodyo · 2 g/L</li><li>Bio-Rend · 1 ml/L</li></ul>`)
		require.Less(t, strings.Index(page.Body, sulfatodyoApplication), strings.Index(page.Body, calciumApplication))

		require.Contains(t, treeApplications(owner.Get(t, app.BaseURL+"/trees/"+bigJuniper).Body), `Historial <span class="bk-count">2</span>`)
		require.Contains(t, treeApplications(owner.Get(t, app.BaseURL+"/trees/"+balconyOlive).Body), `Historial <span class="bk-count">1</span>`)
		newTreePage := treeApplications(owner.Get(t, app.BaseURL+"/trees/"+newJuniper).Body)
		require.Contains(t, newTreePage, `Historial <span class="bk-count">1</span>`)
		require.Contains(t, newTreePage, "Sulfatodyo")
		require.NotContains(t, newTreePage, "Calci")
		for _, id := range []string{soldJuniper, fieldElm} {
			require.Contains(t, treeApplications(owner.Get(t, app.BaseURL+"/trees/"+id).Body), "Encara no hi ha res a l&#39;historial d&#39;aquest arbre.")
		}

		page = owner.Get(t, app.BaseURL+"/applications?tree="+newJuniper)
		require.Contains(t, page.Body, "1 registres")
		require.Contains(t, page.Body, sulfatodyoApplication)
		page = owner.Get(t, app.BaseURL+"/applications?type=fertilizer")
		require.Contains(t, page.Body, "1 registres")
		require.Contains(t, page.Body, calciumApplication)
		page = owner.Get(t, app.BaseURL+"/applications?product="+sulfatodyo+"&to="+yesterday)
		require.Contains(t, page.Body, "Res no coincideix amb els filtres.")
		page = owner.Get(t, app.BaseURL+"/applications?product="+bioRend)
		require.Contains(t, page.Body, "1 registres")
		require.Contains(t, page.Body, sulfatodyoApplication)
		page = owner.Get(t, app.BaseURL+"/applications/"+sulfatodyoApplication)
		require.Contains(t, page.Body, `id="dose-0" name="dose" value="2 g/L"`)
		require.Contains(t, page.Body, `id="dose-1" name="dose" value="1 ml/L"`)
		page = owner.Post(t, app.BaseURL+"/products/"+bioRend+"/delete", url.Values{})
		require.NotEqual(t, http.StatusSeeOther, page.Status)
		page = owner.Get(t, app.BaseURL+"/applications?from="+yesterday+"&to="+yesterday)
		require.Contains(t, page.Body, "1 registres")
		require.Contains(t, page.Body, calciumApplication)

		page = owner.Post(t, app.BaseURL+"/applications/"+calciumApplication, url.Values{
			"applied_on": {yesterday}, "product": {calcium}, "method": {"spray"}, "dose": {"2 ml/L"}, "notes": {"Foliar."},
		})
		require.Equal(t, "/applications/"+calciumApplication+"?saved=updated", page.Path)
		require.Contains(t, page.Body, `name="dose" value="2 ml/L"`)
		require.Contains(t, page.Body, `<option value="spray" selected>`)
		require.Contains(t, page.Body, ">Foliar.</textarea>")
		require.Contains(t, page.Body, ">Savina gran</label>")
		require.Contains(t, page.Body, ">Ullastre del balcó</label>")
		tomorrow := day.AddDate(0, 0, 1).Format(time.DateOnly)
		page = owner.Post(t, app.BaseURL+"/applications/"+calciumApplication, url.Values{
			"applied_on": {tomorrow}, "product": {calcium}, "method": {"spray"}, "dose": {"2 ml/L"}, "notes": {"Foliar."},
		})
		require.Equal(t, "/applications/"+calciumApplication+"?saved=updated", page.Path)
		require.Contains(t, page.Body, `name="applied_on" value="`+tomorrow+`"`)

		update := url.Values{
			"applied_on": {todayDate}, "product": {sulfatodyo, bioRend}, "dose": {"2 g/L", "1 ml/L"}, "method": {"spray"}, "trees_listed": {"true"},
		}
		page = owner.Post(t, app.BaseURL+"/applications/"+sulfatodyoApplication, update)
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		require.Contains(t, page.Body, "Deixa marcat com a mínim un dels arbres de la llista.")
		update["trees"] = []string{bigJuniper}
		page = owner.Post(t, app.BaseURL+"/applications/"+sulfatodyoApplication, update)
		require.Equal(t, "/applications/"+sulfatodyoApplication+"?saved=updated", page.Path)
		require.NotContains(t, page.Body, "Savina nova")
		require.Contains(t, treeApplications(owner.Get(t, app.BaseURL+"/trees/"+newJuniper).Body), "Encara no hi ha res a l&#39;historial d&#39;aquest arbre.")

		require.Equal(t, http.StatusNotFound, anna.Get(t, app.BaseURL+"/applications/"+calciumApplication).Status)
		require.Equal(t, http.StatusNotFound, anna.Post(t, app.BaseURL+"/applications/"+calciumApplication+"/delete", url.Values{}).Status)
		require.Contains(t, anna.Get(t, app.BaseURL+"/applications").Body, "Encara no has apuntat cap aplicació ni cap treball.")

		page = owner.Post(t, app.BaseURL+"/products/"+calcium+"/delete", url.Values{})
		require.Equal(t, http.StatusConflict, page.Status)
		require.Contains(t, page.Body, "s&#39;ha fet servir en alguna aplicació")

		owner.Post(t, app.BaseURL+"/trees/"+bigJuniper+"/delete", url.Values{})
		require.NotContains(t, owner.Get(t, app.BaseURL+"/trees").Body, "Savina gran")
		page = owner.Get(t, app.BaseURL+"/applications/"+calciumApplication)
		require.Contains(t, page.Body, "Savina gran")
		require.Contains(t, page.Body, ">Ullastre del balcó</label>")

		page = owner.Post(t, app.BaseURL+"/applications/"+calciumApplication+"/delete", url.Values{})
		require.Equal(t, "/applications?saved=deleted", page.Path)
		require.NotContains(t, page.Body, calciumApplication)
		require.Contains(t, page.Body, "1 registres")
		require.Equal(t, http.StatusNotFound, owner.Get(t, app.BaseURL+"/applications/"+calciumApplication).Status)
	})
}
