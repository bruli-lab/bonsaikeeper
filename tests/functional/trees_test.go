//go:build functional

package functional_test

import (
	"net/http"
	"net/url"
	"regexp"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/tests/harness"
	"github.com/stretchr/testify/require"
)

var createdTree = regexp.MustCompile(`^/trees/([0-9a-f-]{36})\?saved=created$`)

func TestTrees(t *testing.T) {
	t.Parallel()
	t.Run(`Given the owner and a member,
	when the owner adds, edits and deletes trees,
	then the trees are private, their species join the selection and a species with trees cannot be deleted`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL), Registration: true})
		owner := setUpOwner(t, app)
		anna := harness.NewBrowser(t)
		anna.Post(t, app.BaseURL+"/register", url.Values{"name": {"Anna"}, "email": {"anna@example.com"}, "password": {ownerPassword}})

		nejikan := speciesOption(t, owner.Get(t, app.BaseURL+"/trees/new").Body, "Magraner 'Nejikan'")
		page := owner.Get(t, app.BaseURL+"/trees")
		require.Contains(t, page.Body, "Encara no hi ha cap arbre.")

		tomorrow := time.Now().AddDate(0, 0, 2).Format(time.DateOnly)
		form := url.Values{
			"name": {"Magraner del balcó"}, "species": {nejikan}, "acquired_on": {tomorrow}, "source": {"nursery"}, "status": {"active"},
			"notes": {"Prebonsai."},
		}
		page = owner.Post(t, app.BaseURL+"/trees/new", form)
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		require.Contains(t, page.Body, "no pot ser posterior a avui")

		form.Set("acquired_on", "2024-03-15")
		page = owner.Post(t, app.BaseURL+"/trees/new", form)
		match := createdTree.FindStringSubmatch(page.Path)
		require.NotNil(t, match, page.Path)
		id := match[1]
		require.Contains(t, page.Body, "15/03/2024")
		require.Contains(t, page.Body, "Viver")

		page = owner.Get(t, app.BaseURL+"/species")
		require.True(t, isMine(page.Body, "Magraner 'Nejikan'"))
		require.Contains(t, page.Body, "1 arbre actiu")
		page = owner.Get(t, app.BaseURL+"/trees")
		require.Contains(t, page.Body, `href="/trees/`+id+`"`)
		require.Contains(t, page.Body, "Des de 2024")

		require.Equal(t, http.StatusNotFound, anna.Get(t, app.BaseURL+"/trees/"+id).Status)
		require.Equal(t, http.StatusNotFound, anna.Post(t, app.BaseURL+"/trees/"+id+"/edit", form).Status)
		require.Equal(t, http.StatusNotFound, anna.Post(t, app.BaseURL+"/trees/"+id+"/delete", url.Values{}).Status)
		require.NotContains(t, anna.Get(t, app.BaseURL+"/trees").Body, "Magraner del balcó")

		page = owner.Post(t, app.BaseURL+"/admin/species/"+nejikan+"/delete", url.Values{})
		require.Equal(t, http.StatusConflict, page.Status)

		form.Set("status", "dead")
		form.Set("acquired_on", "")
		page = owner.Post(t, app.BaseURL+"/trees/"+id+"/edit", form)
		require.Equal(t, "/trees/"+id+"?saved=updated", page.Path)
		require.Contains(t, page.Body, "Mort")
		require.NotContains(t, page.Body, "15/03/2024")
		page = owner.Get(t, app.BaseURL+"/species")
		require.False(t, isMine(page.Body, "Magraner 'Nejikan'"))
		require.NotContains(t, page.Body, "1 arbre actiu")

		page = owner.Post(t, app.BaseURL+"/trees/"+id+"/delete", url.Values{})
		require.Equal(t, "/trees?saved=deleted", page.Path)
		require.Contains(t, page.Body, "Encara no hi ha cap arbre.")
	})
}
