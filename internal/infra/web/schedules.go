package web

import (
	"errors"
	"net/http"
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
	backHome          = "home"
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
	Date          string
	Repeat        string
	Overdue       bool
	Today         string
	Tomorrow      string
	Back          string
	UpcomingDates []string
	CalendarHref  string
}

type scheduleGroup struct {
	Key       string
	Schedules []scheduleCard
}

type schedulesPageData struct {
	Groups       []scheduleGroup
	Count        int
	Saved        string
	Filter       agendaFilter
	CalendarHref string
	Filtered     bool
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
		v := &views[i]
		card := scheduleCard{
			ScheduleView: *v, Date: formatDate(localizer.Locale(), v.DueOn), Repeat: repeatLabel(localizer.Locale(), localizer.T, v),
			Overdue: !v.Paused && v.DueOn < today, Today: today, Tomorrow: tomorrowOf(today), Back: back,
		}
		for _, d := range v.Upcoming {
			card.UpcomingDates = append(card.UpcomingDates, formatDate(localizer.Locale(), d))
		}
		if due, err := time.Parse(time.DateOnly, v.DueOn); err == nil {
			card.CalendarHref = agendaHref(calendarPath, due.Format(monthLayout), uuid.Nil)
		}
		cards = append(cards, card)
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
	productID := optionalID(r.URL.Query().Get("product"))
	options := productOptions(localizerFrom(r.Context()).Locale(), views, productID)
	cards := a.scheduleCards(r, withProduct(views, productID), backAgenda)
	data := &schedulesPageData{
		Groups: groupSchedules(cards), Count: len(cards), Filtered: productID != uuid.Nil,
		Filter:       agendaFilter{Action: schedulesPath, ProductID: optionalString(productID), Products: options},
		CalendarHref: agendaHref(calendarPath, "", productID),
	}
	if key, found := scheduleSavedMessages[r.URL.Query().Get("saved")]; found {
		data.Saved = localizerFrom(r.Context()).T(key)
	}
	a.render(w, r, http.StatusOK, &view{Template: "schedules.html", Page: pageApplications, TitleKey: "schedules.title", Data: data})
}

type scheduleFormInput struct {
	Products []productDoseInput
	Method   string
	Dosing   dosingFormInput
	Notes    string
	NextOn   string
	Species  []string
	Repeat   repeatFormInput
}

type scheduleForm struct {
	ID       string
	Input    scheduleFormInput
	View     *app.ScheduleView
	Card     *scheduleCard
	Products productRows
	Species  []speciesTrees
	Methods  []product.Method
	Repeat   repeatFields
	Today    string
	Saved    string
	Error    string
}

func (f *scheduleForm) setError(message string) { f.Error = message }

func scheduleFormInputFrom(r *http.Request) scheduleFormInput {
	return scheduleFormInput{
		Products: productDoseInputsFrom(r),
		Method:   r.PostFormValue("method"),
		Dosing:   dosingFormInputFrom(r),
		Notes:    r.PostFormValue("notes"),
		NextOn:   r.PostFormValue("next_on"),
		Species:  r.PostForm["species"],
		Repeat:   repeatFormInputFrom(r),
	}
}

func (in *scheduleFormInput) appInput() app.ScheduleInput {
	return app.ScheduleInput{
		Products: appProductInputs(in.Products), Method: in.Method, Dosing: in.Dosing.appInput(), Notes: in.Notes, NextOn: in.NextOn,
		Repeat: in.Repeat.appInput(in.NextOn),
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
	form.Products, err = a.productRows(r, form.Input.Products)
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
	form.Methods, form.Today = care.Methods, userToday(r)
	form.Repeat = newRepeatFields(localizerFrom(r.Context()).T, &form.Input.Repeat, form.Input.NextOn, "next_on")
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
	input := scheduleFormInput{
		NextOn: userToday(r), Repeat: defaultRepeatInput(presetMonthlyDay), Products: initialProducts(r), Species: q["species"], Dosing: defaultDosingInput(r),
	}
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

func scheduleFormOf(r *http.Request, v *app.ScheduleView) *scheduleForm {
	species := make([]string, 0, len(v.Species))
	for _, s := range v.Species {
		species = append(species, s.ID.String())
	}
	return &scheduleForm{ID: v.ID.String(), View: v, Input: scheduleFormInput{
		Products: productDoseInputsOf(v.Products), Method: v.Method, Notes: v.Notes, NextOn: v.DueOn, Species: species, Repeat: repeatFormOf(v),
		Dosing: dosingInputOf(r, v.Recipe),
	}}
}

func (a *server) schedulePage(w http.ResponseWriter, r *http.Request) {
	v, ok := a.findSchedule(w, r)
	if !ok {
		return
	}
	form := scheduleFormOf(r, v)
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
	form := scheduleFormOf(r, v)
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
	switch value {
	case backSchedule:
		return schedulesPath + "/" + v.ID.String()
	case backHome:
		return "/"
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
		form := scheduleFormOf(r, v)
		a.scheduleCommandError(w, r, err, form)
		return
	}
	if saved == "done" {
		_, err := a.opts.Queries.Handle(r.Context(), app.FindScheduleQuery{ID: v.ID, OwnerID: u.ID, Locale: localizerFrom(r.Context()).Locale()})
		if errors.Is(err, care.ErrScheduleNotFound) {
			saved = "finished"
		}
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
		return app.DoScheduleCmd{
			ID: id, OwnerID: ownerID, ApplicationID: uuid.New(), DoneOn: r.PostFormValue("done_on"),
			TreeIDs: chosenTrees(r.PostFormValue("trees_listed") == "true", r.PostForm["trees"]), At: time.Now(),
		}, saved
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
