package web

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/google/uuid"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

const (
	pageTrees = "trees"
	treesPath = "/trees"
)

var treeSavedMessages = map[string]string{
	"created":        "trees.saved.created",
	"updated":        "trees.saved.updated",
	"deleted":        "trees.saved.deleted",
	"recovered":      "trees.saved.recovered",
	"usual_planned":  "trees.saved.usual_planned",
	"usual_answered": "trees.saved.usual_answered",
	"usual_declined": "trees.saved.usual_declined",
	"photos":         "photos.saved.uploaded",
	"photo_deleted":  "photos.saved.deleted",
}

type treeCard struct {
	app.TreeView
	Year  string
	Cover string
}

func idOrEmpty(id uuid.UUID) string {
	if id == uuid.Nil {
		return ""
	}
	return id.String()
}

type speciesOption struct {
	ID   string
	Name string
}

type treesPageData struct {
	Trees    []treeCard
	Species  []speciesOption
	Statuses []tree.Status
	Active   int
	Deleted  int
	Saved    string
}

func (a *server) treesPage(w http.ResponseWriter, r *http.Request) {
	locale := localizerFrom(r.Context()).Locale()
	views, err := a.listTrees(r, false)
	if err != nil {
		a.fail(w, r, "Error listing trees", err)
		return
	}
	deleted, err := a.listTrees(r, true)
	if err != nil {
		a.fail(w, r, "Error listing trees", err)
		return
	}
	data := &treesPageData{Statuses: tree.Statuses, Trees: make([]treeCard, 0, len(views)), Deleted: len(deleted)}
	seen := map[uuid.UUID]bool{}
	for i := range views {
		data.Trees = append(data.Trees, treeCard{TreeView: views[i], Year: yearOf(views[i].AcquiredOn), Cover: idOrEmpty(views[i].CoverID)})
		if views[i].Status == tree.Active.String() {
			data.Active++
		}
		if !seen[views[i].SpeciesID] {
			seen[views[i].SpeciesID] = true
			data.Species = append(data.Species, speciesOption{ID: views[i].SpeciesID.String(), Name: views[i].Species})
		}
	}
	collator := collate.New(language.Make(locale), collate.IgnoreCase)
	slices.SortFunc(data.Species, func(x, y speciesOption) int { return collator.CompareString(x.Name, y.Name) })
	if key, found := treeSavedMessages[r.URL.Query().Get("saved")]; found {
		data.Saved = localizerFrom(r.Context()).T(key)
	} else {
		data.Saved = agendaSavedMessage(r)
	}
	a.render(w, r, http.StatusOK, &view{Template: "trees.html", Page: pageTrees, TitleKey: "trees.title", Data: data})
}

func yearOf(date string) string {
	year, _, _ := strings.Cut(date, "-")
	return year
}

func formatDate(locale, value string) string {
	d, err := time.Parse(time.DateOnly, value)
	if err != nil {
		return value
	}
	if locale == "en" {
		return d.Format("Jan 2, 2006")
	}
	return d.Format("02/01/2006")
}

type treeDetailData struct {
	Tree         app.TreeView
	AcquiredOn   string
	History      []historyEntry
	HistoryTotal int
	Upcoming     []upcomingEntry
	Calendar     *calendarMonthData
	UsualWorks   []usualWork
	Rules        []ruleCard
	plannedWorks []workCard
	OpenCases    []app.CaseView
	ClosedCases  []app.CaseView
	Cover        *photoCard
	Years        []photoYear
	Count        int
	Limits       uploadLimits
	Saved        string
	Error        string
}

type upcomingEntry struct {
	On       string
	Schedule *scheduleCard
	Work     *workCard
	Memo     *memoCard
}

func mergeUpcoming(schedules []scheduleCard, works []workCard, memos []memoCard) []upcomingEntry {
	entries := make([]upcomingEntry, 0, len(schedules)+len(works)+len(memos))
	for i := range schedules {
		entries = append(entries, upcomingEntry{On: schedules[i].DueOn, Schedule: &schedules[i]})
	}
	for i := range works {
		entries = append(entries, upcomingEntry{On: works[i].On, Work: &works[i]})
	}
	for i := range memos {
		entries = append(entries, upcomingEntry{On: memos[i].DueOn, Memo: &memos[i]})
	}
	slices.SortStableFunc(entries, func(a, b upcomingEntry) int { return strings.Compare(a.On, b.On) })
	return entries
}

