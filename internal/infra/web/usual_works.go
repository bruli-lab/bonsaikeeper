package web

import (
	"errors"
	"net/http"
	"slices"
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

type usualWorksPageData struct {
	Tree    app.TreeView
	Offered []usualWork
	Checked map[string]bool
	Dates   map[string]string
	Error   string
}

func (d *usualWorksPageData) setError(message string) { d.Error = message }

func (a *server) usualWorksPage(w http.ResponseWriter, r *http.Request) {
	v, ok := a.findTree(w, r)
	if !ok {
		return
	}
	a.renderUsualWorksPage(w, r, http.StatusOK, &usualWorksPageData{Tree: v})
}

func (a *server) renderUsualWorksPage(w http.ResponseWriter, r *http.Request, status int, data *usualWorksPageData) {
	if data.Tree.Status != "active" {
		http.Redirect(w, r, treesPath+"/"+data.Tree.ID.String(), http.StatusSeeOther)
		return
	}
	usual, err := a.usualWorks(r, data.Tree.ID)
	if err != nil {
		a.fail(w, r, "Error listing usual works", err)
		return
	}
	data.Offered = nil
	for i := range usual {
		if usual[i].PlannedOn == "" && !usual[i].Declined {
			data.Offered = append(data.Offered, usual[i])
		}
	}
	if data.Checked == nil {
		data.Checked, data.Dates = map[string]bool{}, map[string]string{}
		for i := range data.Offered {
			id := data.Offered[i].ID.String()
			data.Checked[id], data.Dates[id] = true, data.Offered[i].Suggested
		}
	}
	a.render(w, r, status, &view{Template: "usual_works.html", Page: pageTrees, TitleKey: "usual.page_title", Data: data})
}

func (a *server) answerUsualWorks(w http.ResponseWriter, r *http.Request) {
	v, ok := a.findTree(w, r)
	if !ok {
		return
	}
	u, _ := currentUser(r.Context())
	data := &usualWorksPageData{Tree: v, Checked: map[string]bool{}, Dates: map[string]string{}}
	cmd := app.AnswerUsualWorksCmd{OwnerID: u.ID, TreeID: v.ID, At: time.Now()}
	declineAll := r.PostFormValue("answer") == "decline"
	for _, value := range r.PostForm["offered"] {
		id, err := uuid.Parse(value)
		if err != nil {
			a.notFound(w, r)
			return
		}
		checked := slices.Contains(r.PostForm["plan"], value)
		data.Checked[value], data.Dates[value] = checked, r.PostFormValue("on-"+value)
		if checked && !declineAll {
			cmd.Plan = append(cmd.Plan, app.UsualWorkChoice{TemplateID: id, On: data.Dates[value]})
			continue
		}
		cmd.Decline = append(cmd.Decline, id)
	}
	_, err := a.opts.Commands.Handle(r.Context(), cmd)
	saved := "usual_answered"
	if len(cmd.Plan) == 0 {
		saved = "usual_declined"
	}
	switch {
	case err == nil:
		http.Redirect(w, r, treesPath+"/"+v.ID.String()+"?saved="+saved+"#usual-works", http.StatusSeeOther)
	case errors.Is(err, work.ErrTemplateNotFound):
		a.notFound(w, r)
	default:
		a.formError(w, r, err, data, func(status int) { a.renderUsualWorksPage(w, r, status, data) })
	}
}
