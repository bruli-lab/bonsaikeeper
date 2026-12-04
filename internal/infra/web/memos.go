package web

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/memo"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
)

const (
	memosPath           = "/reminders"
	agendaTabMemos      = "reminders"
	agendaMemosPath     = schedulesPath + "?show=" + agendaTabMemos
	doneMemosLimit      = 20
	savedMemoCreated    = "memo_created"
	savedMemoUpdated    = "memo_updated"
	savedMemoDeleted    = "memo_deleted"
	savedMemoDone       = "memo_done"
	savedMemoPostponed  = "memo_postponed"
	savedDoneMemoDelete = "done_memo_deleted"
)

var memoSavedMessages = map[string]string{
	savedMemoCreated:    "memos.saved.created",
	savedMemoUpdated:    "memos.saved.updated",
	savedMemoDeleted:    "memos.saved.deleted",
	savedMemoDone:       "memos.saved.done",
	savedMemoPostponed:  "memos.saved.postponed",
	savedDoneMemoDelete: "memos.saved.done_deleted",
}

type memoCard struct {
	app.MemoView
	CaseHref string
	Date     string
	Repeat   string
	Repeats  bool
	Overdue  bool
	DueToday bool
	Today    string
	Tomorrow string
	Back     string
}

type doneMemoCard struct {
	app.DoneMemoView
	CaseHref string
	Date     string
	Back     string
}

func (a *server) memoCards(r *http.Request, views []app.MemoView, back string) []memoCard {
	localizer := localizerFrom(r.Context())
	today := userToday(r)
	cards := make([]memoCard, 0, len(views))
	for i := range views {
		v := &views[i]
		card := memoCard{
			MemoView: *v, Date: formatDate(localizer.Locale(), v.DueOn), Repeat: repeatLabel(localizer.Locale(), localizer.T, memoRepeat(v)),
			Repeats: v.Unit != "once", Overdue: v.DueOn < today, DueToday: v.DueOn == today, Today: today, Tomorrow: tomorrowOf(today), Back: back,
		}
		if v.CaseID != uuid.Nil && back != backCase {
			card.CaseHref = casePath(v.CaseID)
		}
		cards = append(cards, card)
	}
	return cards
}

func (a *server) doneMemoCards(r *http.Request, views []app.DoneMemoView, back string) []doneMemoCard {
	locale := localizerFrom(r.Context()).Locale()
	cards := make([]doneMemoCard, 0, len(views))
	for i := range views {
		card := doneMemoCard{DoneMemoView: views[i], Date: formatDate(locale, views[i].DoneOn), Back: back}
		if views[i].CaseID != uuid.Nil && back != backCase {
			card.CaseHref = casePath(views[i].CaseID)
		}
		cards = append(cards, card)
	}
	return cards
}

func (a *server) listMemos(r *http.Request, treeID, caseID uuid.UUID) ([]app.MemoView, error) {
	u, _ := currentUser(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.ListMemosQuery{OwnerID: u.ID, TreeID: treeID, CaseID: caseID})
	if err != nil {
		return nil, err
	}
	views, ok := result.([]app.MemoView)
	if !ok {
		return nil, errUnexpectedResult
	}
	return views, nil
}

func (a *server) listDoneMemos(r *http.Request, caseID uuid.UUID, limit int) (app.DoneMemosView, error) {
	u, _ := currentUser(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.ListDoneMemosQuery{OwnerID: u.ID, CaseID: caseID, Limit: limit})
	if err != nil {
		return app.DoneMemosView{}, err
	}
	view, ok := result.(app.DoneMemosView)
	if !ok {
		return app.DoneMemosView{}, errUnexpectedResult
	}
	return view, nil
}

type memoFormInput struct {
	Title   string
	Notes   string
	TreeIDs []uuid.UUID
	On      string
	Repeat  repeatFormInput
}

type memoForm struct {
	ID     string
	Input  memoFormInput
	View   *app.MemoView
	Card   *memoCard
	CaseID string
	Case   *app.CaseView
	Groups []caseTreeGroup
	Repeat repeatFields
	Today  string
	Back   string
	Error  string
}

func (f *memoForm) setError(message string) { f.Error = message }

func memoFormInputFrom(r *http.Request) memoFormInput {
	return memoFormInput{
		Title: r.PostFormValue("title"), Notes: r.PostFormValue("notes"), On: r.PostFormValue("next_on"),
		TreeIDs: chosenTrees(true, r.PostForm["trees"]), Repeat: repeatFormInputFrom(r),
	}
}

