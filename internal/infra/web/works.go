package web

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
)

const (
	worksPath        = "/works"
	plannedWorksPath = "/planned-works"
	treeWorksLimit   = 5
)

var workSavedMessages = map[string]string{
	"logged":          "works.saved.logged",
	"updated":         "works.saved.updated",
	"deleted":         "works.saved.deleted",
	"planned":         "works.saved.planned",
	"planned_updated": "works.saved.planned_updated",
	"planned_deleted": "works.saved.planned_deleted",
	"work_done":       "works.saved.done",
	"work_postponed":  "works.saved.postponed",
}

type workCard struct {
	app.WorkView
	CaseHref string
	Date     string
	Overdue  bool
	Today    string
	Tomorrow string
	Back     string
}

type workMonth struct {
	Key   string
	Label string
	Works []workCard
}

type workFilters struct {
	TreeID string
	Kind   string
	Active bool
}

type worksPageData struct {
	Months  []workMonth
	Count   int
	Filters workFilters
	Kinds   []work.Kind
	Trees   []app.TreeView
	Saved   string
}

type treeWorksData struct {
	Planned []workCard
	Done    []workCard
	Total   int
}

func (a *server) workCards(r *http.Request, views []app.WorkView, back string) []workCard {
	locale := localizerFrom(r.Context()).Locale()
	today := userToday(r)
	cards := make([]workCard, 0, len(views))
	for i := range views {
		caseHref := ""
		if views[i].CaseID != uuid.Nil {
			caseHref = casePath(views[i].CaseID)
		}
		cards = append(cards, workCard{
			WorkView: views[i], CaseHref: caseHref, Date: formatDate(locale, views[i].On), Overdue: views[i].Planned && views[i].On < today,
			Today: today, Tomorrow: tomorrowOf(today), Back: back,
		})
	}
	return cards
}

func groupWorks(localize func(key string, args ...any) string, cards []workCard) []workMonth {
	var months []workMonth
	for i := range cards {
		key := cards[i].On[:7]
		if len(months) == 0 || months[len(months)-1].Key != key {
			year, month, _ := strings.Cut(key, "-")
			months = append(months, workMonth{Key: key, Label: localize("month."+month, year)})
		}
		last := &months[len(months)-1]
		last.Works = append(last.Works, cards[i])
	}
	return months
}

func (a *server) listWorks(r *http.Request, query cqs.Query) ([]app.WorkView, error) {
	result, err := a.opts.Queries.Handle(r.Context(), query)
	if err != nil {
		return nil, err
	}
	views, ok := result.([]app.WorkView)
	if !ok {
		return nil, errUnexpectedResult
	}
	return views, nil
}

func (a *server) listPlannedWorks(r *http.Request, treeID uuid.UUID) ([]app.WorkView, error) {
	u, _ := currentUser(r.Context())
	return a.listWorks(r, app.ListPlannedWorksQuery{OwnerID: u.ID, TreeID: treeID})
}

func (a *server) worksPage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filters := workFilters{TreeID: idOrEmpty(optionalID(q.Get("tree"))), Kind: q.Get("kind")}
	if _, err := work.ParseKind(filters.Kind); err != nil {
		filters.Kind = ""
	}
	filters.Active = filters.TreeID != "" || filters.Kind != ""
	u, _ := currentUser(r.Context())
	views, err := a.listWorks(r, app.ListWorksQuery{OwnerID: u.ID, TreeID: optionalID(filters.TreeID), Kind: filters.Kind})
	if err != nil {
		a.fail(w, r, "Error listing works", err)
		return
	}
	trees, err := a.listTreeViews(r)
	if err != nil {
		a.fail(w, r, "Error listing trees", err)
		return
	}
	localizer := localizerFrom(r.Context())
	data := &worksPageData{
		Months: groupWorks(localizer.T, a.workCards(r, views, "")), Count: len(views), Filters: filters, Kinds: work.Kinds, Trees: trees,
	}
	if key, found := workSavedMessages[q.Get("saved")]; found {
		data.Saved = localizer.T(key)
	}
	a.render(w, r, http.StatusOK, &view{Template: "works.html", Page: pageApplications, TitleKey: "works.title", Data: data})
}

