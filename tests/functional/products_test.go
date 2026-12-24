//go:build functional

package functional_test

import (
	"net/http"
	"net/url"
	"regexp"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/tests/harness"
	"github.com/stretchr/testify/require"
)

var createdProduct = regexp.MustCompile(`^/products/([0-9a-f-]{36})\?saved=created$`)

func createProduct(t *testing.T, b *harness.Browser, app *harness.App, form url.Values) string {
	t.Helper()
	page := b.Post(t, app.BaseURL+"/products/new", form)
	match := createdProduct.FindStringSubmatch(page.Path)
	require.NotNil(t, match, page.Path)
	return match[1]
}

func TestProducts(t *testing.T) {
	t.Parallel()
	t.Run(`Given the owner, who is the admin, and a member,
	when they add catalog and own products and tick the ones they use,
	then the catalog is shared, own products are private and only their owner can change them`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL), Registration: true})
		owner := setUpOwner(t, app)
		anna := harness.NewBrowser(t)
		anna.Post(t, app.BaseURL+"/register", url.Values{"name": {"Anna"}, "email": {"anna@example.com"}, "password": {ownerPassword}})

		page := owner.Get(t, app.BaseURL+"/products")
		require.Equal(t, http.StatusOK, page.Status)
		for _, name := range []string{"Sulfatodyo", "Re-cobre", "Bio-Rend", "Duaxo", "Aliette", "Sal d&#39;Epsom"} {
			require.Contains(t, page.Body, name)
		}

		topas := createProduct(t, owner, app, url.Values{
			"scope": {"catalog"}, "name": {"Topas"}, "brand": {"Syngenta"}, "type": {"fungicide"}, "dose": {"0.5 ml/L"},
			"methods": {"spray"}, "composition": {"Penconazole"}, "description": {"Systemic fungicide."},
		})
		page = owner.Post(t, app.BaseURL+"/products/new", url.Values{
			"scope": {"catalog"}, "name": {"duaxo"}, "brand": {"COMPO"}, "type": {"fungicide"}, "methods": {"spray"},
		})
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		require.Contains(t, page.Body, "Ja hi ha un producte amb aquest nom i aquesta marca.")

		page = anna.Post(t, app.BaseURL+"/products/new", url.Values{"scope": {"catalog"}, "name": {"Fake"}, "type": {"other"}, "methods": {"other"}})
		require.Equal(t, http.StatusNotFound, page.Status)
		nettle := createProduct(t, anna, app, url.Values{
			"scope": {"private"}, "name": {"Purí d'ortiga"}, "type": {"insecticide"}, "dose": {"1:10"}, "methods": {"spray", "watering"},
		})
		page = anna.Post(t, app.BaseURL+"/products/new", url.Values{"name": {"Res"}, "type": {"other"}})
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		require.Contains(t, page.Body, "Tria almenys un mètode d&#39;aplicació.")

		page = anna.Get(t, app.BaseURL+"/products")
		require.Contains(t, page.Body, "Topas")
		require.Contains(t, page.Body, "Purí d&#39;ortiga")
		require.False(t, isChecked(page.Body, topas))
		require.Contains(t, page.Body, `<strong data-selected-count>1</strong>`)
		page = anna.Post(t, app.BaseURL+"/products", url.Values{"products": {topas}})
		require.Equal(t, "/products?saved=selection", page.Path)
		require.True(t, isChecked(page.Body, topas))
		require.Contains(t, page.Body, `<strong data-selected-count>2</strong>`)
		require.Equal(t, http.StatusUnprocessableEntity, anna.Post(t, app.BaseURL+"/products", url.Values{"products": {nettle}}).Status)

		require.Equal(t, http.StatusNotFound, anna.Get(t, app.BaseURL+"/products/"+topas+"/edit").Status)
		require.Equal(t, http.StatusNotFound, anna.Post(t, app.BaseURL+"/products/"+topas+"/delete", url.Values{}).Status)
		page = owner.Get(t, app.BaseURL+"/products")
		require.NotContains(t, page.Body, "ortiga")
		require.False(t, isChecked(page.Body, topas))
		require.Equal(t, http.StatusNotFound, owner.Get(t, app.BaseURL+"/products/"+nettle).Status)
		require.Equal(t, http.StatusNotFound, owner.Post(t, app.BaseURL+"/products/"+nettle+"/delete", url.Values{}).Status)

		page = anna.Post(t, app.BaseURL+"/products/"+nettle+"/edit", url.Values{
			"name": {"Purí d'ortiga"}, "type": {"insecticide"}, "dose": {"1:20"}, "methods": {"watering"},
		})
		require.Equal(t, "/products/"+nettle+"?saved=updated", page.Path)
		require.Contains(t, page.Body, "1:20")
		require.Contains(t, page.Body, "Reg")

		page = owner.Post(t, app.BaseURL+"/products/"+topas+"/delete", url.Values{})
		require.Equal(t, http.StatusConflict, page.Status)
		require.Contains(t, page.Body, "No es pot esborrar: algun usuari el té marcat o s&#39;ha fet servir en alguna aplicació o regla.")

		page = anna.Post(t, app.BaseURL+"/products/"+nettle+"/delete", url.Values{})
		require.Equal(t, "/products?saved=deleted", page.Path)
		require.NotContains(t, page.Body, "ortiga")
		anna.Post(t, app.BaseURL+"/products", url.Values{})
		page = owner.Post(t, app.BaseURL+"/products/"+topas+"/delete", url.Values{})
		require.Equal(t, "/products?saved=deleted", page.Path)
		require.NotContains(t, page.Body, "Topas")
	})
}