func (a *server) findTree(w http.ResponseWriter, r *http.Request) (app.TreeView, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return app.TreeView{}, false
	}
	u, _ := currentUser(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.FindTreeQuery{ID: id, OwnerID: u.ID, Locale: localizerFrom(r.Context()).Locale()})
	switch {
	case errors.Is(err, tree.ErrNotFound):
		a.notFound(w, r)
		return app.TreeView{}, false
	case err != nil:
		a.fail(w, r, "Error finding tree", err)
		return app.TreeView{}, false
	}
	v, ok := result.(app.TreeView)
	if !ok {
		a.fail(w, r, "Error finding tree", errUnexpectedResult)
		return app.TreeView{}, false
	}
	return v, true
}

func (a *server) treePage(w http.ResponseWriter, r *http.Request) {
	v, ok := a.findTree(w, r)
	if !ok {
		return
	}
	data := &treeDetailData{}
	if key, found := treeSavedMessages[r.URL.Query().Get("saved")]; found {
		data.Saved = localizerFrom(r.Context()).T(key)
	} else {
		data.Saved = agendaSavedMessage(r)
	}
	a.renderTreePage(w, r, http.StatusOK, &v, data)
}

func (a *server) renderTreePage(w http.ResponseWriter, r *http.Request, status int, v *app.TreeView, data *treeDetailData) {
	views, ok := a.listTreePhotos(w, r, v.ID)
	if !ok {
		return
	}
	data.Tree = *v
	if err := a.treeHistory(r, data); err != nil {
		a.fail(w, r, "Error listing the history", err)
		return
	}
	schedules, err := a.treeSchedules(r, v)
	if err != nil {
		a.fail(w, r, "Error listing schedules", err)
		return
	}
	memos, err := a.listMemos(r, v.ID, uuid.Nil)
	if err != nil {
		a.fail(w, r, "Error listing reminders", err)
		return
	}
	data.Upcoming = mergeUpcoming(schedules, data.plannedWorks, a.memoCards(r, memos, backTree+v.ID.String()))
	if v.Status == "active" {
		if data.UsualWorks, err = a.usualWorks(r, v.ID); err != nil {
			a.fail(w, r, "Error listing usual works", err)
			return
		}
		if data.Rules, err = a.treeRules(r, v.ID); err != nil {
			a.fail(w, r, "Error listing rules", err)
			return
		}
		month := calendarMonth(r.URL.Query().Get("month"), userToday(r))
		href := func(m string) string { return treesPath + "/" + v.ID.String() + "?month=" + m + "#calendar" }
		if data.Calendar, err = a.calendarMonth(r, month, calendarFilter{TreeID: v.ID}, href); err != nil {
			a.fail(w, r, "Error building the calendar", err)
			return
		}
	}
	cases, err := a.listCases(r, v.ID)
	if err != nil {
		a.fail(w, r, "Error listing cases", err)
		return
	}
	data.OpenCases, data.ClosedCases = splitCases(cases)
	locale := localizerFrom(r.Context()).Locale()
	cards := photoCards(locale, views)
	data.Tree, data.AcquiredOn, data.Limits = *v, formatDate(locale, v.AcquiredOn), limits
	data.Years, data.Count = groupPhotos(cards), len(cards)
	for i := range cards {
		if cards[i].Cover {
			data.Cover = &cards[i]
		}
	}
	a.render(w, r, status, &view{Template: "tree.html", Page: pageTrees, TitleKey: "trees.details", Data: data})
}

type speciesChoice struct {
	ID             string
	Name           string
	ScientificName string
	Selected       bool
}

type treeFormInput struct {
	Name       string
	SpeciesID  string
	AcquiredOn string
	Source     string
	Status     string
	Notes      string
}

type treeForm struct {
	ID           string
	Input        treeFormInput
	MySpecies    []speciesChoice
	OtherSpecies []speciesChoice
	Sources      []tree.Source
	Statuses     []tree.Status
	Today        string
	Error        string
}

func (f *treeForm) setError(message string) { f.Error = message }

