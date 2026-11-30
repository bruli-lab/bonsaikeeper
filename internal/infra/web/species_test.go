package web_test

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/species"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	kotobuki = app.SpeciesView{
		ID: uuid.New(), Name: "Pi negre japonès 'Kotobuki'", Catalan: "Pi negre japonès 'Kotobuki'", English: "Japanese black pine 'Kotobuki'",
		ScientificName: "Pinus thunbergii 'Kotobuki'", Family: "Pinaceae", Group: "conifer", Foliage: "evergreen", Selected: true,
	}
	nejikan = app.SpeciesView{
		ID: uuid.New(), Name: "Magraner 'Nejikan'", Catalan: "Magraner 'Nejikan'", English: "Pomegranate 'Nejikan'",
		ScientificName: "Punica granatum 'Nejikan'", Family: "Lythraceae", Group: "broadleaf", Foliage: "deciduous",
	}
	catalog = []app.SpeciesView{nejikan, kotobuki}
)

func withCatalog(admin bool) func(o *envOptions) {
	return func(o *envOptions) {
		o.species = catalog
		o.admin = admin
	}
}

func TestHandler_SpeciesPage(t *testing.T) {
	t.Parallel()
	t.Run(`Given a member and the catalog,
	when the species page is requested,
	then it shows the catalog grouped with the selection of the user and no admin link`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withCatalog(false))

		resp := e.get(t, "/species?saved=1", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "<h2>Coníferes</h2>")
		require.Contains(t, resp.Body, "<h2>Frondoses</h2>")
		require.NotContains(t, resp.Body, "Tropicals i d&#39;interior")
		require.Regexp(t, `value="`+kotobuki.ID.String()+`" checked`, resp.Body)
		require.NotContains(t, resp.Body, `value="`+nejikan.ID.String()+`" checked`)
		require.Contains(t, resp.Body, `<strong data-selected-count>1</strong>`)
		require.Contains(t, resp.Body, "S&#39;han desat les teves espècies.")
		require.Contains(t, resp.Body, `href="/species" aria-current="page"`)
		require.NotContains(t, resp.Body, "/admin/species")
		query, ok := e.queriesOf(app.ListSpeciesQueryName)[0].(app.ListSpeciesQuery)
		require.True(t, ok)
		require.Equal(t, e.user.ID, query.UserID)
		require.Equal(t, "ca", query.Locale)
	})

	t.Run(`Given an admin,
	when the species page is requested,
	then it links to the catalog management`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withCatalog(true)).get(t, "/species", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `href="/admin/species"`)
	})

	t.Run(`Given a failing query,
	when the species page is requested,
	then it shows the error page`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, nil)
		e.queries.HandleFunc = failingSpeciesQueries(e)

		resp := e.get(t, "/species", true)

		require.Equal(t, http.StatusInternalServerError, resp.StatusCode)
	})
}

