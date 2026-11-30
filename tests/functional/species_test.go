//go:build functional

package functional_test

import (
	"html"
	"net/http"
	"net/url"
	"regexp"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/tests/harness"
	"github.com/stretchr/testify/require"
)

func speciesID(t *testing.T, body, name string) string {
	t.Helper()
	pattern := regexp.MustCompile(`(?:value="|href="/admin/species/)([0-9a-f-]{36})"[^>]*>\s*<span class="bk-species-text">\s*<span class="bk-species-name">` +
		regexp.QuoteMeta(html.EscapeString(name)) + `</span>`)
	match := pattern.FindStringSubmatch(body)
	require.NotNil(t, match, name)
	return match[1]
}

func isChecked(body, id string) bool {
	return regexp.MustCompile(`value="` + id + `" checked`).MatchString(body)
}

func TestSpeciesSelection(t *testing.T) {
	t.Parallel()
	t.Run(`Given the owner and a member,
	when each one ticks the species of the collection,
	then every user keeps an own selection of the shared catalog`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL), Registration: true})
		owner := setUpOwner(t, app)

		page := owner.Get(t, app.BaseURL+"/species")
		require.Equal(t, http.StatusOK, page.Status)
		nejikan := speciesID(t, page.Body, "Magraner 'Nejikan'")
		kotobuki := speciesID(t, page.Body, "Pi negre japonès 'Kotobuki'")
		elm := speciesID(t, page.Body, "Om")
		require.False(t, isChecked(page.Body, nejikan))

		page = owner.Post(t, app.BaseURL+"/species", url.Values{"species": {nejikan, kotobuki}})
		require.Equal(t, "/species?saved=1", page.Path)
		require.True(t, isChecked(page.Body, nejikan))
		require.True(t, isChecked(page.Body, kotobuki))
		require.False(t, isChecked(page.Body, elm))

		anna := harness.NewBrowser(t)
		page = anna.Post(t, app.BaseURL+"/register", url.Values{"name": {"Anna"}, "email": {"anna@example.com"}, "password": {ownerPassword}})
		require.Equal(t, "/", page.Path)
		page = anna.Get(t, app.BaseURL+"/species")
		require.False(t, isChecked(page.Body, nejikan))
		require.NotContains(t, page.Body, `href="/admin/species"`)
		page = anna.Post(t, app.BaseURL+"/species", url.Values{"species": {elm}})
		require.True(t, isChecked(page.Body, elm))
		require.False(t, isChecked(page.Body, nejikan))

		page = owner.Get(t, app.BaseURL+"/species")
		require.True(t, isChecked(page.Body, nejikan))
		require.False(t, isChecked(page.Body, elm))

		page = anna.Post(t, app.BaseURL+"/locale", url.Values{"locale": {"en"}, "redirect": {"/species"}})
		require.Contains(t, page.Body, "Pomegranate &#39;Nejikan&#39;")
		require.True(t, isChecked(page.Body, speciesID(t, page.Body, "Field elm")))
	})
}

func TestSpeciesCatalog(t *testing.T) {
	t.Parallel()
	t.Run(`Given the owner, who is the admin, and a member,
	when the catalog is managed,
	then only the admin can add, edit and delete species, and species in use cannot be deleted`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL), Registration: true})
		owner := setUpOwner(t, app)
		anna := harness.NewBrowser(t)
		anna.Post(t, app.BaseURL+"/register", url.Values{"name": {"Anna"}, "email": {"anna@example.com"}, "password": {ownerPassword}})

		require.Equal(t, http.StatusNotFound, anna.Get(t, app.BaseURL+"/admin/species").Status)
		zuisho := url.Values{
			"scientific_name": {"Pinus parviflora 'Kokonoe'"},
			"name_ca":         {"Pi blanc japonès 'Kokonoe'"},
			"name_en":         {"Japanese white pine 'Kokonoe'"},
			"family":          {"Pinaceae"},
			"group":           {"conifer"},
			"foliage":         {"evergreen"},
		}
		require.Equal(t, http.StatusNotFound, anna.Post(t, app.BaseURL+"/admin/species", zuisho).Status)

		page := owner.Get(t, app.BaseURL+"/species")
		require.Contains(t, page.Body, `href="/admin/species"`)
		page = owner.Get(t, app.BaseURL+"/admin/species")
		require.Equal(t, http.StatusOK, page.Status)
		require.Contains(t, page.Body, "125 espècies")

		page = owner.Post(t, app.BaseURL+"/admin/species", zuisho)
		require.Equal(t, "/admin/species?saved=created", page.Path)
		require.Contains(t, page.Body, "126 espècies")
		kokonoe := speciesID(t, page.Body, "Pi blanc japonès 'Kokonoe'")

		page = owner.Post(t, app.BaseURL+"/admin/species", zuisho)
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		require.Contains(t, page.Body, "Ja hi ha una espècie amb aquest nom científic.")

		zuisho.Set("name_ca", "Pi pentafil 'Kokonoe'")
		page = owner.Post(t, app.BaseURL+"/admin/species/"+kokonoe, zuisho)
		require.Equal(t, "/admin/species?saved=updated", page.Path)
		require.Contains(t, page.Body, "Pi pentafil &#39;Kokonoe&#39;")

		page = anna.Get(t, app.BaseURL+"/species")
		require.Contains(t, page.Body, "Pi pentafil &#39;Kokonoe&#39;")
		anna.Post(t, app.BaseURL+"/species", url.Values{"species": {kokonoe}})
		require.Equal(t, http.StatusNotFound, anna.Post(t, app.BaseURL+"/admin/species/"+kokonoe+"/delete", url.Values{}).Status)

		page = owner.Post(t, app.BaseURL+"/admin/species/"+kokonoe+"/delete", url.Values{})
		require.Equal(t, http.StatusConflict, page.Status)
		require.Contains(t, page.Body, "algun usuari la té a la col·lecció")

		anna.Post(t, app.BaseURL+"/species", url.Values{})
		page = owner.Post(t, app.BaseURL+"/admin/species/"+kokonoe+"/delete", url.Values{})
		require.Equal(t, "/admin/species?saved=deleted", page.Path)
		require.Contains(t, page.Body, "125 espècies")
		require.NotContains(t, page.Body, "Kokonoe")
	})
}
