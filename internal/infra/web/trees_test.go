package web_test

import (
	"errors"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	balconyPomegranate = app.TreeView{
		ID: uuid.New(), Name: "Magraner del balcó", SpeciesID: nejikan.ID, Species: nejikan.Name, ScientificName: nejikan.ScientificName,
		AcquiredOn: "2024-03-15", Source: "nursery", Status: "active", Notes: "Prebonsai.\nWired in 2025.",
	}
	deadPine = app.TreeView{
		ID: uuid.New(), Name: "Pi del pati", SpeciesID: kotobuki.ID, Species: kotobuki.Name, ScientificName: kotobuki.ScientificName, Status: "dead",
	}
)

func withTrees(o *envOptions) {
	o.trees = []app.TreeView{balconyPomegranate, deadPine}
	o.species = catalog
}

func validTreeForm() url.Values {
	return url.Values{
		"name": {"Om del pati"}, "species": {kotobuki.ID.String()}, "acquired_on": {"2023-05-01"},
		"source": {"yamadori"}, "status": {"active"}, "notes": {"Collected in the mountains."},
	}
}

func TestHandler_TreesPage(t *testing.T) {
	t.Parallel()
	t.Run(`Given a user with trees,
	when the trees page is requested,
	then it lists them with the filters and counts the active ones`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withTrees)

		resp := e.get(t, "/trees?saved=deleted", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `href="/trees/`+balconyPomegranate.ID.String()+`"`)
		require.Contains(t, resp.Body, `data-filter-status="dead"`)
		require.Contains(t, resp.Body, `data-filter-species="`+nejikan.ID.String()+`"`)
		require.Contains(t, resp.Body, "Des de 2024")
		require.Contains(t, resp.Body, `<option value="active" selected>Actiu</option>`)
		require.Contains(t, resp.Body, `<option value="`+kotobuki.ID.String()+`">Pi negre japonès &#39;Kotobuki&#39;</option>`)
		require.Contains(t, resp.Body, "Actius: <strong>1</strong>")
		require.Contains(t, resp.Body, "S&#39;ha esborrat l&#39;arbre.")
		require.Contains(t, resp.Body, `href="/trees" aria-current="page"`)
		query, ok := e.queriesOf(app.ListTreesQueryName)[0].(app.ListTreesQuery)
		require.True(t, ok)
		require.Equal(t, e.user.ID, query.OwnerID)
		require.Equal(t, "ca", query.Locale)
	})

	t.Run(`Given a user without trees,
	when the trees page is requested,
	then it invites to add the first one`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, nil).get(t, "/trees", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "Encara no hi ha cap arbre.")
		require.NotContains(t, resp.Body, "data-filter-scope")
	})

	t.Run(`Given a failing query,
	when the trees page is requested,
	then it shows the error page`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, nil)
		e.queries.HandleFunc = failingSpeciesQueries(e)

		resp := e.get(t, "/trees", true)

		require.Equal(t, http.StatusInternalServerError, resp.StatusCode)
	})
}

