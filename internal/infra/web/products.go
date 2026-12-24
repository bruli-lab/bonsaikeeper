package web

import (
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/google/uuid"
)

const (
	pageProducts     = "products"
	productsPath     = "/products"
	productsField    = "products"
	scopeCatalog     = "catalog"
	scopePrivate     = "private"
	productsSavedKey = "saved"
)

var productSavedMessages = map[string]string{
	"selection":     "products.saved.selection",
	"created":       "products.saved.created",
	"updated":       "products.saved.updated",
	"deleted":       "products.saved.deleted",
	"label":         "products.saved.label",
	"label_deleted": "products.saved.label_deleted",
}

type productGroup struct {
	Key   string
	Items []app.ProductView
}

type productsPageData struct {
	Groups []productGroup
	Types  []product.Type
	Mine   int
	Empty  bool
	Saved  string
	Error  string
}

func (d *productsPageData) setError(message string) { d.Error = message }

func groupProducts(views []app.ProductView) (groups []productGroup, mine int) {
	groups = make([]productGroup, 0, len(product.Types))
	for _, t := range product.Types {
		group := productGroup{Key: t.String()}
		for i := range views {
			if views[i].Type != t.String() {
				continue
			}
			group.Items = append(group.Items, views[i])
			if views[i].Mine {
				mine++
			}
		}
		if len(group.Items) > 0 {
			groups = append(groups, group)
		}
	}
	return groups, mine
}

func (a *server) productsPage(w http.ResponseWriter, r *http.Request) {
	data := &productsPageData{}
	if key, ok := productSavedMessages[r.URL.Query().Get(productsSavedKey)]; ok {
		data.Saved = localizerFrom(r.Context()).T(key)
	}
	a.renderProducts(w, r, http.StatusOK, data)
}

func (a *server) renderProducts(w http.ResponseWriter, r *http.Request, status int, data *productsPageData) {
	u, _ := currentUser(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.ListProductsQuery{UserID: u.ID, Locale: localizerFrom(r.Context()).Locale()})
	if err != nil {
		a.fail(w, r, "Error listing products", err)
		return
	}
	views, ok := result.([]app.ProductView)
	if !ok {
		a.fail(w, r, "Error listing products", errUnexpectedResult)
		return
	}
	data.Groups, data.Mine = groupProducts(views)
	data.Types, data.Empty = product.Types, len(views) == 0
	a.render(w, r, status, &view{Template: "products.html", Page: pageProducts, TitleKey: "products.title", Data: data})
}

func (a *server) selectProducts(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	u, _ := currentUser(r.Context())
	data := &productsPageData{}
	ids := make([]uuid.UUID, 0, len(r.PostForm[productsField]))
	for _, value := range r.PostForm[productsField] {
		id, err := uuid.Parse(value)
		if err != nil {
			data.Error = localizerFrom(r.Context()).T("error.product.unknown")
			a.renderProducts(w, r, http.StatusUnprocessableEntity, data)
			return
		}
		ids = append(ids, id)
	}
	if _, err := a.opts.Commands.Handle(r.Context(), app.SelectProductsCmd{UserID: u.ID, ProductIDs: ids, At: time.Now()}); err != nil {
		a.formError(w, r, err, data, func(status int) { a.renderProducts(w, r, status, data) })
		return
	}
	http.Redirect(w, r, productsPath+"?saved=selection", http.StatusSeeOther)
}

type productDetailData struct {
	Product app.ProductView
	Label   string
	Limits  uploadLimits
	Saved   string
	Error   string
}

func (a *server) findProduct(w http.ResponseWriter, r *http.Request) (app.ProductView, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return app.ProductView{}, false
	}
	u, _ := currentUser(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.FindProductQuery{ID: id, UserID: u.ID})
	switch {
	case errors.Is(err, product.ErrNotFound):
		a.notFound(w, r)
		return app.ProductView{}, false
	case err != nil:
		a.fail(w, r, "Error finding product", err)
		return app.ProductView{}, false
	}
	v, ok := result.(app.ProductView)
	if !ok {
		a.fail(w, r, "Error finding product", errUnexpectedResult)
		return app.ProductView{}, false
	}
	return v, true
}

func (a *server) productPage(w http.ResponseWriter, r *http.Request) {
	v, ok := a.findProduct(w, r)
	if !ok {
		return
	}
	data := &productDetailData{Product: v}
	if key, found := productSavedMessages[r.URL.Query().Get(productsSavedKey)]; found {
		data.Saved = localizerFrom(r.Context()).T(key)
	}
	a.renderProductDetail(w, r, http.StatusOK, data)
}

func (a *server) renderProductDetail(w http.ResponseWriter, r *http.Request, status int, data *productDetailData) {
	data.Limits, data.Label = limits, idOrEmpty(data.Product.LabelID)
	a.render(w, r, status, &view{Template: "product.html", Page: pageProducts, TitleKey: "products.details", Data: data})
}

type methodOption struct {
	Value   string
	Checked bool
}