func (a *server) treeWorks(r *http.Request, t *app.TreeView) (*treeWorksData, error) {
	u, _ := currentUser(r.Context())
	done, err := a.listWorks(r, app.ListWorksQuery{OwnerID: u.ID, TreeID: t.ID})
	if err != nil {
		return nil, err
	}
	planned, err := a.listPlannedWorks(r, t.ID)
	if err != nil {
		return nil, err
	}
	back := backTree + t.ID.String()
	return &treeWorksData{
		Planned: a.workCards(r, planned, back), Done: a.workCards(r, done[:min(len(done), treeWorksLimit)], back), Total: len(done),
	}, nil
}

type workFormInput struct {
	TreeID string
	Kind   string
	On     string
	Notes  string
}

type workForm struct {
	ID      string
	Planned bool
	Input   workFormInput
	CaseID  string
	Case    *app.CaseView
	Tree    string
	Trees   []app.TreeView
	Kinds   []work.Kind
	Today   string
	Back    string
	Error   string
}

func (f *workForm) setError(message string) { f.Error = message }

func workFormInputFrom(r *http.Request) workFormInput {
	return workFormInput{
		TreeID: r.PostFormValue("tree"), Kind: r.PostFormValue("kind"), On: r.PostFormValue("on"), Notes: r.PostFormValue("notes"),
	}
}

func (in *workFormInput) appInput() app.WorkInput {
	return app.WorkInput{TreeID: optionalID(in.TreeID), Kind: in.Kind, On: in.On, Notes: in.Notes}
}

func (a *server) workFormTrees(w http.ResponseWriter, r *http.Request, form *workForm) bool {
	if form.CaseID != "" && form.Case == nil {
		c, ok := a.workCase(w, r, form.CaseID, form.ID == "")
		if !ok {
			return false
		}
		form.Case = &c
	}
	switch {
	case form.ID == "" && form.Case != nil:
		for _, t := range form.Case.Trees {
			if t.Active {
				form.Trees = append(form.Trees, app.TreeView{ID: t.ID, Name: t.Name, Species: t.Species})
			}
		}
	case form.ID == "":
		trees, err := a.listTreeViews(r)
		if err != nil {
			a.fail(w, r, "Error listing trees", err)
			return false
		}
		for i := range trees {
			if !form.Planned || trees[i].Status == tree.Active.String() {
				form.Trees = append(form.Trees, trees[i])
			}
		}
	}
	return true
}

func (a *server) renderWorkForm(w http.ResponseWriter, r *http.Request, status int, form *workForm) {
	if !a.workFormTrees(w, r, form) {
		return
	}
	form.Kinds, form.Today = work.Kinds, userToday(r)
	titleKey := "works.new"
	switch {
	case form.Planned && form.ID == "":
		titleKey = "works.plan"
	case form.Planned:
		titleKey = "works.planned_title"
	case form.ID != "":
		titleKey = "works.edit_title"
	}
	page := pageApplications
	if form.Case != nil {
		page = pageHealth
	}
	a.render(w, r, status, &view{Template: "work_form.html", Page: page, TitleKey: titleKey, Data: form})
}

func (a *server) workCase(w http.ResponseWriter, r *http.Request, value string, mustBeOpen bool) (app.CaseView, bool) {
	if mustBeOpen {
		return a.stepCase(w, r, value)
	}
	id, err := uuid.Parse(value)
	if err != nil {
		a.notFound(w, r)
		return app.CaseView{}, false
	}
	return a.findCaseByID(w, r, id)
}

func (a *server) newWorkForm(w http.ResponseWriter, r *http.Request) {
	a.renderNewWorkForm(w, r, false)
}

func (a *server) newPlannedWorkForm(w http.ResponseWriter, r *http.Request) {
	a.renderNewWorkForm(w, r, true)
}

