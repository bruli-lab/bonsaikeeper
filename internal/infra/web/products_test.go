package web_test

import (
	"errors"
	"net/http"
	"net/url"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	duaxo = app.ProductView{
		ID: uuid.New(), Name: "Duaxo", Brand: "Compo", Type: "fungicide", Composition: "Difenoconazole 0.5%",
		Description: "Systemic fungicide.\nRepeat after 14 days.", Dose: "5 ml/L", Methods: []string{"spray"}, Catalog: true, Mine: true,
	}
	bioRend = app.ProductView{
		ID: uuid.New(), Name: "Bio-Rend", Brand: "Massó", Type: "fertilizer", Dose: "4 ml/L", Methods: []string{"spray", "watering"}, Catalog: true,
	}
	nettle = app.ProductView{
		ID: uuid.New(), Name: "Purí d'ortiga", Type: "insecticide", Dose: "1:10", Methods: []string{"spray"}, Mine: true, Editable: true,
	}
	productCatalog = []app.ProductView{duaxo, bioRend, nettle}
)

func withProducts(admin bool) func(o *envOptions) {
	return func(o *envOptions) {
		o.products = productCatalog
		o.admin = admin
	}
}

func validProductForm() url.Values {
	return url.Values{
		"scope": {"private"}, "name": {"Purí d'ortiga"}, "brand": {""}, "type": {"insecticide"}, "dose": {"1:10"},
		"methods": {"spray", "watering"}, "composition": {"Nettle"}, "description": {"Homemade."},
	}
}

func TestHandler_ProductsPage(t *testing.T) {
	t.Parallel()
	t.Run(`Given a user with catalog and own products,
	when the products page is requested,
	then it groups them by type, ticks the selection and counts the own ones`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withProducts(false))

		resp := e.get(t, "/products?saved=selection", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "<h2>Fungicides</h2>")
		require.Contains(t, resp.Body, "<h2>Adobs</h2>")
		require.NotContains(t, resp.Body, "<h2>Acaricides</h2>")
		require.Contains(t, resp.Body, `value="`+duaxo.ID.String()+`" checked aria-label="Duaxo"`)
		require.Contains(t, resp.Body, `value="`+bioRend.ID.String()+`" aria-label="Bio-Rend"`)
		require.NotContains(t, resp.Body, `value="`+nettle.ID.String()+`"`)
		require.Contains(t, resp.Body, `href="/products/`+nettle.ID.String()+`"`)
		require.Contains(t, resp.Body, "data-owned")
		require.Contains(t, resp.Body, `<strong data-selected-count>2</strong>`)
		require.Contains(t, resp.Body, "S&#39;han desat els teus productes.")
		require.Contains(t, resp.Body, `href="/products" aria-current="page"`)
		query, ok := e.queriesOf(app.ListProductsQueryName)[0].(app.ListProductsQuery)
		require.True(t, ok)
		require.Equal(t, e.user.ID, query.UserID)
	})

	t.Run(`Given no products at all,
	when the products page is requested,
	then it invites to add the first one`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, nil).get(t, "/products", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "Encara no hi ha cap producte.")
		require.NotContains(t, resp.Body, "data-filter-scope")
	})

	t.Run(`Given an anonymous visitor,
	when the products page is requested,
	then it is redirected to the login`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, nil).get(t, "/products", false)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/login?next=%2Fproducts", resp.Header.Get("Location"))
	})

	t.Run(`Given a failing query,
	when the products page is requested,
	then it shows the error page`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, nil)
		e.queries.HandleFunc = failingSpeciesQueries(e)

		resp := e.get(t, "/products", true)

		require.Equal(t, http.StatusInternalServerError, resp.StatusCode)
	})
}

