package web

import (
	"errors"
	"net/http"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/species"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/google/uuid"
)

const (
	pageSpecies   = "species"
	adminBasePath = "/admin/species"
)

type speciesGroup struct {
	Key   string
	Items []app.SpeciesView
}

type speciesPageData struct {
	Groups []speciesGroup
	Mine   int
}

func (a *server) findAllSpecies(r *http.Request) ([]app.SpeciesView, error) {
	u, _ := currentUser(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.ListSpeciesQuery{UserID: u.ID, Locale: localizerFrom(r.Context()).Locale()})
	if err != nil {
		return nil, err
	}
	views, ok := result.([]app.SpeciesView)
	if !ok {
		return nil, errUnexpectedResult
	}
	return views, nil
}

func groupSpecies(views []app.SpeciesView) (groups []speciesGroup, mine int) {
	groups = make([]speciesGroup, 0, len(species.Groups))
	for _, g := range species.Groups {
		group := speciesGroup{Key: g.String()}
		for i := range views {
			if views[i].Group != g.String() {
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

func (a *server) speciesPage(w http.ResponseWriter, r *http.Request) {
	views, err := a.findAllSpecies(r)
	if err != nil {
		a.fail(w, r, "Error listing species", err)
		return
	}
	data := &speciesPageData{}
	data.Groups, data.Mine = groupSpecies(views)
	a.render(w, r, http.StatusOK, &view{Template: "species.html", Page: pageSpecies, TitleKey: "species.title", Data: data})
}

func (a *server) requireAdmin(next http.Handler) http.Handler {
	return a.requireUser(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, _ := currentUser(r.Context()); !u.IsAdmin {
			a.notFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	}))
}

var adminSavedMessages = map[string]string{
	"created": "admin.species.created",
	"updated": "admin.species.updated",
	"deleted": "admin.species.deleted",
}

type adminSpeciesData struct {
	Species []app.SpeciesView
	Saved   string
}

func (a *server) adminSpecies(w http.ResponseWriter, r *http.Request) {
	views, err := a.findAllSpecies(r)
	if err != nil {
		a.fail(w, r, "Error listing species", err)
		return
	}
	data := &adminSpeciesData{Species: views}
	if key, ok := adminSavedMessages[r.URL.Query().Get("saved")]; ok {
		data.Saved = localizerFrom(r.Context()).T(key)
	}
	a.render(w, r, http.StatusOK, &view{Template: "admin_species.html", Page: pageSpecies, TitleKey: "admin.species.title", Data: data})
}

type speciesForm struct {
	ID       string
	Input    app.SpeciesInput
	Groups   []species.Group
	Foliages []species.Foliage
	Error    string
}

func (f *speciesForm) setError(message string) { f.Error = message }

func speciesInputFrom(r *http.Request) app.SpeciesInput {
	return app.SpeciesInput{
		ScientificName: r.PostFormValue("scientific_name"),
		Catalan:        r.PostFormValue("name_ca"),
		English:        r.PostFormValue("name_en"),
		Family:         r.PostFormValue("family"),
		Group:          r.PostFormValue("group"),
		Foliage:        r.PostFormValue("foliage"),
	}
}

func (a *server) renderSpeciesForm(w http.ResponseWriter, r *http.Request, status int, form *speciesForm) {
	form.Groups, form.Foliages = species.Groups, species.Foliages
	titleKey := "admin.species.new"
	if form.ID != "" {
		titleKey = "admin.species.edit"
	}
	a.render(w, r, status, &view{Template: "admin_species_form.html", Page: pageSpecies, TitleKey: titleKey, Data: form})
}

func (a *server) newSpeciesForm(w http.ResponseWriter, r *http.Request) {
	a.renderSpeciesForm(w, r, http.StatusOK, &speciesForm{})
}

func (a *server) createSpecies(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	form := &speciesForm{Input: speciesInputFrom(r)}
	cmd := app.CreateSpeciesCmd{ID: uuid.New(), ActorID: u.ID, Input: form.Input, At: time.Now()}
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		a.speciesCommandError(w, r, err, form)
		return
	}
	http.Redirect(w, r, adminBasePath+"?saved=created", http.StatusSeeOther)
}

func (a *server) editSpeciesForm(w http.ResponseWriter, r *http.Request) {
	form, ok := a.loadSpeciesForm(w, r)
	if !ok {
		return
	}
	a.renderSpeciesForm(w, r, http.StatusOK, form)
}

func (a *server) loadSpeciesForm(w http.ResponseWriter, r *http.Request) (*speciesForm, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return nil, false
	}
	result, err := a.opts.Queries.Handle(r.Context(), app.FindSpeciesQuery{ID: id, Locale: localizerFrom(r.Context()).Locale()})
	switch {
	case errors.Is(err, species.ErrNotFound):
		a.notFound(w, r)
		return nil, false
	case err != nil:
		a.fail(w, r, "Error finding species", err)
		return nil, false
	}
	v, ok := result.(app.SpeciesView)
	if !ok {
		a.fail(w, r, "Error finding species", errUnexpectedResult)
		return nil, false
	}
	return &speciesForm{ID: v.ID.String(), Input: app.SpeciesInput{
		ScientificName: v.ScientificName, Catalan: v.Catalan, English: v.English, Family: v.Family, Group: v.Group, Foliage: v.Foliage,
	}}, true
}

func (a *server) updateSpecies(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	u, _ := currentUser(r.Context())
	form := &speciesForm{ID: id.String(), Input: speciesInputFrom(r)}
	cmd := app.UpdateSpeciesCmd{ID: id, ActorID: u.ID, Input: form.Input, At: time.Now()}
	if _, err = a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		a.speciesCommandError(w, r, err, form)
		return
	}
	http.Redirect(w, r, adminBasePath+"?saved=updated", http.StatusSeeOther)
}

func (a *server) deleteSpecies(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	u, _ := currentUser(r.Context())
	_, err = a.opts.Commands.Handle(r.Context(), app.DeleteSpeciesCmd{ID: id, ActorID: u.ID})
	if errors.Is(err, species.ErrInUse) {
		form, ok := a.loadSpeciesForm(w, r)
		if !ok {
			return
		}
		form.Error = localizerFrom(r.Context()).T("error.species.in_use")
		a.renderSpeciesForm(w, r, http.StatusConflict, form)
		return
	}
	if err != nil {
		a.speciesCommandError(w, r, err, &speciesForm{ID: id.String()})
		return
	}
	http.Redirect(w, r, adminBasePath+"?saved=deleted", http.StatusSeeOther)
}

func (a *server) speciesCommandError(w http.ResponseWriter, r *http.Request, err error, form *speciesForm) {
	if errors.Is(err, user.ErrForbidden) || (form.ID != "" && errors.Is(err, species.ErrNotFound)) {
		a.notFound(w, r)
		return
	}
	a.formError(w, r, err, form, func(status int) { a.renderSpeciesForm(w, r, status, form) })
}