func (in *memoFormInput) appInput() app.MemoInput {
	return app.MemoInput{Title: in.Title, Notes: in.Notes, TreeIDs: in.TreeIDs, On: in.On, Repeat: in.Repeat.appInput(in.On)}
}

func (a *server) memoFormTrees(w http.ResponseWriter, r *http.Request, form *memoForm) bool {
	if form.CaseID != "" && form.Case == nil {
		c, ok := a.workCase(w, r, form.CaseID, form.ID == "")
		if !ok {
			return false
		}
		form.Case = &c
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
	if form.Case != nil && len(trees) == 1 && len(checked) == 0 && form.ID == "" {
		checked = []uuid.UUID{trees[0].ID}
	}
	form.Groups = treeGroups(trees, checked, true)
	return true
}

func (a *server) renderMemoForm(w http.ResponseWriter, r *http.Request, status int, form *memoForm) {
	if !a.memoFormTrees(w, r, form) {
		return
	}
	form.Today = userToday(r)
	form.Repeat = newRepeatFields(localizerFrom(r.Context()).T, &form.Input.Repeat, form.Input.On, "next_on")
	form.Repeat.DateLabel = "memos.field.on"
	if form.View != nil {
		cards := a.memoCards(r, []app.MemoView{*form.View}, form.Back)
		form.Card = &cards[0]
	}
	titleKey := "memos.new"
	if form.ID != "" {
		titleKey = "memos.edit_title"
	}
	page := pageApplications
	if form.Case != nil {
		page = pageHealth
	}
	a.render(w, r, status, &view{Template: "memo_form.html", Page: page, TitleKey: titleKey, Data: form})
}

func (a *server) newMemoForm(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	form := &memoForm{Input: memoFormInput{On: userToday(r), Repeat: defaultRepeatInput(presetOnce)}, Back: q.Get("back"), CaseID: q.Get("case")}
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
	a.renderMemoForm(w, r, http.StatusOK, form)
}

func (a *server) createMemo(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	form := &memoForm{Input: memoFormInputFrom(r), Back: r.PostFormValue("back"), CaseID: r.PostFormValue("case")}
	caseID := optionalID(form.CaseID)
	if form.CaseID != "" && caseID == uuid.Nil {
		a.notFound(w, r)
		return
	}
	if err := form.Input.Repeat.validate(form.Input.On); err != nil {
		a.memoCommandError(w, r, err, form)
		return
	}
	cmd := app.CreateMemoCmd{ID: uuid.New(), OwnerID: u.ID, CaseID: caseID, Input: form.Input.appInput(), At: time.Now()}
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		a.memoCommandError(w, r, err, form)
		return
	}
	http.Redirect(w, r, withSaved(memoBack(form.Back, caseID), savedMemoCreated), http.StatusSeeOther)
}

func memoBack(back string, caseID uuid.UUID) string {
	switch {
	case back == backCase && caseID != uuid.Nil:
		return casePath(caseID) + "#reminders"
	case strings.HasPrefix(back, backTree):
		if id, err := uuid.Parse(strings.TrimPrefix(back, backTree)); err == nil {
			return treesPath + "/" + id.String() + "#schedules"
		}
	case back == backHome:
		return "/"
	case back == backAlerts:
		return alertsPath
	}
	return agendaMemosPath
}

func (a *server) findMemoView(w http.ResponseWriter, r *http.Request) (*app.MemoView, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return nil, false
	}
	u, _ := currentUser(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.FindMemoQuery{ID: id, OwnerID: u.ID})
	switch {
	case errors.Is(err, memo.ErrNotFound):
		a.notFound(w, r)
		return nil, false
	case err != nil:
		a.fail(w, r, "Error finding reminder", err)
		return nil, false
	}
	v, ok := result.(app.MemoView)
	if !ok {
		a.fail(w, r, "Error finding reminder", errUnexpectedResult)
		return nil, false
	}
	return &v, true
}

