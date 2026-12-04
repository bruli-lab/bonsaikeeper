package web

import (
	"errors"
	"net/http"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
)

const deletedTreesPath = treesPath + "/deleted"

type deletedTreeCard struct {
	app.TreeView
	Cover     string
	DeletedOn string
}

type deletedTreesPageData struct {
	Trees []deletedTreeCard
	Saved string
}

func (a *server) listTrees(r *http.Request, deleted bool) ([]app.TreeView, error) {
	u, _ := currentUser(r.Context())
	locale := localizerFrom(r.Context()).Locale()
	result, err := a.opts.Queries.Handle(r.Context(), app.ListTreesQuery{OwnerID: u.ID, Locale: locale, Deleted: deleted})
	if err != nil {
		return nil, err
	}
	views, ok := result.([]app.TreeView)
	if !ok {
		return nil, errUnexpectedResult
	}
	return views, nil
}

func (a *server) deletedTreesPage(w http.ResponseWriter, r *http.Request) {
	views, err := a.listTrees(r, true)
	if err != nil {
		a.fail(w, r, "Error listing deleted trees", err)
		return
	}
	u, _ := currentUser(r.Context())
	loc, err := time.LoadLocation(u.Timezone)
	if err != nil {
		loc = time.UTC
	}
	localizer := localizerFrom(r.Context())
	data := &deletedTreesPageData{Trees: make([]deletedTreeCard, 0, len(views))}
	for i := range views {
		data.Trees = append(data.Trees, deletedTreeCard{
			TreeView: views[i], Cover: idOrEmpty(views[i].CoverID),
			DeletedOn: formatDate(localizer.Locale(), views[i].DeletedAt.In(loc).Format(time.DateOnly)),
		})
	}
	if r.URL.Query().Get("saved") == "purged" {
		data.Saved = localizer.T("trees.deleted.saved_purged")
	}
	a.render(w, r, http.StatusOK, &view{Template: "deleted_trees.html", Page: pageTrees, TitleKey: "trees.deleted.title", Data: data})
}

func (a *server) recoverTree(w http.ResponseWriter, r *http.Request) {
	a.deletedTreeAction(w, r, func(id, ownerID uuid.UUID) (cqs.Command, string) {
		return app.RecoverTreeCmd{ID: id, OwnerID: ownerID, At: time.Now()}, treesPath + "/" + id.String() + "?saved=recovered"
	})
}

func (a *server) purgeTree(w http.ResponseWriter, r *http.Request) {
	a.deletedTreeAction(w, r, func(id, ownerID uuid.UUID) (cqs.Command, string) {
		return app.PurgeTreeCmd{ID: id, OwnerID: ownerID}, deletedTreesPath + "?saved=purged"
	})
}

func (a *server) deletedTreeAction(w http.ResponseWriter, r *http.Request, build func(id, ownerID uuid.UUID) (cqs.Command, string)) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	u, _ := currentUser(r.Context())
	cmd, target := build(id, u.ID)
	_, err = a.opts.Commands.Handle(r.Context(), cmd)
	switch {
	case errors.Is(err, tree.ErrNotFound):
		a.notFound(w, r)
	case err != nil:
		a.fail(w, r, "Error changing a deleted tree", err)
	default:
		http.Redirect(w, r, target, http.StatusSeeOther)
	}
}
