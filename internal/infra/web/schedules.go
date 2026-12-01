package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
)

const (
	backAgenda        = "agenda"
	backSchedule      = "schedule"
	backTree          = "tree:"
	schedulesPath     = "/schedules"
	treeScheduleLimit = 3
)

var scheduleSavedMessages = map[string]string{
	"created":   "schedules.saved.created",
	"updated":   "schedules.saved.updated",
	"deleted":   "schedules.saved.deleted",
	"done":      "schedules.saved.done",
	"finished":  "schedules.saved.finished",
	"repeats":   "schedules.saved.repeats",
	"postponed": "schedules.saved.postponed",
	"paused":    "schedules.saved.paused",
	"resumed":   "schedules.saved.resumed",
}

type scheduleCard struct {
	app.ScheduleView
	Date     string
	Repeat   string
	Overdue  bool
	Today    string
	Tomorrow string
	Back     string
}

type scheduleGroup struct {
	Key       string
	Schedules []scheduleCard
}

type schedulesPageData struct {
	Groups []scheduleGroup
	Count  int
	Saved  string
}

func repeatLabel(localize func(key string, args ...any) string, unit string, every int) string {
	switch {
	case unit == care.Once.String():
		return localize("schedules.repeat.once")
	case every == 1:
		return localize("schedules.repeat." + unit + ".one")
	}
	return localize("schedules.repeat."+unit, every)
}

func tomorrowOf(today string) string {
	d, err := time.Parse(time.DateOnly, today)
	if err != nil {
		return today
	}
	return d.AddDate(0, 0, 1).Format(time.DateOnly)
}

func (a *server) scheduleCards(r *http.Request, views []app.ScheduleView, back string) []scheduleCard {
	localizer := localizerFrom(r.Context())
	today := userToday(r)
	cards := make([]scheduleCard, 0, len(views))
	for i := range views {
		cards = append(cards, scheduleCard{
			ScheduleView: views[i], Date: formatDate(localizer.Locale(), views[i].DueOn), Repeat: repeatLabel(localizer.T, views[i].Unit, views[i].Every),
			Overdue: !views[i].Paused && views[i].DueOn < today, Today: today, Tomorrow: tomorrowOf(today), Back: back,
		})
	}
	return cards
}

func groupSchedules(cards []scheduleCard) []scheduleGroup {
	groups := []scheduleGroup{{Key: "overdue"}, {Key: "today"}, {Key: "upcoming"}, {Key: "paused"}}
	for i := range cards {
		index := 2
		switch {
		case cards[i].Paused:
			index = 3
		case cards[i].Overdue:
			index = 0
		case cards[i].DueOn == cards[i].Today:
			index = 1
		}
		groups[index].Schedules = append(groups[index].Schedules, cards[i])
	}
	out := groups[:0]
	for _, g := range groups {
		if len(g.Schedules) > 0 {
			out = append(out, g)
		}
	}
	return out
}

func (a *server) listSchedules(r *http.Request, query *app.ListSchedulesQuery) ([]app.ScheduleView, error) {
	u, _ := currentUser(r.Context())
	query.OwnerID, query.Locale = u.ID, localizerFrom(r.Context()).Locale()
	result, err := a.opts.Queries.Handle(r.Context(), *query)
	if err != nil {
		return nil, err
	}
	views, ok := result.([]app.ScheduleView)
	if !ok {
		return nil, errUnexpectedResult
	}
	return views, nil
}

func (a *server) schedulesPage(w http.ResponseWriter, r *http.Request) {
	views, err := a.listSchedules(r, &app.ListSchedulesQuery{})
	if err != nil {
		a.fail(w, r, "Error listing schedules", err)
		return
	}
	cards := a.scheduleCards(r, views, backAgenda)
	data := &schedulesPageData{Groups: groupSchedules(cards), Count: len(cards)}
	if key, found := scheduleSavedMessages[r.URL.Query().Get("saved")]; found {
		data.Saved = localizerFrom(r.Context()).T(key)
	}
	a.render(w, r, http.StatusOK, &view{Template: "schedules.html", Page: pageApplications, TitleKey: "schedules.title", Data: data})
}

type scheduleFormInput struct {
	ProductID string
	Method    string
	Dose      string
	Notes     string
	NextOn    string
	Unit      string
	Every     string
	Species   []string
}

type scheduleForm struct {
	ID            string
	Input         scheduleFormInput
	View          *app.ScheduleView
	Card          *scheduleCard
	MyProducts    []productChoice
	OtherProducts []productChoice
	Species       []speciesTrees
	Methods       []product.Method
	Units         []care.Unit
	Today         string
	Saved         string
	Error         string
}

func (f *scheduleForm) setError(message string) { f.Error = message }