func TestHandler_TreePage(t *testing.T) {
	t.Parallel()
	t.Run(`Given an own tree,
	when its page is requested,
	then it shows the details with the local date format`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withTrees)

		resp := e.get(t, "/trees/"+balconyPomegranate.ID.String()+"?saved=created", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "<h1>Magraner del balcó</h1>")
		require.Contains(t, resp.Body, "15/03/2024")
		require.Contains(t, resp.Body, "Viver")
		require.Contains(t, resp.Body, "Wired in 2025.")
		require.Contains(t, resp.Body, "S&#39;ha afegit l&#39;arbre.")
		require.Contains(t, resp.Body, `href="/trees/`+balconyPomegranate.ID.String()+`/edit"`)
		require.Contains(t, resp.Body, `data-bs-toggle="modal" data-bs-target="#delete-tree"`)
		require.Contains(t, resp.Body, `<form method="post" action="/trees/`+balconyPomegranate.ID.String()+`/delete" class="modal-content bk-delete-tree">`)
		require.Contains(t, resp.Body, "Vols esborrar «Magraner del balcó»?")
		require.Contains(t, resp.Body, "no s&#39;esborren: queden guardats per si el vols recuperar.")
		require.NotContains(t, resp.Body, "data-confirm")
		query, ok := e.queriesOf(app.FindTreeQueryName)[0].(app.FindTreeQuery)
		require.True(t, ok)
		require.Equal(t, e.user.ID, query.OwnerID)
	})

	t.Run(`Given a tree without date or source in English,
	when its page is requested,
	then it says they are unknown`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withTrees)
		req := newRequest(t, http.MethodGet, "/trees/"+deadPine.ID.String(), nil)
		req.AddCookie(&http.Cookie{Name: "locale", Value: "en"})
		e.logIn(req)

		resp := serve(e.handler, req)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "<dd>Unknown</dd>")
		require.Contains(t, resp.Body, "Dead")
	})

	for _, path := range []string{"/trees/" + uuid.NewString(), "/trees/nope", "/trees/" + uuid.NewString() + "/edit"} {
		t.Run(`Given the unknown path `+path+`,
		when it is requested,
		then it answers not found`, func(t *testing.T) {
			t.Parallel()

			resp := newEnv(t, withTrees).get(t, path, true)

			require.Equal(t, http.StatusNotFound, resp.StatusCode)
		})
	}
}

func TestHandler_TreeForm(t *testing.T) {
	t.Parallel()
	t.Run(`Given a user with active trees of a species,
	when the new tree form is requested,
	then it offers the own species first and active as status`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withTrees).get(t, "/trees/new", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Regexp(t, `(?s)label="Les meves espècies">\s*<option value="`+kotobuki.ID.String()+`">`, resp.Body)
		require.Regexp(t, `(?s)label="Altres espècies">\s*<option value="`+nejikan.ID.String()+`">`, resp.Body)
		require.Contains(t, resp.Body, `<option value="`+nejikan.ID.String()+`">Magraner &#39;Nejikan&#39; (Punica granatum &#39;Nejikan&#39;)</option>`)
		require.Contains(t, resp.Body, `<option value="active" selected>Actiu</option>`)
		require.Regexp(t, `max="\d{4}-\d{2}-\d{2}"`, resp.Body)
	})

	t.Run(`Given an own tree,
	when its edit form is requested,
	then it is filled with the tree`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withTrees).get(t, "/trees/"+balconyPomegranate.ID.String()+"/edit", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `value="Magraner del balcó"`)
		require.Contains(t, resp.Body, `<option value="`+nejikan.ID.String()+`" selected>`)
		require.Contains(t, resp.Body, `value="2024-03-15"`)
		require.Contains(t, resp.Body, `<option value="nursery" selected>Viver</option>`)
		require.Contains(t, resp.Body, `<option value="hobbyist">Aficionat o company</option>`)
		require.Contains(t, resp.Body, `<option value="online">Internet (Wallapop, Facebook…)</option>`)
		require.Contains(t, resp.Body, `action="/trees/`+balconyPomegranate.ID.String()+`/edit"`)
	})
}

