package web

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/google/uuid"
)

type usualWork struct {
	app.WorkTemplateView
	Range     string
	PlannedOn string
	JoinOn    string
}

func templateRange(localize func(key string, args ...any) string, v *app.WorkTemplateView) string {
	day := func(month, day int) string {
		return localize("date.day_month", day, localize("date.month."+strconv.Itoa(month)))
	}
	return day(v.FromMonth, v.FromDay) + " – " + day(v.ToMonth, v.ToDay)
}

func (a *server) usualWorks(r *http.Request, treeID uuid.UUID) ([]usualWork, error) {
	u, _ := currentUser(r.Context())
	localizer := localizerFrom(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.ListWorkTemplatesQuery{
		OwnerID: u.ID, TreeID: treeID, Locale: localizer.Locale(), At: time.Now(),
	})
	if err != nil {
		return nil, err
	}
	views, ok := result.([]app.WorkTemplateView)
	if !ok {
		return nil, errUnexpectedResult
	}
	usual := make([]usualWork, 0, len(views))
	for i := range views {
		usual = append(usual, usualWork{
			WorkTemplateView: views[i], Range: templateRange(localizer.T, &views[i]),
			PlannedOn: formatDate(localizer.Locale(), views[i].PlannedOn), JoinOn: formatDate(localizer.Locale(), views[i].JoinOn),
		})
	}
	return usual, nil
}

func (a *server) planUsualWork(w http.ResponseWriter, r *http.Request) {
	v, ok := a.findTree(w, r)
	if !ok {
		return
	}
	u, _ := currentUser(r.Context())
	templateID, err := uuid.Parse(r.PostFormValue("template"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	_, err = a.opts.Commands.Handle(r.Context(), app.PlanFromTemplateCmd{
		ID: uuid.New(), OwnerID: u.ID, TemplateID: templateID, TreeIDs: []uuid.UUID{v.ID}, On: r.PostFormValue("on"), At: time.Now(),
	})
	switch {
	case err == nil:
		http.Redirect(w, r, treesPath+"/"+v.ID.String()+"?saved=usual_planned#usual-works", http.StatusSeeOther)
	case errors.Is(err, work.ErrTemplateNotFound):
		a.notFound(w, r)
	default:
		data := &treeDetailData{}
		a.formError(w, r, err, data, func(status int) { a.renderTreePage(w, r, status, &v, data) })
	}
}

func (d *treeDetailData) setError(message string) { d.Error = message }
