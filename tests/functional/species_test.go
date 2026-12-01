//go:build functional

package functional_test

import (
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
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

func speciesOption(t *testing.T, body, name string) string {
	t.Helper()
	match := regexp.MustCompile(`<option value="([0-9a-f-]{36})"[^>]*>` + regexp.QuoteMeta(html.EscapeString(name)) + `(?: \([^<]*\))?</option>`).FindStringSubmatch(body)
	require.NotNil(t, match, name)
	return match[1]
}

func isMine(body, name string) bool {
	return strings.Contains(body, `class="bk-species bk-species-mine" data-filter-item data-filter-text="`+html.EscapeString(name)+` `)
}

func addTree(t *testing.T, b *harness.Browser, app *harness.App, name, speciesID, status string) string {
	t.Helper()
	page := b.Post(t, app.BaseURL+"/trees/new", url.Values{"name": {name}, "species": {speciesID}, "status": {status}})
	match := createdTree.FindStringSubmatch(page.Path)
	require.NotNil(t, match, page.Path)
	return match[1]
}

func TestMySpecies(t *testing.T) {
	t.Parallel()
	t.Run(`Given the owner and a member,
	when each one adds trees,
	then the species of each user are the species of their active trees and there is nothing to tick`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL), Registration: true})
		owner := setUpOwner(t, app)
		anna := harness.NewBrowser(t)
		page := anna.Post(t, app.BaseURL+"/register", url.Values{"name": {"Anna"}, "email": {"anna@example.com"}, "password": {ownerPassword}})
		require.Equal(t, "/", page.Path)

		page = owner.Get(t, app.BaseURL+"/species")
		require.Equal(t, http.StatusOK, page.Status)
		require.NotContains(t, page.Body, `name="species"`)
		require.NotContains(t, page.Body, "bk-species-mine")
		require.Equal(t, http.StatusNotFound, owner.Post(t, app.BaseURL+"/species", url.Values{}).Status)

		form := owner.Get(t, app.BaseURL+"/trees/new").Body
		nejikan := speciesOption(t, form, "Magraner 'Nejikan'")
		kotobuki := speciesOption(t, form, "Pi negre japonès 'Kotobuki'")
		elm := speciesOption(t, form, "Om")
		addTree(t, owner, app, "Magraner del balcó", nejikan, "active")
		addTree(t, owner, app, "Kotobuki", kotobuki, "active")
		addTree(t, owner, app, "Kotobuki petit", kotobuki, "active")
		deadElm := addTree(t, owner, app, "Om antic", elm, "dead")

		page = owner.Get(t, app.BaseURL+"/species")
		require.True(t, isMine(page.Body, "Magraner 'Nejikan'"))
		require.True(t, isMine(page.Body, "Pi negre japonès 'Kotobuki'"))
		require.False(t, isMine(page.Body, "Om"))
		require.Contains(t, page.Body, "2 arbres actius")
		require.Contains(t, page.Body, "Només les meves (2)")
		ownFirst := `(?s)label="Les meves espècies">\s*<option value="` + nejikan + `">[^<]*</option>\s*<option value="` + kotobuki + `">`
		require.Regexp(t, ownFirst, owner.Get(t, app.BaseURL+"/trees/new").Body)

		page = owner.Post(t, app.BaseURL+"/trees/"+deadElm+"/edit", url.Values{"name": {"Om antic"}, "species": {elm}, "status": {"active"}})
		require.Equal(t, "/trees/"+deadElm+"?saved=updated", page.Path)
		require.True(t, isMine(owner.Get(t, app.BaseURL+"/species").Body, "Om"))

		page = anna.Get(t, app.BaseURL+"/species")
		require.NotContains(t, page.Body, "bk-species-mine")
		addTree(t, anna, app, "Om del pati", elm, "active")
		page = anna.Get(t, app.BaseURL+"/species")
		require.True(t, isMine(page.Body, "Om"))
		require.False(t, isMine(page.Body, "Magraner 'Nejikan'"))

		page = anna.Post(t, app.BaseURL+"/locale", url.Values{"locale": {"en"}, "redirect": {"/species"}})
		require.True(t, isMine(page.Body, "Field elm"))
		require.Contains(t, page.Body, "1 active tree")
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
		annaTree := addTree(t, anna, app, "Kokonoe", kokonoe, "active")
		require.Equal(t, http.StatusNotFound, anna.Post(t, app.BaseURL+"/admin/species/"+kokonoe+"/delete", url.Values{}).Status)

		page = owner.Post(t, app.BaseURL+"/admin/species/"+kokonoe+"/delete", url.Values{})
		require.Equal(t, http.StatusConflict, page.Status)
		require.Contains(t, page.Body, "algun usuari la té a la col·lecció")

		anna.Post(t, app.BaseURL+"/trees/"+annaTree+"/delete", url.Values{})
		page = owner.Post(t, app.BaseURL+"/admin/species/"+kokonoe+"/delete", url.Values{})
		require.Equal(t, "/admin/species?saved=deleted", page.Path)
		require.Contains(t, page.Body, "125 espècies")
		require.NotContains(t, page.Body, "Kokonoe")
	})
}