func (a *server) renderNewWorkForm(w http.ResponseWriter, r *http.Request, planned bool) {
	q := r.URL.Query()
	form := &workForm{
		Planned: planned, Input: workFormInput{TreeID: idOrEmpty(optionalID(q.Get("tree"))), On: userToday(r)}, Back: q.Get("back"), CaseID: q.Get("case"),
	}
	switch {
	case form.CaseID != "":
		form.Input.Kind = work.Inspection.String()
		if form.Back == "" {
			form.Back = backCase
		}
	case form.Back == "" && form.Input.TreeID != "":
		form.Back = backTree + form.Input.TreeID
	}
	if planned {
		form.Input.On = ""
	}
	a.renderWorkForm(w, r, http.StatusOK, form)
}

func (a *server) logWork(w http.ResponseWriter, r *http.Request) {
	a.createWork(w, r, false)
}

func (a *server) planWork(w http.ResponseWriter, r *http.Request) {
	a.createWork(w, r, true)
}

func (a *server) createWork(w http.ResponseWriter, r *http.Request, planned bool) {
	u, _ := currentUser(r.Context())
	form := &workForm{Planned: planned, Input: workFormInputFrom(r), Back: r.PostFormValue("back"), CaseID: r.PostFormValue("case")}
	caseID := optionalID(form.CaseID)
	if form.CaseID != "" && caseID == uuid.Nil {
		a.notFound(w, r)
		return
	}
	var (
		cmd   cqs.Command = app.LogWorkCmd{ID: uuid.New(), OwnerID: u.ID, CaseID: caseID, Input: form.Input.appInput(), At: time.Now()}
		saved             = "logged"
	)
	if planned {
		cmd, saved = app.PlanWorkCmd{ID: uuid.New(), OwnerID: u.ID, CaseID: caseID, Input: form.Input.appInput(), At: time.Now()}, "planned"
	}
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		a.workCommandError(w, r, err, form)
		return
	}
	http.Redirect(w, r, withSaved(workBack(form.Back, caseID, planned), saved), http.StatusSeeOther)
}

func workBack(back string, caseID uuid.UUID, planned bool) string {
	switch {
	case back == backCase && caseID != uuid.Nil:
		return casePath(caseID) + "#works"
	case strings.HasPrefix(back, backTree):
		if id, err := uuid.Parse(strings.TrimPrefix(back, backTree)); err == nil {
			return treesPath + "/" + id.String() + "#works"
		}
	case back == backHome:
		return "/"
	case back == backAgenda:
		return schedulesPath
	}
	if planned {
		return schedulesPath
	}
	return worksPath
}

func (a *server) findWorkView(w http.ResponseWriter, r *http.Request, planned bool) (*app.WorkView, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return nil, false
	}
	u, _ := currentUser(r.Context())
	var query cqs.Query = app.FindWorkQuery{ID: id, OwnerID: u.ID}
	if planned {
		query = app.FindPlannedWorkQuery{ID: id, OwnerID: u.ID}
	}
	result, err := a.opts.Queries.Handle(r.Context(), query)
	switch {
	case errors.Is(err, work.ErrNotFound), errors.Is(err, work.ErrPlannedNotFound):
		a.notFound(w, r)
		return nil, false
	case err != nil:
		a.fail(w, r, "Error finding work", err)
		return nil, false
	}
	v, ok := result.(app.WorkView)
	if !ok {
		a.fail(w, r, "Error finding work", errUnexpectedResult)
		return nil, false
	}
	return &v, true
}

func workFormOf(r *http.Request, v *app.WorkView) *workForm {
	back := r.URL.Query().Get("back")
	if back == "" {
		back = r.PostFormValue("back")
	}
	return &workForm{
		ID: v.ID.String(), Planned: v.Planned, Tree: v.Tree.Name, Back: back, CaseID: idOrEmpty(v.CaseID),
		Input: workFormInput{TreeID: v.Tree.ID.String(), Kind: v.Kind, On: v.On, Notes: v.Notes},
	}
}

func (a *server) workPage(w http.ResponseWriter, r *http.Request) {
	a.renderWorkPage(w, r, false)
}

