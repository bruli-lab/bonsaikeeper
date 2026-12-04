//go:build functional

package functional_test

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/tests/harness"
	"github.com/stretchr/testify/require"
)

func TestDeletedTrees(t *testing.T) {
	t.Parallel()
	t.Run(`Given the owner with a juniper that has a pruning in its history,
	when the owner deletes it, gets it back, deletes it again and then deletes it for good,
	then it moves to the deleted trees with its history until it is deleted for good`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL)})
		owner := setUpOwner(t, app)
		juniper := speciesOption(t, owner.Get(t, app.BaseURL+"/trees/new").Body, "Savina pudenta")
		bigJuniper := addTree(t, owner, app, "Savina gran", juniper, "active")
		treeURL := app.BaseURL + "/trees/" + bigJuniper
		owner.Post(t, app.BaseURL+"/works/new", url.Values{"trees": {bigJuniper}, "kind": {"pinching"}, "on": {today(t).Format(time.DateOnly)}})
		require.Contains(t, owner.Get(t, app.BaseURL+"/applications").Body, "Pinçat")
		require.NotContains(t, owner.Get(t, app.BaseURL+"/trees").Body, `href="/trees/deleted"`)

		page := owner.Post(t, treeURL+"/delete", url.Values{})
		require.Equal(t, "/trees?saved=deleted", page.Path)
		require.Contains(t, page.Body, "Arbres esborrats (1)")
		require.Equal(t, http.StatusNotFound, owner.Get(t, treeURL).Status)
		require.Contains(t, owner.Get(t, app.BaseURL+"/applications").Body, "Pinçat")
		page = owner.Get(t, app.BaseURL+"/trees/deleted")
		require.Contains(t, page.Body, "Savina gran")
		require.Contains(t, page.Body, "Esborrat el "+today(t).Format("02/01/2006"))

		page = owner.Post(t, treeURL+"/recover", url.Values{})
		require.Equal(t, "/trees/"+bigJuniper+"?saved=recovered", page.Path)
		require.Contains(t, page.Body, "S&#39;ha recuperat l&#39;arbre.")
		require.Contains(t, page.Body, "Pinçat")
		require.NotContains(t, owner.Get(t, app.BaseURL+"/trees").Body, `href="/trees/deleted"`)
		require.Equal(t, http.StatusNotFound, owner.Post(t, treeURL+"/purge", url.Values{}).Status)

		owner.Post(t, treeURL+"/delete", url.Values{})
		page = owner.Post(t, treeURL+"/purge", url.Values{})
		require.Equal(t, "/trees/deleted?saved=purged", page.Path)
		require.Contains(t, page.Body, "No has esborrat cap arbre.")
		require.Contains(t, owner.Get(t, app.BaseURL+"/applications").Body, "Encara no has apuntat cap aplicació ni cap treball.")
		require.Equal(t, http.StatusNotFound, owner.Post(t, treeURL+"/recover", url.Values{}).Status)
	})
}
