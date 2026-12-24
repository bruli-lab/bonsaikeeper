package web

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
)

const (
	backAgenda        = "agenda"
	backCase          = "case"
	backHome          = "home"
	backSchedule      = "schedule"
	backTree          = "tree:"
	schedulesPath     = "/schedules"
	treeScheduleLimit = 3
	savedSkipped      = "skipped"
	savedSkippedLast  = "skipped_last"
)

var scheduleSavedMessages = map[string]string{
	"created":        "schedules.saved.created",
	"updated":        "schedules.saved.updated",
	"deleted":        "schedules.saved.deleted",
	"done":           "schedules.saved.done",
	"finished":       "schedules.saved.finished",
	"repeats":        "schedules.saved.repeats",
	"postponed":      "schedules.saved.postponed",
	"paused":         "schedules.saved.paused",
	"resumed":        "schedules.saved.resumed",
	savedSkipped:     "schedules.saved.skipped",
	savedSkippedLast: "schedules.saved.skipped_last",
}

type scheduleCard struct {
	app.ScheduleView
	Href          string
	Date          string
	Repeat        string
	Overdue       bool
	DueToday      bool
	Today         string
	Tomorrow      string
	Back          string
	UpcomingDates []string
	CalendarHref  string
	CaseHref      string
	Asked         askedTrees
}

type askedTrees []string

func (a askedTrees) Ticked(id uuid.UUID) bool {
	return len(a) == 0 || slices.Contains(a, id.String())
}

type scheduleGroup struct {
	Key       string
	Schedules []scheduleCard
	Works     []workCard
	Memos     []memoCard
}

func (g *scheduleGroup) Count() int { return len(g.Schedules) + len(g.Works) + len(g.Memos) }

const (
	agendaTabApplications = "applications"
	agendaTabWorks        = "works"
	agendaWorksPath       = schedulesPath + "?show=" + agendaTabWorks
)

type schedulesPageData struct {
	Groups       []scheduleGroup
	WorkGroups   []scheduleGroup
	MemoGroups   []scheduleGroup
	DoneMemos    []doneMemoCard
	MoreDone     bool
	AllDone      bool
	Applications int
	Works        int
	Memos        int
	Tabs         bool
	DefaultTab   string
	Count        int
	Saved        string
	Filter       agendaFilter
	CalendarHref string
	Filtered     bool
	MonthRules   ruleOffer
}

func agendaSavedMessage(r *http.Request) string {
	saved := r.URL.Query().Get("saved")
	key, found := scheduleSavedMessages[saved]
	if !found {
		key, found = workSavedMessages[saved]
	}
	if !found {
		key, found = memoSavedMessages[saved]
	}
	if !found {
		return ""
	}
	return localizerFrom(r.Context()).T(key)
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
			ScheduleView: *v, Href: schedulesPath + "/" + v.ID.String(), Date: formatDate(localizer.Locale(), v.DueOn),
			Overdue: !v.Paused && v.DueOn < today, DueToday: !v.Paused && v.DueOn == today, Today: today, Tomorrow: tomorrowOf(today), Back: back,
		}
		if v.Plan != nil {
			card.Href, card.Repeat = plansPath+"/"+v.Plan.ID.String(), localizer.T("plans.card_repeat", v.Plan.Name, v.Plan.Week)
		} else {
			card.Repeat = repeatLabel(localizer.Locale(), localizer.T, scheduleRepeat(v))
		}
		for _, d := range v.Upcoming {
			card.UpcomingDates = append(card.UpcomingDates, formatDate(localizer.Locale(), d))
		}
		if due, err := time.Parse(time.DateOnly, v.DueOn); err == nil {
			card.CalendarHref = agendaHref(calendarPath, due.Format(monthLayout), uuid.Nil)
		}
		if v.CaseID != uuid.Nil {
			card.CaseHref = casePath(v.CaseID)
		}
		cards = append(cards, card)
	}
	return cards
}