func scheduleFormInputFrom(r *http.Request) scheduleFormInput {
	return scheduleFormInput{
		ProductID: r.PostFormValue("product"),
		Method:    r.PostFormValue("method"),
		Dose:      r.PostFormValue("dose"),
		Notes:     r.PostFormValue("notes"),
		NextOn:    r.PostFormValue("next_on"),
		Unit:      r.PostFormValue("unit"),
		Every:     r.PostFormValue("every"),
		Species:   r.PostForm["species"],
	}
}

func parseEvery(value string) int {
	every, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return 0
	}
	return every
}

func (in *scheduleFormInput) appInput() app.ScheduleInput {
	return app.ScheduleInput{
		ProductID: optionalID(in.ProductID), Method: in.Method, Dose: in.Dose, Notes: in.Notes, NextOn: in.NextOn, Unit: in.Unit, Every: parseEvery(in.Every),
	}
}

func (in *scheduleFormInput) speciesIDs() []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(in.Species))
	for _, value := range in.Species {
		if id := optionalID(value); id != uuid.Nil {
			ids = append(ids, id)
		}
	}
	return ids
}

func (a *server) renderScheduleForm(w http.ResponseWriter, r *http.Request, status int, form *scheduleForm) {
	var err error
	form.MyProducts, form.OtherProducts, err = a.productChoices(r, form.Input.ProductID)
	if err != nil {
		a.fail(w, r, "Error listing products", err)
		return
	}
	trees, err := a.listTreeViews(r)
	if err != nil {
		a.fail(w, r, "Error listing trees", err)
		return
	}
	form.Species = activeSpecies(localizerFrom(r.Context()).Locale(), trees, form.Input.Species)
	if form.View != nil {
		form.Species = withScheduledSpecies(form.Species, form.View.Species, form.Input.Species)
		card := a.scheduleCards(r, []app.ScheduleView{*form.View}, backSchedule)[0]
		form.Card = &card
	}
	form.Methods, form.Units, form.Today = product.Methods, care.Units, userToday(r)
	titleKey := "schedules.new"
	if form.ID != "" {
		titleKey = "schedules.details"
	}
	a.render(w, r, status, &view{Template: "schedule_form.html", Page: pageApplications, TitleKey: titleKey, Data: form})
}

func withScheduledSpecies(species []speciesTrees, scheduled []app.NamedRef, selected []string) []speciesTrees {
	for _, ref := range scheduled {
		known := false
		for i := range species {
			known = known || species[i].ID == ref.ID.String()
		}
		if !known {
			id := ref.ID.String()
			species = append(species, speciesTrees{ID: id, Name: ref.Name, Selected: containsString(selected, id)})
		}
	}
	return species
}

func containsString(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}

func (a *server) newScheduleForm(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	input := scheduleFormInput{NextOn: userToday(r), Unit: care.Months.String(), Every: "1", ProductID: idOrEmpty(optionalID(q.Get("product"))), Species: q["species"]}
	a.renderScheduleForm(w, r, http.StatusOK, &scheduleForm{Input: input})
}

func (a *server) createSchedule(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	form := &scheduleForm{Input: scheduleFormInputFrom(r)}
	cmd := app.CreateScheduleCmd{ID: uuid.New(), OwnerID: u.ID, Input: form.Input.appInput(), SpeciesIDs: form.Input.speciesIDs(), At: time.Now()}
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		a.scheduleCommandError(w, r, err, form)
		return
	}
	http.Redirect(w, r, schedulesPath+"?saved=created", http.StatusSeeOther)
}

func (a *server) findSchedule(w http.ResponseWriter, r *http.Request) (*app.ScheduleView, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return nil, false
	}
	u, _ := currentUser(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.FindScheduleQuery{ID: id, OwnerID: u.ID, Locale: localizerFrom(r.Context()).Locale()})
	switch {
	case errors.Is(err, care.ErrScheduleNotFound):
		a.notFound(w, r)
		return nil, false
	case err != nil:
		a.fail(w, r, "Error finding schedule", err)
		return nil, false
	}
	v, ok := result.(app.ScheduleView)
	if !ok {
		a.fail(w, r, "Error finding schedule", errUnexpectedResult)
		return nil, false
	}
	return &v, true
}

func scheduleFormOf(v *app.ScheduleView) *scheduleForm {
	species := make([]string, 0, len(v.Species))
	for _, s := range v.Species {
		species = append(species, s.ID.String())
	}
	every := ""
	if v.Every > 0 {
		every = strconv.Itoa(v.Every)
	}
	return &scheduleForm{ID: v.ID.String(), View: v, Input: scheduleFormInput{
		ProductID: v.ProductID.String(), Method: v.Method, Dose: v.Dose, Notes: v.Notes, NextOn: v.DueOn, Unit: v.Unit, Every: every, Species: species,
	}}
}

func (a *server) schedulePage(w http.ResponseWriter, r *http.Request) {
	v, ok := a.findSchedule(w, r)
	if !ok {
		return
	}
	form := scheduleFormOf(v)
	if key, found := scheduleSavedMessages[r.URL.Query().Get("saved")]; found {
		form.Saved = localizerFrom(r.Context()).T(key)
	}
	a.renderScheduleForm(w, r, http.StatusOK, form)
}

