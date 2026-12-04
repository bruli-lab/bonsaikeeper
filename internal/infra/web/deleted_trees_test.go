package web_test

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var forgottenElm = app.TreeView{
	ID: uuid.New(), Name: "Om oblidat", SpeciesID: nejikan.ID, Species: nejikan.Name, Status: "active",
	DeletedAt: time.Date(2026, 12, 3, 23, 30, 0, 0, time.UTC),
}

func withDeletedTrees(o *envOptions) {
	withTrees(o)
	o.deletedTrees = []app.TreeView{forgottenElm}
}

func TestHandler_DeletedTreesPage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		change      func(o *envOptions)
		path        string
		expected    []string
		notExpected []string
	}{
		{
			name: "a deleted tree", change: withDeletedTrees, path: "/trees/deleted?saved=purged",
			expected: []string{
				"<h1>Arbres esborrats</h1>", "Om oblidat", "Esborrat el 04/12/2026", "S&#39;ha esborrat l&#39;arbre per sempre.",
				`<form method="post" action="/trees/` + forgottenElm.ID.String() + `/recover">`,
				`data-bs-target="#purge-tree-` + forgottenElm.ID.String() + `"`,
				`<form method="post" action="/trees/` + forgottenElm.ID.String() + `/purge" class="modal-content bk-delete-tree">`,
				"Vols esborrar «Om oblidat» per sempre?", "Això no es pot desfer.",
			},
		},
		{name: "no deleted trees", change: withTrees, path: "/trees/deleted", expected: []string{"No has esborrat cap arbre."}, notExpected: []string{"purge-tree-"}},
		{name: "the tree list with a deleted tree", change: withDeletedTrees, path: "/trees", expected: []string{`href="/trees/deleted"`, "Arbres esborrats (1)"}},
		{name: "the tree list without deleted trees", change: withTrees, path: "/trees", notExpected: []string{`href="/trees/deleted"`}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when `+tt.path+` is requested,
		then it shows the expected content`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, tt.change)

			resp := e.get(t, tt.path, true)

			require.Equal(t, http.StatusOK, resp.StatusCode)
			for _, want := range tt.expected {
				require.Contains(t, resp.Body, want)
			}
			for _, unwanted := range tt.notExpected {
				require.NotContains(t, resp.Body, unwanted)
			}
		})
	}
}

func TestHandler_DeletedTreeActions(t *testing.T) {
	t.Parallel()
	id := forgottenElm.ID.String()
	tests := []struct {
		name, path, command string
		err                 error
		expectedStatus      int
		expectedLocation    string
		expectedCommand     func(e *env) any
	}{
		{
			name: "recovering a deleted tree", path: "/trees/" + id + "/recover", command: app.RecoverTreeCmdName,
			expectedStatus: http.StatusSeeOther, expectedLocation: "/trees/" + id + "?saved=recovered",
			expectedCommand: func(e *env) any { return app.RecoverTreeCmd{ID: forgottenElm.ID, OwnerID: e.user.ID} },
		},
		{
			name: "deleting a deleted tree for good", path: "/trees/" + id + "/purge", command: app.PurgeTreeCmdName,
			expectedStatus: http.StatusSeeOther, expectedLocation: "/trees/deleted?saved=purged",
			expectedCommand: func(e *env) any { return app.PurgeTreeCmd{ID: forgottenElm.ID, OwnerID: e.user.ID} },
		},
		{
			name: "recovering a tree that is not deleted", path: "/trees/" + id + "/recover", command: app.RecoverTreeCmdName,
			err: tree.ErrNotFound, expectedStatus: http.StatusNotFound,
		},
		{name: "a failing purge", path: "/trees/" + id + "/purge", command: app.PurgeTreeCmdName, err: errTest, expectedStatus: http.StatusInternalServerError},
		{name: "an invalid id", path: "/trees/nope/purge", command: app.PurgeTreeCmdName, expectedStatus: http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when it is posted,
		then it answers the expected status`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) { o.commandErrs[tt.command] = tt.err })

			resp := e.post(t, tt.path, url.Values{}, true)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			require.Equal(t, tt.expectedLocation, resp.Header.Get("Location"))
			if tt.expectedCommand == nil {
				return
			}
			cmd := e.commandsOf(tt.command)[0]
			if recovered, ok := cmd.(app.RecoverTreeCmd); ok {
				require.False(t, recovered.At.IsZero())
				recovered.At = time.Time{}
				cmd = recovered
			}
			require.Equal(t, tt.expectedCommand(e), cmd)
		})
	}
}