func groupSchedules(cards []scheduleCard, works []workCard, memos ...memoCard) []scheduleGroup {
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
	for i := range works {
		index := 2
		switch {
		case works[i].Overdue:
			index = 0
		case works[i].On == works[i].Today:
			index = 1
		}
		groups[index].Works = append(groups[index].Works, works[i])
	}
	for i := range memos {
		index := 2
		switch {
		case memos[i].Overdue:
			index = 0
		case memos[i].DueToday:
			index = 1
		}
		groups[index].Memos = append(groups[index].Memos, memos[i])
	}
	out := groups[:0]
	for i := range groups {
		if groups[i].Count() > 0 {
			out = append(out, groups[i])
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
	views, err := a.agendaViews(r)
	if err != nil {
		a.fail(w, r, "Error listing schedules", err)
		return
	}
	productID := optionalID(r.URL.Query().Get("product"))
	options := productOptions(localizerFrom(r.Context()).Locale(), views, productID)
	cards := a.scheduleCards(r, withProduct(views, productID), backAgenda)
	data := &schedulesPageData{
		Groups: groupSchedules(cards, nil), Applications: len(cards), Filtered: productID != uuid.Nil,
		Filter:       agendaFilter{Action: schedulesPath, ProductID: optionalString(productID), Products: options},
		CalendarHref: agendaHref(calendarPath, "", productID),
	}
	if !data.Filtered {
		if err := a.agendaTasks(r, data); err != nil {
			a.fail(w, r, "Error listing the agenda", err)
			return
		}
		if data.MonthRules, err = a.monthRules(r); err != nil {
			a.fail(w, r, "Error listing the rules of the month", err)
			return
		}
	}
	data.Count = data.Applications + data.Works + data.Memos
	data.Tabs = !data.Filtered && (data.Count > 0 || len(data.DoneMemos) > 0)
	data.DefaultTab = agendaTab(r.URL.Query().Get("show"), data)
	data.Saved = agendaSavedMessage(r)
	a.render(w, r, http.StatusOK, &view{Template: "schedules.html", Page: pageApplications, TitleKey: "schedules.title", Data: data})
}

func (a *server) agendaTasks(r *http.Request, data *schedulesPageData) error {
	planned, err := a.listPlannedWorks(r, uuid.Nil)
	if err != nil {
		return err
	}
	works := a.workCards(r, planned, backAgenda)
	data.WorkGroups, data.Works = groupSchedules(nil, works), len(works)
	memos, err := a.listMemos(r, uuid.Nil, uuid.Nil)
	if err != nil {
		return err
	}
	data.MemoGroups, data.Memos = groupSchedules(nil, nil, a.memoCards(r, memos, backAgenda)...), len(memos)
	limit := doneMemosLimit
	if data.AllDone = r.URL.Query().Get("done") == "all"; data.AllDone {
		limit = 0
	}
	done, err := a.listDoneMemos(r, uuid.Nil, limit)
	if err != nil {
		return err
	}
	data.DoneMemos, data.MoreDone = a.doneMemoCards(r, done.Items, backAgenda), done.More
	return nil
}

func agendaTab(show string, data *schedulesPageData) string {
	switch {
	case show == agendaTabWorks || show == agendaTabMemos:
		return show
	case data.Applications > 0:
		return agendaTabApplications
	case data.Works > 0:
		return agendaTabWorks
	case data.Memos > 0 || len(data.DoneMemos) > 0:
		return agendaTabMemos
	}
	return agendaTabApplications
}

type scheduleFormInput struct {
	Products []productDoseInput
	Method   string
	Dosing   dosingFormInput
	Notes    string
	NextOn   string
	Species  []string
	Trees    []string
	CaseID   string
	Repeat   repeatFormInput
}

type scheduleForm struct {
	ID        string
	Input     scheduleFormInput
	View      *app.ScheduleView
	Card      *scheduleCard
	Case      *app.CaseView
	CaseTrees []caseTreeOption
	Products  productRows
	Species   []speciesTrees
	Methods   []product.Method
	Repeat    repeatFields
	Today     string
	Saved     string
	Error     string
	Reused    bool
	Rule      *app.RuleView
	Clashes   []app.ClashView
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
		Trees:    r.PostForm[treesField],
		CaseID:   r.PostFormValue("case"),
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
	if !a.scheduleTargets(w, r, form) {
		return
	}
	if form.View != nil {
		card := a.scheduleCards(r, []app.ScheduleView{*form.View}, backSchedule)[0]
		card.Asked = r.URL.Query()["tree"]
		form.Card = &card
		if form.View.CaseID != uuid.Nil {
			advice, err := a.caseAdvice(r, form.View.CaseID)
			if err != nil {
				a.fail(w, r, "Error finding the case advice", err)
				return
			}
			form.Clashes = clashesByStep(advice.Clashes)[form.View.ID]
		}
	}
	form.Methods, form.Today = care.Methods, userToday(r)
	form.Repeat = newRepeatFields(localizerFrom(r.Context()).T, &form.Input.Repeat, form.Input.NextOn, "next_on")
	titleKey := "schedules.new"
	if form.Case != nil {
		titleKey = "schedules.new_step"
	}
	if form.ID != "" {
		titleKey = "schedules.details"
	}
	a.render(w, r, status, &view{Template: "schedule_form.html", Page: pageApplications, TitleKey: titleKey, Data: form})
}

func (a *server) scheduleTargets(w http.ResponseWriter, r *http.Request, form *scheduleForm) bool {
	if form.Input.CaseID == "" {
		trees, err := a.listTreeViews(r)
		if err != nil {
			a.fail(w, r, "Error listing trees", err)
			return false
		}
		form.Species = activeSpecies(localizerFrom(r.Context()).Locale(), trees, form.Input.Species)
		if form.View != nil {
			form.Species = withScheduledSpecies(form.Species, form.View.Species, form.Input.Species)
		}
		return true
	}
	if form.Case == nil {
		c, ok := a.stepCase(w, r, form.Input.CaseID)
		if !ok {
			return false
		}
		form.Case = &c
	}
	form.CaseTrees = stepTrees(form.Case, form.Input.Trees)
	return true
}

func (a *server) stepCase(w http.ResponseWriter, r *http.Request, value string) (app.CaseView, bool) {
	id, err := uuid.Parse(value)
	if err != nil {
		a.notFound(w, r)
		return app.CaseView{}, false
	}
	c, ok := a.findCaseByID(w, r, id)
	if ok && !c.Open {
		http.Redirect(w, r, casePath(c.ID), http.StatusSeeOther)
		return app.CaseView{}, false
	}
	return c, ok
}

func stepTrees(c *app.CaseView, checked []string) []caseTreeOption {
	options := make([]caseTreeOption, 0, len(c.Trees))
	for _, t := range c.Trees {
		if t.Active {
			options = append(options, caseTreeOption{ID: t.ID, Name: t.Name, Checked: containsString(checked, t.ID.String())})
		}
	}
	return options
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
	form := &scheduleForm{Input: input}
	if value := q.Get("case"); value != "" {
		c, ok := a.stepCase(w, r, value)
		if !ok {
			return
		}
		form.Case, form.Input.CaseID = &c, c.ID.String()
		form.Input.Repeat = defaultRepeatInput(presetWeekly)
		for _, t := range c.Trees {
			if t.Active {
				form.Input.Trees = append(form.Input.Trees, t.ID.String())
			}
		}
		if value := q.Get("from"); value != "" && !a.reuseTreatment(w, r, form, value) {
			return
		}
		if value := q.Get("rule"); value != "" && !a.stepFromRule(w, r, form, value) {
			return
		}
	}
	a.renderScheduleForm(w, r, http.StatusOK, form)
}

func (a *server) stepFromRule(w http.ResponseWriter, r *http.Request, form *scheduleForm, value string) bool {
	v, ok := a.findRule(w, r, value)
	if !ok {
		return false
	}
	form.Rule = v
	form.Input.Products, form.Input.Method, form.Input.Notes = productDoseInputsOf(v.Products), v.Method, v.Notes
	form.Input.Repeat = defaultRepeatInput(presetOnce)
	if r.URL.Query().Get("saved") == "opened" {
		form.Saved = localizerFrom(r.Context()).T("health.saved.opened")
	}
	return true
}

func (a *server) reuseTreatment(w http.ResponseWriter, r *http.Request, form *scheduleForm, value string) bool {
	id, err := uuid.Parse(value)
	if err != nil {
		a.notFound(w, r)
		return false
	}
	u, _ := currentUser(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.FindApplicationQuery{ID: id, OwnerID: u.ID, Locale: localizerFrom(r.Context()).Locale()})
	switch {
	case errors.Is(err, care.ErrNotFound):
		a.notFound(w, r)
		return false
	case err != nil:
		a.fail(w, r, "Error finding application", err)
		return false
	}
	v, ok := result.(app.ApplicationView)
	if !ok {
		a.fail(w, r, "Error finding application", errUnexpectedResult)
		return false
	}
	q := r.URL.Query()
	form.Reused = true
	form.Input.Products, form.Input.Method, form.Input.Dosing = productDoseInputsOf(v.Products), v.Method, dosingInputOf(r, v.Recipe)
	form.Input.Repeat = reusedRepeat(parseEvery(q.Get("times")), parseEvery(q.Get("every")))
	return true
}

func reusedRepeat(times, every int) repeatFormInput {
	if times < 2 || every < 1 {
		return defaultRepeatInput(presetOnce)
	}
	in := defaultRepeatInput(presetCustom)
	in.Unit, in.Every, in.Ends, in.Count = care.Days.String(), strconv.Itoa(every), endsAfter, strconv.Itoa(times)
	return in
}

func (a *server) createSchedule(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	form := &scheduleForm{Input: scheduleFormInputFrom(r)}
	caseID := optionalID(form.Input.CaseID)
	if form.Input.CaseID != "" && caseID == uuid.Nil {
		a.notFound(w, r)
		return
	}
	cmd := app.CreateScheduleCmd{
		ID: uuid.New(), OwnerID: u.ID, Input: form.Input.appInput(), SpeciesIDs: form.Input.speciesIDs(), CaseID: caseID, TreeIDs: formIDs(form.Input.Trees), At: time.Now(),
	}
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		a.scheduleCommandError(w, r, err, form)
		return
	}
	if caseID != uuid.Nil {
		http.Redirect(w, r, casePath(caseID)+"?saved=step#treatment", http.StatusSeeOther)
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
	form := &scheduleForm{ID: v.ID.String(), View: v, Input: scheduleFormInput{
		Products: productDoseInputsOf(v.Products), Method: v.Method, Notes: v.Notes, NextOn: v.DueOn, Species: species, Repeat: repeatFormOf(scheduleRepeat(v)),
		Dosing: dosingInputOf(r, v.Recipe),
	}}
	if v.CaseID != uuid.Nil {
		form.Input.CaseID = v.CaseID.String()
		for _, t := range v.Trees {
			form.Input.Trees = append(form.Input.Trees, t.ID.String())
		}
	}
	return form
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
	caseID := form.Input.CaseID
	form.Input = scheduleFormInputFrom(r)
	form.Input.CaseID = caseID
	cmd := app.UpdateScheduleCmd{
		ID: v.ID, OwnerID: u.ID, Input: form.Input.appInput(), SpeciesIDs: form.Input.speciesIDs(), TreeIDs: formIDs(form.Input.Trees), At: time.Now(),
	}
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
	case backAlerts:
		return alertsPath
	case backCase:
		if v.CaseID != uuid.Nil {
			return casePath(v.CaseID) + "#treatment"
		}
	}
	for _, ref := range v.Trees {
		if value == backTree+ref.ID.String() {
			return "/trees/" + ref.ID.String()
		}
	}
	return schedulesPath
}

func withSaved(path, saved string) string {
	path, fragment, found := strings.Cut(path, "#")
	if found {
		fragment = "#" + fragment
	}
	separator := "?"
	if strings.Contains(path, "?") {
		separator = "&"
	}
	return path + separator + "saved=" + saved + fragment
}

func (a *server) scheduleAction(w http.ResponseWriter, r *http.Request, command func(id, ownerID uuid.UUID) (cqs.Command, string)) {
	v, ok := a.findSchedule(w, r)
	if !ok {
		return
	}
	u, _ := currentUser(r.Context())
	cmd, saved := command(v.ID, u.ID)
	_, err := a.opts.Commands.Handle(r.Context(), cmd)
	if errors.Is(err, care.ErrReminderOutdated) {
		http.Redirect(w, r, backTarget(r, v), http.StatusSeeOther)
		return
	}
	if err != nil {
		form := scheduleFormOf(r, v)
		a.scheduleCommandError(w, r, err, form)
		return
	}
	if saved == "done" || saved == savedSkipped {
		_, err := a.opts.Queries.Handle(r.Context(), app.FindScheduleQuery{ID: v.ID, OwnerID: u.ID, Locale: localizerFrom(r.Context()).Locale()})
		if errors.Is(err, care.ErrScheduleNotFound) {
			saved = map[string]string{"done": "finished", savedSkipped: savedSkippedLast}[saved]
		}
	}
	back := backTarget(r, v)
	if saved == "finished" || saved == "deleted" {
		back = schedulesPath
		if v.CaseID != uuid.Nil {
			back, saved = casePath(v.CaseID)+"#treatment", "step_"+saved
		}
	}
	if saved == savedSkippedLast {
		back = schedulesPath
		if v.CaseID != uuid.Nil {
			back = casePath(v.CaseID) + "#treatment"
		}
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

func (a *server) skipSchedule(w http.ResponseWriter, r *http.Request) {
	a.scheduleAction(w, r, func(id, ownerID uuid.UUID) (cqs.Command, string) {
		return app.SkipScheduleCmd{ID: id, OwnerID: ownerID, ExpectedDueOn: r.PostFormValue("due"), At: time.Now()}, savedSkipped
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
	switch {
	case errors.Is(err, care.ErrScheduleNotFound), errors.Is(err, health.ErrCaseNotFound):
		a.notFound(w, r)
		return
	case errors.Is(err, health.ErrCaseClosed) && form.Input.CaseID != "":
		http.Redirect(w, r, healthPath+"/"+form.Input.CaseID, http.StatusSeeOther)
		return
	}
	a.formError(w, r, err, form, func(status int) { a.renderScheduleForm(w, r, status, form) })
}

func (a *server) treeSchedules(r *http.Request, t *app.TreeView) ([]scheduleCard, error) {
	if t.Status != tree.Active.String() {
		return nil, nil
	}
	views, err := a.listSchedules(r, &app.ListSchedulesQuery{SpeciesID: t.SpeciesID, TreeID: t.ID})
	if err != nil {
		return nil, err
	}
	plans, err := a.listPlans(r, &app.ListFeedingPlansQuery{})
	if err != nil {
		return nil, err
	}
	views = withPlanAgendas(views, plans)
	active := views[:0]
	for i := range views {
		if !views[i].Paused {
			active = append(active, views[i])
		}
	}
	cards := a.scheduleCards(r, active, backTree+t.ID.String())
	return cards[:min(len(cards), treeScheduleLimit)], nil
}