func (a *server) updateSchedule(w http.ResponseWriter, r *http.Request) {
	v, ok := a.findSchedule(w, r)
	if !ok {
		return
	}
	u, _ := currentUser(r.Context())
	form := scheduleFormOf(v)
	form.Input = scheduleFormInputFrom(r)
	cmd := app.UpdateScheduleCmd{ID: v.ID, OwnerID: u.ID, Input: form.Input.appInput(), SpeciesIDs: form.Input.speciesIDs(), At: time.Now()}
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		a.scheduleCommandError(w, r, err, form)
		return
	}
	http.Redirect(w, r, schedulesPath+"/"+v.ID.String()+"?saved=updated", http.StatusSeeOther)
}

func backTarget(r *http.Request, v *app.ScheduleView) string {
	value := r.PostFormValue("back")
	if value == backSchedule {
		return schedulesPath + "/" + v.ID.String()
	}
	for _, ref := range v.Trees {
		if value == backTree+ref.ID.String() {
			return "/trees/" + ref.ID.String()
		}
	}
	return schedulesPath
}

func withSaved(path, saved string) string {
	return path + "?saved=" + saved
}

func (a *server) scheduleAction(w http.ResponseWriter, r *http.Request, command func(id, ownerID uuid.UUID) (cqs.Command, string)) {
	v, ok := a.findSchedule(w, r)
	if !ok {
		return
	}
	u, _ := currentUser(r.Context())
	cmd, saved := command(v.ID, u.ID)
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		form := scheduleFormOf(v)
		a.scheduleCommandError(w, r, err, form)
		return
	}
	back := backTarget(r, v)
	if saved == "finished" || saved == "deleted" {
		back = schedulesPath
	}
	http.Redirect(w, r, withSaved(back, saved), http.StatusSeeOther)
}

func (a *server) doSchedule(w http.ResponseWriter, r *http.Request) {
	a.scheduleAction(w, r, func(id, ownerID uuid.UUID) (cqs.Command, string) {
		saved := "done"
		if r.PostFormValue("once") == "true" {
			saved = "finished"
		}
		return app.DoScheduleCmd{ID: id, OwnerID: ownerID, ApplicationID: uuid.New(), DoneOn: r.PostFormValue("done_on"), At: time.Now()}, saved
	})
}

func (a *server) postponeSchedule(w http.ResponseWriter, r *http.Request) {
	a.scheduleAction(w, r, func(id, ownerID uuid.UUID) (cqs.Command, string) {
		return app.PostponeScheduleCmd{ID: id, OwnerID: ownerID, To: r.PostFormValue("to"), At: time.Now()}, "postponed"
	})
}

func (a *server) pauseSchedule(w http.ResponseWriter, r *http.Request) {
	a.scheduleAction(w, r, func(id, ownerID uuid.UUID) (cqs.Command, string) {
		return app.PauseScheduleCmd{ID: id, OwnerID: ownerID, Paused: true, At: time.Now()}, "paused"
	})
}

func (a *server) resumeSchedule(w http.ResponseWriter, r *http.Request) {
	a.scheduleAction(w, r, func(id, ownerID uuid.UUID) (cqs.Command, string) {
		return app.PauseScheduleCmd{ID: id, OwnerID: ownerID, Paused: false, At: time.Now()}, "resumed"
	})
}

func (a *server) deleteSchedule(w http.ResponseWriter, r *http.Request) {
	a.scheduleAction(w, r, func(id, ownerID uuid.UUID) (cqs.Command, string) {
		return app.DeleteScheduleCmd{ID: id, OwnerID: ownerID}, "deleted"
	})
}

func (a *server) scheduleCommandError(w http.ResponseWriter, r *http.Request, err error, form *scheduleForm) {
	if errors.Is(err, care.ErrScheduleNotFound) {
		a.notFound(w, r)
		return
	}
	a.formError(w, r, err, form, func(status int) { a.renderScheduleForm(w, r, status, form) })
}

func (a *server) treeSchedules(r *http.Request, t *app.TreeView) ([]scheduleCard, error) {
	if t.Status != tree.Active.String() {
		return nil, nil
	}
	views, err := a.listSchedules(r, &app.ListSchedulesQuery{SpeciesID: t.SpeciesID})
	if err != nil {
		return nil, err
	}
	active := views[:0]
	for i := range views {
		if !views[i].Paused {
			active = append(active, views[i])
		}
	}
	cards := a.scheduleCards(r, active, backTree+t.ID.String())
	return cards[:min(len(cards), treeScheduleLimit)], nil
}

func (a *server) dueSchedules(r *http.Request) (int, error) {
	views, err := a.listSchedules(r, &app.ListSchedulesQuery{})
	if err != nil {
		return 0, err
	}
	today := userToday(r)
	due := 0
	for i := range views {
		if !views[i].Paused && views[i].DueOn <= today {
			due++
		}
	}
	return due, nil
}