type productForm struct {
	ID          string
	Scope       string
	ChooseScope bool
	Input       app.ProductInput
	Types       []product.Type
	Methods     []methodOption
	Rotations   []product.Rotation
	MaxLimit    int
	Error       string
}

func (f *productForm) setError(message string) { f.Error = message }

func productInputFrom(r *http.Request) app.ProductInput {
	_ = r.ParseForm()
	return app.ProductInput{
		Name:        r.PostFormValue("name"),
		Brand:       r.PostFormValue("brand"),
		Type:        r.PostFormValue("type"),
		Composition: r.PostFormValue("composition"),
		Description: r.PostFormValue("description"),
		Dose:        r.PostFormValue("dose"),
		Methods:     r.PostForm["methods"],
		Rotation:    r.PostFormValue("rotation"),
		YearlyLimit: r.PostFormValue("yearly_limit"),
	}
}

func (a *server) renderProductForm(w http.ResponseWriter, r *http.Request, status int, form *productForm) {
	form.Types, form.Rotations, form.MaxLimit = product.Types, product.Rotations, product.MaxYearlyLimit
	form.Methods = make([]methodOption, 0, len(product.Methods))
	for _, m := range product.Methods {
		form.Methods = append(form.Methods, methodOption{Value: m.String(), Checked: slices.Contains(form.Input.Methods, m.String())})
	}
	titleKey := "products.new"
	if form.ID != "" {
		titleKey = "products.edit_title"
	}
	a.render(w, r, status, &view{Template: "product_form.html", Page: pageProducts, TitleKey: titleKey, Data: form})
}

func (a *server) newProductForm(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	form := &productForm{Scope: scopePrivate, ChooseScope: u.IsAdmin}
	if u.IsAdmin && r.URL.Query().Get("catalog") == "1" {
		form.Scope = scopeCatalog
	}
	a.renderProductForm(w, r, http.StatusOK, form)
}

func (a *server) createProduct(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	form := &productForm{Scope: scopePrivate, ChooseScope: u.IsAdmin, Input: productInputFrom(r)}
	if r.PostFormValue("scope") == scopeCatalog {
		form.Scope = scopeCatalog
	}
	cmd := app.CreateProductCmd{ID: uuid.New(), ActorID: u.ID, Catalog: form.Scope == scopeCatalog, Input: form.Input, At: time.Now()}
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		a.productCommandError(w, r, err, form)
		return
	}
	http.Redirect(w, r, productsPath+"/"+cmd.ID.String()+"?saved=created", http.StatusSeeOther)
}

func (a *server) editProductForm(w http.ResponseWriter, r *http.Request) {
	v, ok := a.findProduct(w, r)
	if !ok {
		return
	}
	if !v.Editable {
		a.notFound(w, r)
		return
	}
	a.renderProductForm(w, r, http.StatusOK, &productForm{ID: v.ID.String(), Scope: productScope(v.Catalog), Input: app.ProductInput{
		Name: v.Name, Brand: v.Brand, Type: v.Type, Composition: v.Composition, Description: v.Description, Dose: v.Dose, Methods: v.Methods,
		Rotation: v.Rotation, YearlyLimit: v.YearlyLimit,
	}})
}

func productScope(catalog bool) string {
	if catalog {
		return scopeCatalog
	}
	return scopePrivate
}

func (a *server) updateProduct(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	u, _ := currentUser(r.Context())
	form := &productForm{ID: id.String(), Scope: productScope(r.PostFormValue("scope") == scopeCatalog), Input: productInputFrom(r)}
	cmd := app.UpdateProductCmd{ID: id, ActorID: u.ID, Input: form.Input, At: time.Now()}
	if _, err = a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		a.productCommandError(w, r, err, form)
		return
	}
	http.Redirect(w, r, productsPath+"/"+id.String()+"?saved=updated", http.StatusSeeOther)
}

func (a *server) deleteProduct(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	u, _ := currentUser(r.Context())
	_, err = a.opts.Commands.Handle(r.Context(), app.DeleteProductCmd{ID: id, ActorID: u.ID})
	switch {
	case errors.Is(err, product.ErrInUse):
		v, ok := a.findProduct(w, r)
		if !ok {
			return
		}
		a.renderProductDetail(w, r, http.StatusConflict, &productDetailData{Product: v, Error: localizerFrom(r.Context()).T("error.product.in_use")})
	case errors.Is(err, user.ErrForbidden), errors.Is(err, product.ErrNotFound):
		a.notFound(w, r)
	case err != nil:
		a.fail(w, r, "Error deleting product", err)
	default:
		http.Redirect(w, r, productsPath+"?saved=deleted", http.StatusSeeOther)
	}
}

func (a *server) productCommandError(w http.ResponseWriter, r *http.Request, err error, form *productForm) {
	if errors.Is(err, user.ErrForbidden) || errors.Is(err, product.ErrNotFound) {
		a.notFound(w, r)
		return
	}
	a.formError(w, r, err, form, func(status int) { a.renderProductForm(w, r, status, form) })
}