func treeFormInputFrom(r *http.Request) treeFormInput {
	return treeFormInput{
		Name:       r.PostFormValue("name"),
		SpeciesID:  r.PostFormValue("species"),
		AcquiredOn: r.PostFormValue("acquired_on"),
		Source:     r.PostFormValue("source"),
		Status:     r.PostFormValue("status"),
		Notes:      r.PostFormValue("notes"),
	}
}

func (in *treeFormInput) appInput() app.TreeInput {
	speciesID, err := uuid.Parse(in.SpeciesID)
	if err != nil {
		speciesID = uuid.Nil
	}
	return app.TreeInput{Name: in.Name, SpeciesID: speciesID, AcquiredOn: in.AcquiredOn, Source: in.Source, Status: in.Status, Notes: in.Notes}
}

func (a *server) renderTreeForm(w http.ResponseWriter, r *http.Request, status int, form *treeForm) {
	speciesViews, err := a.findAllSpecies(r)
	if err != nil {
		a.fail(w, r, "Error listing species", err)
		return
	}
	for i := range speciesViews {
		choice := speciesChoice{
			ID: speciesViews[i].ID.String(), Name: speciesViews[i].Name, ScientificName: speciesViews[i].ScientificName,
			Selected: speciesViews[i].ID.String() == form.Input.SpeciesID,
		}
		if speciesViews[i].Mine {
			form.MySpecies = append(form.MySpecies, choice)
			continue
		}
		form.OtherSpecies = append(form.OtherSpecies, choice)
	}
	form.Sources, form.Statuses = tree.Sources, tree.Statuses
	form.Today = userToday(r)
	titleKey := "trees.new"
	if form.ID != "" {
		titleKey = "trees.edit_title"
	}
	a.render(w, r, status, &view{Template: "tree_form.html", Page: pageTrees, TitleKey: titleKey, Data: form})
}

func (a *server) newTreeForm(w http.ResponseWriter, r *http.Request) {
	a.renderTreeForm(w, r, http.StatusOK, &treeForm{Input: treeFormInput{Status: tree.Active.String()}})
}

func (a *server) createTree(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	form := &treeForm{Input: treeFormInputFrom(r)}
	cmd := app.CreateTreeCmd{ID: uuid.New(), OwnerID: u.ID, Input: form.Input.appInput(), At: time.Now()}
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		a.treeCommandError(w, r, err, form)
		return
	}
	http.Redirect(w, r, treesPath+"/"+cmd.ID.String()+"?saved=created", http.StatusSeeOther)
}

func (a *server) editTreeForm(w http.ResponseWriter, r *http.Request) {
	v, ok := a.findTree(w, r)
	if !ok {
		return
	}
	a.renderTreeForm(w, r, http.StatusOK, &treeForm{ID: v.ID.String(), Input: treeFormInput{
		Name: v.Name, SpeciesID: v.SpeciesID.String(), AcquiredOn: v.AcquiredOn, Source: v.Source, Status: v.Status, Notes: v.Notes,
	}})
}

func (a *server) updateTree(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	u, _ := currentUser(r.Context())
	form := &treeForm{ID: id.String(), Input: treeFormInputFrom(r)}
	cmd := app.UpdateTreeCmd{ID: id, OwnerID: u.ID, Input: form.Input.appInput(), At: time.Now()}
	if _, err = a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		a.treeCommandError(w, r, err, form)
		return
	}
	http.Redirect(w, r, treesPath+"/"+id.String()+"?saved=updated", http.StatusSeeOther)
}

func (a *server) deleteTree(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	u, _ := currentUser(r.Context())
	_, err = a.opts.Commands.Handle(r.Context(), app.DeleteTreeCmd{ID: id, OwnerID: u.ID, At: time.Now()})
	switch {
	case errors.Is(err, tree.ErrNotFound):
		a.notFound(w, r)
	case err != nil:
		a.fail(w, r, "Error deleting tree", err)
	default:
		http.Redirect(w, r, treesPath+"?saved=deleted", http.StatusSeeOther)
	}
}

func (a *server) treeCommandError(w http.ResponseWriter, r *http.Request, err error, form *treeForm) {
	if errors.Is(err, tree.ErrNotFound) {
		a.notFound(w, r)
		return
	}
	a.formError(w, r, err, form, func(status int) { a.renderTreeForm(w, r, status, form) })
}