func TestHandler_SelectProducts(t *testing.T) {
	t.Parallel()
	t.Run(`Given a logged in user,
	when the selection is submitted,
	then it saves the selected catalog products of that user`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withProducts(false))

		resp := e.post(t, "/products", url.Values{"products": {duaxo.ID.String(), bioRend.ID.String()}}, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/products?saved=selection", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.SelectProductsCmdName)[0].(app.SelectProductsCmd)
		require.True(t, ok)
		require.Equal(t, e.user.ID, cmd.UserID)
		require.Equal(t, []uuid.UUID{duaxo.ID, bioRend.ID}, cmd.ProductIDs)
	})

	t.Run(`Given an id that is not a uuid,
	when the selection is submitted,
	then it shows the products with an error and saves nothing`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withProducts(false))

		resp := e.post(t, "/products", url.Values{"products": {"nope"}}, true)

		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		require.Contains(t, resp.Body, "Algun dels productes triats ja no existeix.")
		require.Empty(t, e.commandsOf(app.SelectProductsCmdName))
	})

	t.Run(`Given a product that no longer exists,
	when the selection is submitted,
	then it shows the products with an error`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withProducts(false)(o)
			o.commandErrs[app.SelectProductsCmdName] = product.ErrNotFound
		})

		resp := e.post(t, "/products", url.Values{"products": {uuid.NewString()}}, true)

		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		require.Contains(t, resp.Body, "Algun dels productes triats ja no existeix.")
	})
}

func TestHandler_ProductPage(t *testing.T) {
	t.Parallel()
	t.Run(`Given a catalog product the member cannot edit,
	when its page is requested,
	then it shows the details without edit or delete actions`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withProducts(false))

		resp := e.get(t, "/products/"+duaxo.ID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "<h1>Duaxo</h1>")
		require.Contains(t, resp.Body, "Difenoconazole 0.5%")
		require.Contains(t, resp.Body, "Polvorització")
		require.Contains(t, resp.Body, "5 ml/L")
		require.Contains(t, resp.Body, "Producte del catàleg comú.")
		require.NotContains(t, resp.Body, "/edit")
		require.NotContains(t, resp.Body, "/delete")
		query, ok := e.queriesOf(app.FindProductQueryName)[0].(app.FindProductQuery)
		require.True(t, ok)
		require.Equal(t, e.user.ID, query.UserID)
	})

	t.Run(`Given an own product,
	when its page is requested after creating it,
	then it shows the message and the edit and delete actions`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withProducts(false)).get(t, "/products/"+nettle.ID.String()+"?saved=created", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "S&#39;ha afegit el producte.")
		require.Contains(t, resp.Body, "Producte propi: només el veus tu.")
		require.Contains(t, resp.Body, `href="/products/`+nettle.ID.String()+`/edit"`)
		require.Contains(t, resp.Body, `action="/products/`+nettle.ID.String()+`/delete"`)
		require.Contains(t, resp.Body, "Polvorització")
	})

	for _, path := range []string{"/products/" + uuid.NewString(), "/products/nope", "/products/" + duaxo.ID.String() + "/edit"} {
		t.Run(`Given the path `+path+` that is unknown or not editable,
		when it is requested,
		then it answers not found`, func(t *testing.T) {
			t.Parallel()

			resp := newEnv(t, withProducts(false)).get(t, path, true)

			require.Equal(t, http.StatusNotFound, resp.StatusCode)
		})
	}
}

func TestHandler_ProductForm(t *testing.T) {
	t.Parallel()
	t.Run(`Given a member,
	when the new product form is requested,
	then it creates private products without choosing the scope`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, nil).get(t, "/products/new?catalog=1", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `<input type="hidden" name="scope" value="private">`)
		require.NotContains(t, resp.Body, `id="scope-catalog"`)
		require.Contains(t, resp.Body, `id="method-granules"`)
	})

	t.Run(`Given an admin asking for a catalog product,
	when the new product form is requested,
	then the catalog scope is chosen`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withProducts(true)).get(t, "/products/new?catalog=1", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `id="scope-catalog" value="catalog" checked`)
	})

	t.Run(`Given an editable product,
	when its edit form is requested,
	then it is filled with the product`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withProducts(false)).get(t, "/products/"+nettle.ID.String()+"/edit", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `value="Purí d&#39;ortiga"`)
		require.Contains(t, resp.Body, `value="insecticide" selected`)
		require.Contains(t, resp.Body, `id="method-spray" value="spray" checked`)
		require.NotContains(t, resp.Body, `id="method-watering" value="watering" checked`)
		require.Contains(t, resp.Body, `action="/products/`+nettle.ID.String()+`/edit"`)
	})
}

