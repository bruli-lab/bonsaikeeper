package web

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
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
)

var workSavedMessages = map[string]string{
	"work_logged":     "works.saved.logged",
	"work_updated":    "works.saved.updated",
	"work_deleted":    "works.saved.deleted",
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
	DueToday bool
	Today    string
	Tomorrow string
	Back     string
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
			DueToday: views[i].Planned && views[i].On == today, Today: today, Tomorrow: tomorrowOf(today), Back: back,
		})
	}
	return cards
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
	values := url.Values{"what": {whatWorks}}
	if kind, err := work.ParseKind(q.Get("kind")); err == nil {
		values.Set("what", kind.String())
	}
	if treeID := optionalID(q.Get("tree")); treeID != uuid.Nil {
		values.Set("tree", treeID.String())
	}
	http.Redirect(w, r, applicationsPath+"?"+values.Encode(), http.StatusMovedPermanently)
}

type workFormInput struct {
	TreeIDs []uuid.UUID
	Kind    string
	On      string
	Notes   string
	Yearly  bool
}

type workForm struct {
	ID            string
	Planned       bool
	Input         workFormInput
	CaseID        string
	Case          *app.CaseView
	Tree          app.NamedRef
	PlanTrees     []app.NamedRef
	DoneTrees     []app.NamedRef
	YearlyOn      string
	Template      *app.WorkTemplateView
	TemplateRange string
	TemplateID    uuid.UUID
	Groups        []caseTreeGroup
	Kinds         []work.Kind
	Today         string
	Back          string
	Error         string
}

func (f *workForm) setError(message string) { f.Error = message }

func workFormInputFrom(r *http.Request) workFormInput {
	in := workFormInput{
		Kind: r.PostFormValue("kind"), On: r.PostFormValue("on"), Notes: r.PostFormValue("notes"), Yearly: r.PostFormValue("yearly") == "true",
	}
	in.TreeIDs = chosenTrees(true, r.PostForm["trees"])
	return in
}

func (in *workFormInput) appInput() app.WorkInput {
	return app.WorkInput{TreeIDs: in.TreeIDs, Kind: in.Kind, On: in.On, Notes: in.Notes, Yearly: in.Yearly}
}

func (a *server) workFormTrees(w http.ResponseWriter, r *http.Request, form *workForm) bool {
	if form.CaseID != "" && form.Case == nil {
		c, ok := a.workCase(w, r, form.CaseID, form.ID == "")
		if !ok {
			return false
		}
		form.Case = &c
	}
	if form.ID != "" && !form.Planned {
		return true
	}
	var trees []app.TreeView
	if form.Case != nil {
		for _, t := range form.Case.Trees {
			if t.Active {
				trees = append(trees, app.TreeView{ID: t.ID, Name: t.Name, SpeciesID: t.SpeciesID, Species: t.Species, Status: tree.Active.String()})
			}
		}
	} else {
		all, err := a.listTreeViews(r)
		if err != nil {
			a.fail(w, r, "Error listing trees", err)
			return false
		}
		trees = all
	}
	checked := form.Input.TreeIDs
	if len(trees) == 1 && len(checked) == 0 && form.ID == "" {
		checked = []uuid.UUID{trees[0].ID}
	}
	form.Groups = treeGroups(trees, checked, form.Planned)
	return true
}

func (a *server) renderWorkForm(w http.ResponseWriter, r *http.Request, status int, form *workForm) {
	if !a.workFormTrees(w, r, form) {
		return
	}
	form.Kinds, form.Today = work.Kinds, userToday(r)
	if form.TemplateID != uuid.Nil && form.Template == nil {
		result, err := a.opts.Queries.Handle(r.Context(), app.FindWorkTemplateQuery{ID: form.TemplateID, Locale: localizerFrom(r.Context()).Locale()})
		if tmpl, ok := result.(app.WorkTemplateView); err == nil && ok {
			form.Template, form.TemplateRange = &tmpl, templateRange(localizerFrom(r.Context()).T, &tmpl)
		}
	}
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
		Planned: planned, Input: workFormInput{On: userToday(r)}, Back: q.Get("back"), CaseID: q.Get("case"),
	}
	treeID := optionalID(q.Get("tree"))
	if treeID != uuid.Nil {
		form.Input.TreeIDs = []uuid.UUID{treeID}
	}
	switch {
	case form.CaseID != "" && form.Back == "":
		form.Back = backCase
	case form.Back == "" && treeID != uuid.Nil:
		form.Back = backTree + treeID.String()
	}
	if kind, err := work.ParseKind(q.Get("kind")); err == nil {
		form.Input.Kind = kind.String()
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
		cmd   cqs.Command = app.LogWorkCmd{OwnerID: u.ID, CaseID: caseID, Input: form.Input.appInput(), At: time.Now()}
		saved             = "work_logged"
	)
	if planned {
		cmd, saved = app.PlanWorkCmd{ID: uuid.New(), OwnerID: u.ID, CaseID: caseID, Input: form.Input.appInput(), At: time.Now()}, "planned"
	}
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		a.workCommandError(w, r, err, form)
		return
	}
	if !planned {
		done := &finishedWork{Kind: form.Input.Kind, TreeIDs: form.Input.TreeIDs, On: form.Input.On, Back: form.Back, CaseID: caseID}
		if href := a.rulesOfferHref(r, done); href != "" {
			http.Redirect(w, r, href, http.StatusSeeOther)
			return
		}
	}
	http.Redirect(w, r, withSaved(workBack(form.Back, caseID, planned), saved), http.StatusSeeOther)
}