func TestHandler_SelectSpecies(t *testing.T) {
	t.Parallel()
	t.Run(`Given a logged in user,
	when the selection is submitted,
	then it saves the selected species of that user`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withCatalog(false))

		resp := e.post(t, "/species", url.Values{"species": {kotobuki.ID.String(), nejikan.ID.String()}}, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/species?saved=1", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.SelectSpeciesCmdName)[0].(app.SelectSpeciesCmd)
		require.True(t, ok)
		require.Equal(t, e.user.ID, cmd.UserID)
		require.Equal(t, []uuid.UUID{kotobuki.ID, nejikan.ID}, cmd.SpeciesIDs)
	})

	t.Run(`Given an empty selection,
	when it is submitted,
	then it saves no species`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withCatalog(false))

		resp := e.post(t, "/species", url.Values{}, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		cmd, ok := e.commandsOf(app.SelectSpeciesCmdName)[0].(app.SelectSpeciesCmd)
		require.True(t, ok)
		require.Empty(t, cmd.SpeciesIDs)
	})

	tests := []struct {
		name, value    string
		err            error
		expectedStatus int
	}{
		{name: "an invalid id", value: "not-an-id", expectedStatus: http.StatusUnprocessableEntity},
		{name: "a species deleted meanwhile", value: uuid.NewString(), err: species.ErrNotFound, expectedStatus: http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the selection is submitted,
		then it shows the error`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				o.species = catalog
				o.commandErrs[app.SelectSpeciesCmdName] = tt.err
			})

			resp := e.post(t, "/species", url.Values{"species": {tt.value}}, true)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			require.Contains(t, resp.Body, "Alguna de les espècies triades ja no existeix.")
		})
	}
}

func TestHandler_AdminSpeciesAccess(t *testing.T) {
	t.Parallel()
	requests := []struct{ method, path string }{
		{http.MethodGet, "/admin/species"},
		{http.MethodGet, "/admin/species/new"},
		{http.MethodPost, "/admin/species"},
		{http.MethodGet, "/admin/species/" + nejikan.ID.String()},
		{http.MethodPost, "/admin/species/" + nejikan.ID.String()},
		{http.MethodPost, "/admin/species/" + nejikan.ID.String() + "/delete"},
	}
	for _, req := range requests {
		t.Run(`Given a member,
		when `+req.method+` `+req.path+` is requested,
		then it answers not found and runs no command`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, withCatalog(false))

			var resp response
			if req.method == http.MethodGet {
				resp = e.get(t, req.path, true)
			} else {
				resp = e.post(t, req.path, url.Values{"scientific_name": {"x"}}, true)
			}

			require.Equal(t, http.StatusNotFound, resp.StatusCode)
			require.Empty(t, e.commands.HandleCalls())
		})

		t.Run(`Given an anonymous visitor,
		when `+req.method+` `+req.path+` is requested,
		then it is sent to the login page`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, withCatalog(false))

			var resp response
			if req.method == http.MethodGet {
				resp = e.get(t, req.path, false)
			} else {
				resp = e.post(t, req.path, url.Values{}, false)
			}

			require.Equal(t, http.StatusSeeOther, resp.StatusCode)
			require.Contains(t, resp.Header.Get("Location"), "/login")
		})
	}
}

func TestHandler_AdminSpecies(t *testing.T) {
	t.Parallel()
	t.Run(`Given an admin,
	when the catalog is requested,
	then it lists every species with a link to edit it`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withCatalog(true)).get(t, "/admin/species?saved=deleted", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `href="/admin/species/`+nejikan.ID.String()+`"`)
		require.Contains(t, resp.Body, "Punica granatum &#39;Nejikan&#39;")
		require.Contains(t, resp.Body, "2 espècies")
		require.Contains(t, resp.Body, "S&#39;ha esborrat l&#39;espècie.")
	})

	t.Run(`Given an admin,
	when the new species form is requested,
	then it shows the empty form`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withCatalog(true)).get(t, "/admin/species/new", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `action="/admin/species"`)
		require.Contains(t, resp.Body, `<option value="tropical">Tropicals i d&#39;interior</option>`)
		require.NotContains(t, resp.Body, "/delete")
	})

	t.Run(`Given an admin,
	when a new species is submitted,
	then it creates it with the form values`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withCatalog(true))

		resp := e.post(t, "/admin/species", speciesFormValues(), true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/admin/species?saved=created", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.CreateSpeciesCmdName)[0].(app.CreateSpeciesCmd)
		require.True(t, ok)
		require.NotEqual(t, uuid.Nil, cmd.ID)
		require.Equal(t, e.user.ID, cmd.ActorID)
		require.Equal(t, app.SpeciesInput{
			ScientificName: "Pinus parviflora 'Zuisho'", Catalan: "Pi blanc japonès 'Zuisho'", English: "Japanese white pine 'Zuisho'",
			Family: "Pinaceae", Group: "conifer", Foliage: "evergreen",
		}, cmd.Input)
	})

	t.Run(`Given an admin and an existing species,
	when the edit form is requested,
	then it shows the stored values and the delete button`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withCatalog(true)).get(t, "/admin/species/"+nejikan.ID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `value="Punica granatum &#39;Nejikan&#39;"`)
		require.Contains(t, resp.Body, `value="Pomegranate &#39;Nejikan&#39;"`)
		require.Contains(t, resp.Body, `<option value="deciduous" selected>Caducifoli</option>`)
		require.Contains(t, resp.Body, `action="/admin/species/`+nejikan.ID.String()+`/delete"`)
	})

	t.Run(`Given an admin,
	when a species is updated,
	then it updates it with the form values`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withCatalog(true))

		resp := e.post(t, "/admin/species/"+nejikan.ID.String(), speciesFormValues(), true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/admin/species?saved=updated", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.UpdateSpeciesCmdName)[0].(app.UpdateSpeciesCmd)
		require.True(t, ok)
		require.Equal(t, nejikan.ID, cmd.ID)
		require.Equal(t, "Pinus parviflora 'Zuisho'", cmd.Input.ScientificName)
	})

	t.Run(`Given an admin,
	when a species is deleted,
	then it deletes it`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withCatalog(true))

		resp := e.post(t, "/admin/species/"+nejikan.ID.String()+"/delete", url.Values{}, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/admin/species?saved=deleted", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.DeleteSpeciesCmdName)[0].(app.DeleteSpeciesCmd)
		require.True(t, ok)
		require.Equal(t, nejikan.ID, cmd.ID)
		require.Equal(t, e.user.ID, cmd.ActorID)
	})
}