func (a *server) plannedWorkPage(w http.ResponseWriter, r *http.Request) {
	a.renderWorkPage(w, r, true)
}

func (a *server) renderWorkPage(w http.ResponseWriter, r *http.Request, planned bool) {
	v, ok := a.findWorkView(w, r, planned)
	if !ok {
		return
	}
	a.renderWorkForm(w, r, http.StatusOK, workFormOf(r, v))
}

func (a *server) updateWork(w http.ResponseWriter, r *http.Request) {
	a.workAction(w, r, false, func(form *workForm, ownerID uuid.UUID) (cqs.Command, string) {
		form.Input = workFormInputFrom(r)
		return app.UpdateWorkCmd{ID: optionalID(form.ID), OwnerID: ownerID, Input: form.Input.appInput(), At: time.Now()}, "updated"
	})
}

func (a *server) updatePlannedWork(w http.ResponseWriter, r *http.Request) {
	a.workAction(w, r, true, func(form *workForm, ownerID uuid.UUID) (cqs.Command, string) {
		form.Input = workFormInputFrom(r)
		return app.UpdatePlannedWorkCmd{ID: optionalID(form.ID), OwnerID: ownerID, Input: form.Input.appInput(), At: time.Now()}, "planned_updated"
	})
}

func (a *server) deleteWork(w http.ResponseWriter, r *http.Request) {
	a.workAction(w, r, false, func(form *workForm, ownerID uuid.UUID) (cqs.Command, string) {
		return app.DeleteWorkCmd{ID: optionalID(form.ID), OwnerID: ownerID}, "deleted"
	})
}

func (a *server) deletePlannedWork(w http.ResponseWriter, r *http.Request) {
	a.workAction(w, r, true, func(form *workForm, ownerID uuid.UUID) (cqs.Command, string) {
		return app.DeletePlannedWorkCmd{ID: optionalID(form.ID), OwnerID: ownerID}, "planned_deleted"
	})
}

func (a *server) doPlannedWork(w http.ResponseWriter, r *http.Request) {
	a.workAction(w, r, true, func(form *workForm, ownerID uuid.UUID) (cqs.Command, string) {
		return app.DoPlannedWorkCmd{
			ID: optionalID(form.ID), OwnerID: ownerID, WorkID: uuid.New(), DoneOn: r.PostFormValue("done_on"), At: time.Now(),
		}, "work_done"
	})
}

func (a *server) postponePlannedWork(w http.ResponseWriter, r *http.Request) {
	a.workAction(w, r, true, func(form *workForm, ownerID uuid.UUID) (cqs.Command, string) {
		return app.PostponePlannedWorkCmd{ID: optionalID(form.ID), OwnerID: ownerID, To: r.PostFormValue("to"), At: time.Now()}, "work_postponed"
	})
}

func (a *server) workAction(w http.ResponseWriter, r *http.Request, planned bool, command func(form *workForm, ownerID uuid.UUID) (cqs.Command, string)) {
	v, ok := a.findWorkView(w, r, planned)
	if !ok {
		return
	}
	u, _ := currentUser(r.Context())
	form := workFormOf(r, v)
	cmd, saved := command(form, u.ID)
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		a.workCommandError(w, r, err, form)
		return
	}
	back := workBack(form.Back, v.CaseID, planned && saved != "work_done")
	if saved == "work_done" && form.Back == "" {
		back = treesPath + "/" + v.Tree.ID.String() + "#works"
	}
	http.Redirect(w, r, withSaved(back, saved), http.StatusSeeOther)
}

func (a *server) workCommandError(w http.ResponseWriter, r *http.Request, err error, form *workForm) {
	switch {
	case errors.Is(err, work.ErrNotFound), errors.Is(err, work.ErrPlannedNotFound), errors.Is(err, health.ErrCaseNotFound):
		a.notFound(w, r)
		return
	case errors.Is(err, health.ErrCaseClosed):
		http.Redirect(w, r, casePath(optionalID(form.CaseID)), http.StatusSeeOther)
		return
	}
	a.formError(w, r, err, form, func(status int) { a.renderWorkForm(w, r, status, form) })
}