func workBack(back string, caseID uuid.UUID, planned bool) string {
	switch {
	case back == backCase && caseID != uuid.Nil:
		return casePath(caseID) + "#works"
	case strings.HasPrefix(back, backTree):
		if id, err := uuid.Parse(strings.TrimPrefix(back, backTree)); err == nil {
			if planned {
				return treesPath + "/" + id.String() + "#schedules"
			}
			return treesPath + "/" + id.String() + "#history"
		}
	case back == backHome:
		return "/"
	case back == backAlerts:
		return alertsPath
	case back == backAgenda:
		return agendaWorksPath
	}
	if planned {
		return agendaWorksPath
	}
	return applicationsPath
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
	form := &workForm{
		ID: v.ID.String(), Planned: v.Planned, PlanTrees: v.Trees, Back: back, CaseID: idOrEmpty(v.CaseID),
		Input:     workFormInput{Kind: v.Kind, On: v.On, Notes: v.Notes, Yearly: v.Yearly},
		DoneTrees: v.DoneTrees, YearlyOn: v.YearlyOn, TemplateID: v.TemplateID,
	}
	for _, t := range slices.Concat(v.Trees, v.DoneTrees) {
		form.Input.TreeIDs = append(form.Input.TreeIDs, t.ID)
	}
	if !v.Planned && len(v.Trees) > 0 {
		form.Tree = v.Trees[0]
	}
	return form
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
		return app.UpdateWorkCmd{ID: optionalID(form.ID), OwnerID: ownerID, Input: form.Input.appInput(), At: time.Now()}, "work_updated"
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
		return app.DeleteWorkCmd{ID: optionalID(form.ID), OwnerID: ownerID}, "work_deleted"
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
			ID: optionalID(form.ID), OwnerID: ownerID, DoneOn: r.PostFormValue("done_on"),
			TreeIDs: chosenTrees(r.PostFormValue("trees_listed") == "true", r.PostForm["trees"]), At: time.Now(),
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
	if saved == "work_done" {
		if href := a.rulesOfferHref(r, doneWorkOf(r, v, form.Back)); href != "" {
			http.Redirect(w, r, href, http.StatusSeeOther)
			return
		}
	}
	back := workBack(form.Back, v.CaseID, planned && saved != "work_done")
	switch {
	case saved != "work_done" || form.Back != "":
	case len(v.Trees) == 1:
		back = treesPath + "/" + v.Trees[0].ID.String() + "#history"
	default:
		back = agendaWorksPath
	}
	http.Redirect(w, r, withSaved(back, saved), http.StatusSeeOther)
}

func doneWorkOf(r *http.Request, v *app.WorkView, back string) *finishedWork {
	done := &finishedWork{Kind: v.Kind, On: r.PostFormValue("done_on"), Back: back, CaseID: v.CaseID}
	if done.On == "" {
		done.On = userToday(r)
	}
	if done.TreeIDs = chosenTrees(r.PostFormValue("trees_listed") == "true", r.PostForm["trees"]); done.TreeIDs == nil {
		for _, t := range v.Trees {
			done.TreeIDs = append(done.TreeIDs, t.ID)
		}
	}
	switch {
	case back != "":
	case len(v.Trees) == 1:
		done.Back = backTree + v.Trees[0].ID.String()
	default:
		done.Back = backAgenda
	}
	return done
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