func memoFormOf(r *http.Request, v *app.MemoView) *memoForm {
	back := r.URL.Query().Get("back")
	if back == "" {
		back = r.PostFormValue("back")
	}
	form := &memoForm{
		ID: v.ID.String(), View: v, Back: back, CaseID: idOrEmpty(v.CaseID),
		Input: memoFormInput{Title: v.Title, Notes: v.Notes, On: v.DueOn, Repeat: repeatFormOf(memoRepeat(v))},
	}
	for _, t := range v.Trees {
		form.Input.TreeIDs = append(form.Input.TreeIDs, t.ID)
	}
	return form
}

func (a *server) memoPage(w http.ResponseWriter, r *http.Request) {
	v, ok := a.findMemoView(w, r)
	if !ok {
		return
	}
	a.renderMemoForm(w, r, http.StatusOK, memoFormOf(r, v))
}

func (a *server) updateMemo(w http.ResponseWriter, r *http.Request) {
	a.memoAction(w, r, func(form *memoForm, ownerID uuid.UUID) (cqs.Command, string, error) {
		form.Input = memoFormInputFrom(r)
		if err := form.Input.Repeat.validate(form.Input.On); err != nil {
			return nil, "", err
		}
		return app.UpdateMemoCmd{ID: optionalID(form.ID), OwnerID: ownerID, Input: form.Input.appInput(), At: time.Now()}, savedMemoUpdated, nil
	})
}

func (a *server) deleteMemo(w http.ResponseWriter, r *http.Request) {
	a.memoAction(w, r, func(form *memoForm, ownerID uuid.UUID) (cqs.Command, string, error) {
		return app.DeleteMemoCmd{ID: optionalID(form.ID), OwnerID: ownerID}, savedMemoDeleted, nil
	})
}

func (a *server) doMemo(w http.ResponseWriter, r *http.Request) {
	a.memoAction(w, r, func(form *memoForm, ownerID uuid.UUID) (cqs.Command, string, error) {
		return app.DoMemoCmd{
			ID: optionalID(form.ID), OwnerID: ownerID, DoneID: uuid.New(), ExpectedDueOn: r.PostFormValue("due_on"),
			DoneOn: r.PostFormValue("done_on"), At: time.Now(),
		}, savedMemoDone, nil
	})
}

func (a *server) postponeMemo(w http.ResponseWriter, r *http.Request) {
	a.memoAction(w, r, func(form *memoForm, ownerID uuid.UUID) (cqs.Command, string, error) {
		return app.PostponeMemoCmd{
			ID: optionalID(form.ID), OwnerID: ownerID, ExpectedDueOn: r.PostFormValue("due_on"), To: r.PostFormValue("to"), At: time.Now(),
		}, savedMemoPostponed, nil
	})
}

func (a *server) memoAction(w http.ResponseWriter, r *http.Request, command func(form *memoForm, ownerID uuid.UUID) (cqs.Command, string, error)) {
	v, ok := a.findMemoView(w, r)
	if !ok {
		return
	}
	u, _ := currentUser(r.Context())
	form := memoFormOf(r, v)
	cmd, saved, err := command(form, u.ID)
	if err == nil {
		_, err = a.opts.Commands.Handle(r.Context(), cmd)
	}
	if err != nil {
		a.memoCommandError(w, r, err, form)
		return
	}
	http.Redirect(w, r, withSaved(memoBack(form.Back, v.CaseID), saved), http.StatusSeeOther)
}

func (a *server) deleteDoneMemo(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	u, _ := currentUser(r.Context())
	_, err = a.opts.Commands.Handle(r.Context(), app.DeleteDoneMemoCmd{ID: id, OwnerID: u.ID})
	switch {
	case errors.Is(err, memo.ErrDoneNotFound):
		a.notFound(w, r)
	case err != nil:
		a.fail(w, r, "Error deleting done reminder", err)
	default:
		http.Redirect(w, r, withSaved(memoBack(r.PostFormValue("back"), optionalID(r.PostFormValue("case"))), savedDoneMemoDelete), http.StatusSeeOther)
	}
}

func (a *server) memoCommandError(w http.ResponseWriter, r *http.Request, err error, form *memoForm) {
	switch {
	case errors.Is(err, memo.ErrNotFound), errors.Is(err, health.ErrCaseNotFound):
		a.notFound(w, r)
		return
	case errors.Is(err, health.ErrCaseClosed):
		http.Redirect(w, r, casePath(optionalID(form.CaseID)), http.StatusSeeOther)
		return
	}
	a.formError(w, r, err, form, func(status int) { a.renderMemoForm(w, r, status, form) })
}