func TestHandler_AdminSpeciesErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, method, path string
		cmdName            string
		err                error
		expectedStatus     int
		expectedText       string
	}{
		{
			name: "an invalid new species", path: "/admin/species", cmdName: app.CreateSpeciesCmdName, err: species.ErrInvalidName,
			expectedStatus: http.StatusUnprocessableEntity, expectedText: "Escriu el nom en català i en anglès",
		},
		{
			name: "a repeated scientific name", path: "/admin/species", cmdName: app.CreateSpeciesCmdName, err: species.ErrScientificNameInUse,
			expectedStatus: http.StatusUnprocessableEntity, expectedText: "Ja hi ha una espècie amb aquest nom científic.",
		},
		{
			name: "a user that is no longer admin", path: "/admin/species", cmdName: app.CreateSpeciesCmdName, err: user.ErrForbidden,
			expectedStatus: http.StatusNotFound, expectedText: "Pàgina no trobada",
		},
		{
			name: "an unexpected error", path: "/admin/species", cmdName: app.CreateSpeciesCmdName, err: errTest,
			expectedStatus: http.StatusInternalServerError, expectedText: "Alguna cosa ha fallat",
		},
		{
			name: "an invalid update", path: "/admin/species/" + nejikan.ID.String(), cmdName: app.UpdateSpeciesCmdName, err: species.ErrInvalidFoliage,
			expectedStatus: http.StatusUnprocessableEntity, expectedText: "Tria el tipus de fullatge.",
		},
		{
			name: "an update of a deleted species", path: "/admin/species/" + nejikan.ID.String(), cmdName: app.UpdateSpeciesCmdName, err: species.ErrNotFound,
			expectedStatus: http.StatusNotFound, expectedText: "Pàgina no trobada",
		},
		{
			name: "the deletion of a species in use", path: "/admin/species/" + nejikan.ID.String() + "/delete", cmdName: app.DeleteSpeciesCmdName,
			err: species.ErrInUse, expectedStatus: http.StatusConflict, expectedText: "algun usuari la té a la col·lecció",
		},
		{
			name: "the deletion of an unknown species", path: "/admin/species/" + nejikan.ID.String() + "/delete", cmdName: app.DeleteSpeciesCmdName,
			err: species.ErrNotFound, expectedStatus: http.StatusNotFound, expectedText: "Pàgina no trobada",
		},
		{
			name: "an invalid id", path: "/admin/species/not-an-id", cmdName: app.UpdateSpeciesCmdName,
			expectedStatus: http.StatusNotFound, expectedText: "Pàgina no trobada",
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the form is submitted,
		then it answers with the expected error`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				o.species = catalog
				o.admin = true
				o.commandErrs[tt.cmdName] = tt.err
			})

			resp := e.post(t, tt.path, speciesFormValues(), true)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			require.Contains(t, resp.Body, tt.expectedText)
			if tt.expectedStatus == http.StatusUnprocessableEntity {
				require.Contains(t, resp.Body, `value="Pinus parviflora &#39;Zuisho&#39;"`)
			}
		})
	}

	t.Run(`Given an admin,
	when an unknown or invalid species is requested,
	then it answers not found`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withCatalog(true))

		require.Equal(t, http.StatusNotFound, e.get(t, "/admin/species/"+uuid.NewString(), true).StatusCode)
		require.Equal(t, http.StatusNotFound, e.get(t, "/admin/species/not-an-id", true).StatusCode)
	})
}

func speciesFormValues() url.Values {
	return url.Values{
		"scientific_name": {"Pinus parviflora 'Zuisho'"},
		"name_ca":         {"Pi blanc japonès 'Zuisho'"},
		"name_en":         {"Japanese white pine 'Zuisho'"},
		"family":          {"Pinaceae"},
		"group":           {"conifer"},
		"foliage":         {"evergreen"},
	}
}

var errTest = errors.New("test error")

func failingSpeciesQueries(e *env) func(context.Context, cqs.Query) (any, error) {
	return func(_ context.Context, query cqs.Query) (any, error) {
		if _, ok := query.(app.FindSessionUserQuery); ok {
			return e.user, nil
		}
		return nil, errTest
	}
}