func TestHandler_CreateTree(t *testing.T) {
	t.Parallel()
	t.Run(`Given a valid form,
	when it is submitted,
	then it creates the tree and shows it`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withTrees)

		resp := e.post(t, "/trees/new", validTreeForm(), true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		cmd, ok := e.commandsOf(app.CreateTreeCmdName)[0].(app.CreateTreeCmd)
		require.True(t, ok)
		require.Equal(t, "/trees/"+cmd.ID.String()+"?saved=created", resp.Header.Get("Location"))
		require.Equal(t, e.user.ID, cmd.OwnerID)
		require.Equal(t, app.TreeInput{
			Name: "Om del pati", SpeciesID: kotobuki.ID, AcquiredOn: "2023-05-01", Source: "yamadori", Status: "active", Notes: "Collected in the mountains.",
		}, cmd.Input)
	})

	t.Run(`Given a species that is not a uuid,
	when the form is submitted,
	then the command gets no species`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withTrees)
		form := validTreeForm()
		form.Set("species", "nope")

		e.post(t, "/trees/new", form, true)

		cmd, ok := e.commandsOf(app.CreateTreeCmdName)[0].(app.CreateTreeCmd)
		require.True(t, ok)
		require.Equal(t, uuid.Nil, cmd.Input.SpeciesID)
	})

	tests := []struct {
		name           string
		err            error
		expectedStatus int
		expectedText   string
	}{
		{name: "no species", err: tree.ErrInvalidSpecies, expectedStatus: http.StatusUnprocessableEntity, expectedText: "Tria una espècie del catàleg."},
		{name: "a future date", err: tree.ErrInvalidAcquiredOn, expectedStatus: http.StatusUnprocessableEntity, expectedText: "no pot ser posterior a avui"},
		{name: "no name", err: tree.ErrInvalidName, expectedStatus: http.StatusUnprocessableEntity, expectedText: "Escriu el nom"},
		{name: "an unexpected failure", err: errors.New("boom"), expectedStatus: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the form is submitted,
		then it answers `+http.StatusText(tt.expectedStatus), func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withTrees(o)
				o.commandErrs[app.CreateTreeCmdName] = tt.err
			})

			resp := e.post(t, "/trees/new", validTreeForm(), true)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			require.Contains(t, resp.Body, tt.expectedText)
			if tt.expectedStatus == http.StatusUnprocessableEntity {
				require.Contains(t, resp.Body, `value="Om del pati"`)
				require.Contains(t, resp.Body, `<option value="yamadori" selected>Yamadori</option>`)
			}
		})
	}
}

func TestHandler_UpdateTree(t *testing.T) {
	t.Parallel()
	t.Run(`Given a valid form,
	when it is submitted,
	then it updates the tree and shows it`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withTrees)

		resp := e.post(t, "/trees/"+balconyPomegranate.ID.String()+"/edit", validTreeForm(), true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/trees/"+balconyPomegranate.ID.String()+"?saved=updated", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.UpdateTreeCmdName)[0].(app.UpdateTreeCmd)
		require.True(t, ok)
		require.Equal(t, balconyPomegranate.ID, cmd.ID)
		require.Equal(t, e.user.ID, cmd.OwnerID)
	})

	t.Run(`Given a tree of another user,
	when the form is submitted,
	then it answers not found`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) { o.commandErrs[app.UpdateTreeCmdName] = tree.ErrNotFound })

		resp := e.post(t, "/trees/"+uuid.NewString()+"/edit", validTreeForm(), true)

		require.Equal(t, http.StatusNotFound, resp.StatusCode)
	})
}

func TestHandler_DeleteTree(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name             string
		err              error
		expectedStatus   int
		expectedLocation string
	}{
		{name: "an own tree", expectedStatus: http.StatusSeeOther, expectedLocation: "/trees?saved=deleted"},
		{name: "a tree of another user", err: tree.ErrNotFound, expectedStatus: http.StatusNotFound},
		{name: "an unexpected failure", err: errors.New("boom"), expectedStatus: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when it is deleted,
		then it answers `+http.StatusText(tt.expectedStatus), func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) { o.commandErrs[app.DeleteTreeCmdName] = tt.err })

			resp := e.post(t, "/trees/"+balconyPomegranate.ID.String()+"/delete", url.Values{}, true)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			require.Equal(t, tt.expectedLocation, resp.Header.Get("Location"))
			cmd, ok := e.commandsOf(app.DeleteTreeCmdName)[0].(app.DeleteTreeCmd)
			require.True(t, ok)
			require.False(t, cmd.At.IsZero())
			cmd.At = time.Time{}
			require.Equal(t, app.DeleteTreeCmd{ID: balconyPomegranate.ID, OwnerID: e.user.ID}, cmd)
		})
	}
}