func TestHandler_CreateProduct(t *testing.T) {
	t.Parallel()
	t.Run(`Given a valid form,
	when it is submitted,
	then it creates a private product and shows it`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, nil)

		resp := e.post(t, "/products/new", validProductForm(), true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		cmd, ok := e.commandsOf(app.CreateProductCmdName)[0].(app.CreateProductCmd)
		require.True(t, ok)
		require.Equal(t, "/products/"+cmd.ID.String()+"?saved=created", resp.Header.Get("Location"))
		require.Equal(t, e.user.ID, cmd.ActorID)
		require.False(t, cmd.Catalog)
		require.Equal(t, app.ProductInput{
			Name: "Purí d'ortiga", Type: "insecticide", Dose: "1:10", Methods: []string{"spray", "watering"}, Composition: "Nettle", Description: "Homemade.",
		}, cmd.Input)
	})

	t.Run(`Given an admin choosing the catalog,
	when the form is submitted,
	then it creates a catalog product`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withProducts(true))
		form := validProductForm()
		form.Set("scope", "catalog")

		resp := e.post(t, "/products/new", form, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		cmd, ok := e.commandsOf(app.CreateProductCmdName)[0].(app.CreateProductCmd)
		require.True(t, ok)
		require.True(t, cmd.Catalog)
	})

	tests := []struct {
		name           string
		err            error
		expectedStatus int
		expectedText   string
	}{
		{
			name: "no application method", err: product.ErrInvalidMethods,
			expectedStatus: http.StatusUnprocessableEntity, expectedText: "Tria almenys un mètode d&#39;aplicació.",
		},
		{
			name: "an unknown rotation family", err: product.ErrInvalidRotation,
			expectedStatus: http.StatusUnprocessableEntity, expectedText: "Tria una família de la llista.",
		},
		{
			name: "too many applications a year", err: product.ErrInvalidYearlyLimit,
			expectedStatus: http.StatusUnprocessableEntity, expectedText: "ha de ser un número de l&#39;1 al 52.",
		},
		{
			name: "a repeated name and brand", err: product.ErrNameInUse,
			expectedStatus: http.StatusUnprocessableEntity, expectedText: "Ja hi ha un producte amb aquest nom i aquesta marca.",
		},
		{name: "a member forcing the catalog", err: user.ErrForbidden, expectedStatus: http.StatusNotFound},
		{name: "an unexpected failure", err: errors.New("boom"), expectedStatus: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the form is submitted,
		then it answers `+http.StatusText(tt.expectedStatus), func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) { o.commandErrs[app.CreateProductCmdName] = tt.err })

			resp := e.post(t, "/products/new", validProductForm(), true)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			require.Contains(t, resp.Body, tt.expectedText)
			if tt.expectedStatus == http.StatusUnprocessableEntity {
				require.Contains(t, resp.Body, `value="Purí d&#39;ortiga"`)
				require.Contains(t, resp.Body, `id="method-watering" value="watering" checked`)
			}
		})
	}
}

func TestHandler_ProductRules(t *testing.T) {
	t.Parallel()
	t.Run(`Given an own oil with a yearly limit,
	when its page and its form are requested and the form is sent back,
	then both show the rules and the command carries them`, func(t *testing.T) {
		t.Parallel()
		oil := nettle
		oil.Rotation, oil.YearlyLimit = "oil", "3"
		e := newEnv(t, func(o *envOptions) { o.products = []app.ProductView{oil} })
		form := validProductForm()
		form.Set("rotation", "oil")
		form.Set("yearly_limit", "3")

		page := e.get(t, "/products/"+oil.ID.String(), true)
		edit := e.get(t, "/products/"+oil.ID.String()+"/edit", true)
		resp := e.post(t, "/products/"+oil.ID.String()+"/edit", form, true)

		require.Contains(t, page.Body, "<dd>Oli</dd>")
		require.Contains(t, page.Body, "<dd>3</dd>")
		require.Contains(t, edit.Body, `<option value="oil" selected>Oli</option>`)
		require.Contains(t, edit.Body, `name="yearly_limit" value="3"`)
		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		cmd, ok := e.commandsOf(app.UpdateProductCmdName)[0].(app.UpdateProductCmd)
		require.True(t, ok)
		require.Equal(t, "oil", cmd.Input.Rotation)
		require.Equal(t, "3", cmd.Input.YearlyLimit)
	})
}

func TestHandler_UpdateProduct(t *testing.T) {
	t.Parallel()
	t.Run(`Given a valid form,
	when it is submitted,
	then it updates the product and shows it`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withProducts(false))

		resp := e.post(t, "/products/"+nettle.ID.String()+"/edit", validProductForm(), true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/products/"+nettle.ID.String()+"?saved=updated", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.UpdateProductCmdName)[0].(app.UpdateProductCmd)
		require.True(t, ok)
		require.Equal(t, nettle.ID, cmd.ID)
		require.Equal(t, e.user.ID, cmd.ActorID)
	})

	for _, err := range []error{user.ErrForbidden, product.ErrNotFound} {
		t.Run(`Given the command fails with `+err.Error()+`,
		when the form is submitted,
		then it answers not found`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) { o.commandErrs[app.UpdateProductCmdName] = err })

			resp := e.post(t, "/products/"+duaxo.ID.String()+"/edit", validProductForm(), true)

			require.Equal(t, http.StatusNotFound, resp.StatusCode)
		})
	}
}

func TestHandler_DeleteProduct(t *testing.T) {
	t.Parallel()
	t.Run(`Given an own product,
	when it is deleted,
	then it goes back to the list with a message`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withProducts(false))

		resp := e.post(t, "/products/"+nettle.ID.String()+"/delete", url.Values{}, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/products?saved=deleted", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.DeleteProductCmdName)[0].(app.DeleteProductCmd)
		require.True(t, ok)
		require.Equal(t, nettle.ID, cmd.ID)
		require.Equal(t, e.user.ID, cmd.ActorID)
	})

	t.Run(`Given a catalog product somebody uses,
	when the admin deletes it,
	then it shows the product with a conflict`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withProducts(true)(o)
			o.commandErrs[app.DeleteProductCmdName] = product.ErrInUse
		})

		resp := e.post(t, "/products/"+duaxo.ID.String()+"/delete", url.Values{}, true)

		require.Equal(t, http.StatusConflict, resp.StatusCode)
		require.Contains(t, resp.Body, "No es pot esborrar: algun usuari el té marcat o s&#39;ha fet servir en alguna aplicació o regla.")
		require.Contains(t, resp.Body, "<h1>Duaxo</h1>")
	})

	tests := []struct {
		name           string
		err            error
		expectedStatus int
	}{
		{name: "a product the user cannot edit", err: user.ErrForbidden, expectedStatus: http.StatusNotFound},
		{name: "an unknown product", err: product.ErrNotFound, expectedStatus: http.StatusNotFound},
		{name: "an unexpected failure", err: errors.New("boom"), expectedStatus: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when it is deleted,
		then it answers `+http.StatusText(tt.expectedStatus), func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) { o.commandErrs[app.DeleteProductCmdName] = tt.err })

			resp := e.post(t, "/products/"+duaxo.ID.String()+"/delete", url.Values{}, true)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
		})
	}
}
