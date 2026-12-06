package web

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web/i18n"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
)

const (
	plansPath = "/plans"
	backPlan  = "plan"
)

var planSavedMessages = map[string]string{
	"created":        "plans.saved.created",
	"updated":        "plans.saved.updated",
	"deleted":        "plans.saved.deleted",
	"bottle_saved":   "plans.saved.bottle_saved",
	"bottle_deleted": "plans.saved.bottle_deleted",
	"done":           "plans.saved.done",
	"paused":         "plans.saved.paused",
	"resumed":        "plans.saved.resumed",
	"postponed":      "plans.saved.postponed",
	"skipped":        "plans.saved.skipped",
	"restored":       "plans.saved.restored",
}

type planFormInput struct {
	Name     string
	PrepDay  string
	BottleMl string
}

type planWeekRow struct {
	app.PlanWeekView
	Date    string
	Range   string
	Overdue bool
}

type dayOption struct {
	Value    string
	Label    string
	Selected bool
}

type planBottleCard struct {
	app.FeedingBottleView
	Dates []string
}

type planListCard struct {
	app.FeedingPlanView
	PrepDay string
	Next    string
}

type plansPageData struct {
	Plans []planListCard
	Saved string
}

type planForm struct {
	ID       string
	Input    planFormInput
	View     *app.FeedingPlanView
	Card     *scheduleCard
	Weeks    []planWeekRow
	Bottles  []planBottleCard
	Trees    int
	PrepDays []dayOption
	PrepDay  string
	Today    string
	Saved    string
	Error    string
}

func (f *planForm) setError(message string) { f.Error = message }

type bottleFormInput struct {
	Products []productDoseInput
	Weeks    []string
	Notes    string
}

type bottleForm struct {
	PlanID   string
	ID       string
	From     string
	Plan     *app.FeedingPlanView
	Input    bottleFormInput
	Products productRows
	BottleMl string
	Months   []weekMonth
	Error    string
}

type weekMonth struct {
	Name  string
	Weeks []weekOption
}

type weekOption struct {
	Week    int
	Dates   string
	Checked bool
	Taken   string
}

func (f *bottleForm) setError(message string) { f.Error = message }

func (a *server) listPlans(r *http.Request, query *app.ListFeedingPlansQuery) ([]app.FeedingPlanView, error) {
	u, _ := currentUser(r.Context())
	query.OwnerID, query.Locale = u.ID, localizerFrom(r.Context()).Locale()
	result, err := a.opts.Queries.Handle(r.Context(), *query)
	if err != nil {
		return nil, err
	}
	views, ok := result.([]app.FeedingPlanView)
	if !ok {
		return nil, errUnexpectedResult
	}
	return views, nil
}

func (a *server) agendaViews(r *http.Request) ([]app.ScheduleView, error) {
	views, err := a.listSchedules(r, &app.ListSchedulesQuery{})
	if err != nil {
		return nil, err
	}
	plans, err := a.listPlans(r, &app.ListFeedingPlansQuery{})
	if err != nil {
		return nil, err
	}
	return withPlanAgendas(views, plans), nil
}

func withPlanAgendas(views []app.ScheduleView, plans []app.FeedingPlanView) []app.ScheduleView {
	for i := range plans {
		if plans[i].Agenda != nil {
			views = append(views, *plans[i].Agenda)
		}
	}
	slices.SortStableFunc(views, func(x, y app.ScheduleView) int {
		if x.Paused != y.Paused {
			if x.Paused {
				return 1
			}
			return -1
		}
		return strings.Compare(x.DueOn, y.DueOn)
	})
	return views
}

func (a *server) plansPage(w http.ResponseWriter, r *http.Request) {
	views, err := a.listPlans(r, &app.ListFeedingPlansQuery{})
	if err != nil {
		a.fail(w, r, "Error listing feeding plans", err)
		return
	}
	localizer := localizerFrom(r.Context())
	locale := localizer.Locale()
	data := &plansPageData{}
	for i := range views {
		card := planListCard{FeedingPlanView: views[i], PrepDay: localizer.T("date.weekday." + strconv.Itoa(views[i].PrepDay))}
		if views[i].Agenda != nil {
			card.Next = formatDate(locale, views[i].Agenda.DueOn)
		}
		data.Plans = append(data.Plans, card)
	}
	if key, found := planSavedMessages[r.URL.Query().Get("saved")]; found {
		data.Saved = localizerFrom(r.Context()).T(key)
	}
	a.render(w, r, http.StatusOK, &view{Template: "plans.html", Page: pageApplications, TitleKey: "plans.title", Data: data})
}

func planFormInputFrom(r *http.Request) planFormInput {
	return planFormInput{
		Name: r.PostFormValue("name"), PrepDay: r.PostFormValue("prep_day"), BottleMl: r.PostFormValue("bottle_ml"),
	}
}

func (in *planFormInput) appInput() app.PlanInput {
	return app.PlanInput{Name: in.Name, PrepDay: in.PrepDay, BottleMl: in.BottleMl}
}

func (a *server) newPlanForm(w http.ResponseWriter, r *http.Request) {
	input := planFormInput{
		Name: localizerFrom(r.Context()).T("plans.default_name"), PrepDay: strconv.Itoa(int(time.Monday)), BottleMl: localizerFrom(r.Context()).Num(care.DefaultBottleMl),
	}
	a.renderPlanForm(w, r, http.StatusOK, &planForm{Input: input})
}

func prepDays(r *http.Request, selected string) []dayOption {
	localizer := localizerFrom(r.Context())
	days := make([]dayOption, 0, 7)
	for _, d := range []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday, time.Saturday, time.Sunday} {
		value := strconv.Itoa(int(d))
		days = append(days, dayOption{Value: value, Label: localizer.T("date.weekday." + value), Selected: value == selected})
	}
	return days
}

func formatWeekRange(locale, from, to string) string {
	start, err := time.Parse(time.DateOnly, from)
	if err != nil {
		return from
	}
	end, err := time.Parse(time.DateOnly, to)
	if err != nil {
		return from
	}
	if locale == "en" {
		return start.Format("Jan 2") + " – " + end.Format("Jan 2")
	}
	return start.Format("02/01") + " – " + end.Format("02/01")
}

func (a *server) renderPlanForm(w http.ResponseWriter, r *http.Request, status int, form *planForm) {
	trees, err := a.listTreeViews(r)
	if err != nil {
		a.fail(w, r, "Error listing trees", err)
		return
	}
	localizer := localizerFrom(r.Context())
	locale := localizer.Locale()
	form.Today = userToday(r)
	for i := range trees {
		if trees[i].Status == tree.Active.String() {
			form.Trees++
		}
	}
	form.PrepDays = prepDays(r, form.Input.PrepDay)
	titleKey := "plans.new"
	if v := form.View; v != nil {
		titleKey = "plans.details"
		form.PrepDay = localizer.T("date.weekday." + strconv.Itoa(v.PrepDay))
		if v.Agenda != nil {
			card := a.scheduleCards(r, []app.ScheduleView{*v.Agenda}, backPlan)[0]
			form.Card = &card
		}
		dates := map[uuid.UUID][]string{}
		form.Weeks = nil
		for i := range v.Weeks {
			wk := &v.Weeks[i]
			row := planWeekRow{
				PlanWeekView: *wk, Date: formatDate(locale, wk.On), Range: formatWeekRange(locale, wk.From, wk.To),
				Overdue: wk.State == string(care.WeekPending) && wk.On < form.Today,
			}
			form.Weeks = append(form.Weeks, row)
			dates[wk.BottleID] = append(dates[wk.BottleID], row.Date)
		}
		form.Bottles = nil
		for _, b := range v.Bottles {
			form.Bottles = append(form.Bottles, planBottleCard{FeedingBottleView: b, Dates: dates[b.ID]})
		}
	}
	a.render(w, r, status, &view{Template: "plan.html", Page: pageApplications, TitleKey: titleKey, Data: form})
}

func (a *server) createPlan(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	form := &planForm{Input: planFormInputFrom(r)}
	id := uuid.New()
	cmd := app.CreateFeedingPlanCmd{ID: id, OwnerID: u.ID, Input: form.Input.appInput(), At: time.Now()}
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		a.formError(w, r, err, form, func(status int) { a.renderPlanForm(w, r, status, form) })
		return
	}
	http.Redirect(w, r, plansPath+"/"+id.String()+"?saved=created", http.StatusSeeOther)
}

func (a *server) findPlan(w http.ResponseWriter, r *http.Request) (*app.FeedingPlanView, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return nil, false
	}
	u, _ := currentUser(r.Context())
	year, _ := strconv.Atoi(r.FormValue("year"))
	query := app.FindFeedingPlanQuery{ID: id, OwnerID: u.ID, Locale: localizerFrom(r.Context()).Locale(), Year: year, At: time.Now()}
	result, err := a.opts.Queries.Handle(r.Context(), query)
	switch {
	case errors.Is(err, care.ErrPlanNotFound), errors.Is(err, care.ErrInvalidWeek):
		a.notFound(w, r)
		return nil, false
	case err != nil:
		a.fail(w, r, "Error finding feeding plan", err)
		return nil, false
	}
	v, ok := result.(app.FeedingPlanView)
	if !ok {
		a.fail(w, r, "Error finding feeding plan", errUnexpectedResult)
		return nil, false
	}
	return &v, true
}

func planFormOf(r *http.Request, v *app.FeedingPlanView) *planForm {
	return &planForm{ID: v.ID.String(), View: v, Input: planFormInput{
		Name: v.Name, PrepDay: strconv.Itoa(v.PrepDay), BottleMl: localizerFrom(r.Context()).Num(v.BottleMl),
	}}
}

func (a *server) planPage(w http.ResponseWriter, r *http.Request) {
	v, ok := a.findPlan(w, r)
	if !ok {
		return
	}
	form := planFormOf(r, v)
	if key, found := planSavedMessages[r.URL.Query().Get("saved")]; found {
		form.Saved = localizerFrom(r.Context()).T(key)
	}
	a.renderPlanForm(w, r, http.StatusOK, form)
}

func (a *server) updatePlan(w http.ResponseWriter, r *http.Request) {
	v, ok := a.findPlan(w, r)
	if !ok {
		return
	}
	u, _ := currentUser(r.Context())
	form := planFormOf(r, v)
	form.Input = planFormInputFrom(r)
	cmd := app.UpdateFeedingPlanCmd{ID: v.ID, OwnerID: u.ID, Input: form.Input.appInput(), At: time.Now()}
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		a.planCommandError(w, r, err, form)
		return
	}
	http.Redirect(w, r, plansPath+"/"+v.ID.String()+"?saved=updated", http.StatusSeeOther)
}

func (a *server) planCommandError(w http.ResponseWriter, r *http.Request, err error, form *planForm) {
	if errors.Is(err, care.ErrPlanNotFound) || errors.Is(err, care.ErrBottleNotFound) {
		a.notFound(w, r)
		return
	}
	a.formError(w, r, err, form, func(status int) { a.renderPlanForm(w, r, status, form) })
}

func (a *server) planAction(w http.ResponseWriter, r *http.Request, command func(v *app.FeedingPlanView, ownerID uuid.UUID) (cqs.Command, string)) {
	v, ok := a.findPlan(w, r)
	if !ok {
		return
	}
	u, _ := currentUser(r.Context())
	cmd, saved := command(v, u.ID)
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		a.planCommandError(w, r, err, planFormOf(r, v))
		return
	}
	if saved == "deleted" {
		http.Redirect(w, r, withSaved(plansPath, saved), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, withSaved(planBack(r, v), saved), http.StatusSeeOther)
}

func planBack(r *http.Request, v *app.FeedingPlanView) string {
	value := r.PostFormValue("back")
	switch value {
	case backAgenda:
		return schedulesPath
	case backHome:
		return "/"
	}
	if v.Agenda != nil {
		for _, ref := range v.Agenda.Trees {
			if value == backTree+ref.ID.String() {
				return "/trees/" + ref.ID.String()
			}
		}
	}
	return plansPath + "/" + v.ID.String()
}

func formWeek(r *http.Request) (year, week int) {
	value := func(name string) int {
		n, err := strconv.Atoi(r.PostFormValue(name))
		if err != nil {
			n, _ = strconv.Atoi(r.PathValue(name))
		}
		return n
	}
	year, week = value("year"), value("week")
	return year, week
}

func (a *server) deletePlan(w http.ResponseWriter, r *http.Request) {
	a.planAction(w, r, func(v *app.FeedingPlanView, ownerID uuid.UUID) (cqs.Command, string) {
		return app.DeleteFeedingPlanCmd{ID: v.ID, OwnerID: ownerID}, "deleted"
	})
}

func (a *server) doPlanWeek(w http.ResponseWriter, r *http.Request) {
	a.planAction(w, r, func(v *app.FeedingPlanView, ownerID uuid.UUID) (cqs.Command, string) {
		year, week := formWeek(r)
		return app.DoFeedingWeekCmd{
			PlanID: v.ID, OwnerID: ownerID, Year: year, Week: week, ApplicationID: uuid.New(), DoneOn: r.PostFormValue("done_on"),
			TreeIDs: chosenTrees(r.PostFormValue("trees_listed") == "true", r.PostForm["trees"]), At: time.Now(),
		}, "done"
	})
}

func (a *server) postponePlanWeek(w http.ResponseWriter, r *http.Request) {
	a.planAction(w, r, func(v *app.FeedingPlanView, ownerID uuid.UUID) (cqs.Command, string) {
		year, week := formWeek(r)
		return app.PostponeFeedingWeekCmd{PlanID: v.ID, OwnerID: ownerID, Year: year, Week: week, To: r.PostFormValue("to"), At: time.Now()}, "postponed"
	})
}

func (a *server) skipPlanWeek(w http.ResponseWriter, r *http.Request) {
	a.planAction(w, r, func(v *app.FeedingPlanView, ownerID uuid.UUID) (cqs.Command, string) {
		year, week := formWeek(r)
		return app.SkipFeedingWeekCmd{PlanID: v.ID, OwnerID: ownerID, Year: year, Week: week, Skip: true, At: time.Now()}, "skipped"
	})
}

func (a *server) restorePlanWeek(w http.ResponseWriter, r *http.Request) {
	a.planAction(w, r, func(v *app.FeedingPlanView, ownerID uuid.UUID) (cqs.Command, string) {
		year, week := formWeek(r)
		return app.SkipFeedingWeekCmd{PlanID: v.ID, OwnerID: ownerID, Year: year, Week: week, At: time.Now()}, "restored"
	})
}

func (a *server) pausePlan(w http.ResponseWriter, r *http.Request) {
	a.planAction(w, r, func(v *app.FeedingPlanView, ownerID uuid.UUID) (cqs.Command, string) {
		paused := r.PostFormValue("paused") == "true"
		saved := "resumed"
		if paused {
			saved = "paused"
		}
		return app.PauseFeedingPlanCmd{PlanID: v.ID, OwnerID: ownerID, Paused: paused, At: time.Now()}, saved
	})
}

func (a *server) deletePlanBottle(w http.ResponseWriter, r *http.Request) {
	bottleID, err := uuid.Parse(r.PathValue("bottle"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	a.planAction(w, r, func(v *app.FeedingPlanView, ownerID uuid.UUID) (cqs.Command, string) {
		return app.DeleteFeedingBottleCmd{PlanID: v.ID, BottleID: bottleID, OwnerID: ownerID, At: time.Now()}, "bottle_deleted"
	})
}

func bottleOf(v *app.FeedingPlanView, value string) (app.FeedingBottleView, bool) {
	id, err := uuid.Parse(value)
	if err != nil {
		return app.FeedingBottleView{}, false
	}
	at := slices.IndexFunc(v.Bottles, func(b app.FeedingBottleView) bool { return b.ID == id })
	if at < 0 {
		return app.FeedingBottleView{}, false
	}
	return v.Bottles[at], true
}

func bottleFormInputFrom(r *http.Request) bottleFormInput {
	return bottleFormInput{Products: productDoseInputsFrom(r), Weeks: r.PostForm["weeks"], Notes: r.PostFormValue("notes")}
}

func (a *server) newBottleForm(w http.ResponseWriter, r *http.Request) {
	v, ok := a.findPlan(w, r)
	if !ok {
		return
	}
	form := &bottleForm{PlanID: v.ID.String(), Plan: v}
	if from := r.URL.Query().Get("from"); from != "" {
		b, found := bottleOf(v, from)
		if !found {
			a.notFound(w, r)
			return
		}
		form.From, form.Input = b.ID.String(), bottleFormInput{Products: productDoseInputsOf(b.Products), Notes: b.Notes}
	}
	a.renderBottleForm(w, r, http.StatusOK, form)
}

func (a *server) bottlePage(w http.ResponseWriter, r *http.Request) {
	v, ok := a.findPlan(w, r)
	if !ok {
		return
	}
	b, found := bottleOf(v, r.PathValue("bottle"))
	if !found {
		a.notFound(w, r)
		return
	}
	form := &bottleForm{PlanID: v.ID.String(), ID: b.ID.String(), Plan: v, Input: bottleFormInput{
		Products: productDoseInputsOf(b.Products), Weeks: weekValues(b.Weeks), Notes: b.Notes,
	}}
	a.renderBottleForm(w, r, http.StatusOK, form)
}

func (a *server) renderBottleForm(w http.ResponseWriter, r *http.Request, status int, form *bottleForm) {
	var err error
	if form.Products, err = a.productRows(r, form.Input.Products); err != nil {
		a.fail(w, r, "Error listing products", err)
		return
	}
	form.Products.Hint = "plans.dose_hint"
	localizer := localizerFrom(r.Context())
	form.BottleMl, form.Months = localizer.Num(form.Plan.BottleMl), weekMonths(r, form)
	titleKey := "plans.bottle_new"
	if form.ID != "" {
		titleKey = "plans.bottle_details"
	}
	a.render(w, r, status, &view{Template: "plan_bottle.html", Page: pageApplications, TitleKey: titleKey, Data: form})
}

func (a *server) saveBottle(w http.ResponseWriter, r *http.Request) {
	v, ok := a.findPlan(w, r)
	if !ok {
		return
	}
	form := &bottleForm{PlanID: v.ID.String(), Plan: v, Input: bottleFormInputFrom(r)}
	bottleID := uuid.New()
	if value := r.PathValue("bottle"); value != "" {
		b, found := bottleOf(v, value)
		if !found {
			a.notFound(w, r)
			return
		}
		bottleID, form.ID = b.ID, b.ID.String()
	}
	u, _ := currentUser(r.Context())
	cmd := app.SaveFeedingBottleCmd{
		PlanID: v.ID, BottleID: bottleID, OwnerID: u.ID, At: time.Now(),
		Input: app.BottleInput{Products: appProductInputs(form.Input.Products), Weeks: strings.Join(form.Input.Weeks, ", "), Notes: form.Input.Notes},
	}
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		if errors.Is(err, care.ErrPlanNotFound) {
			a.notFound(w, r)
			return
		}
		a.formError(w, r, err, form, func(status int) { a.renderBottleForm(w, r, status, form) })
		return
	}
	http.Redirect(w, r, plansPath+"/"+v.ID.String()+"?saved=bottle_saved#bottles", http.StatusSeeOther)
}

func weekValues(weeks []int) []string {
	values := make([]string, 0, len(weeks))
	for _, w := range weeks {
		values = append(values, strconv.Itoa(w))
	}
	return values
}

func weekMonths(r *http.Request, form *bottleForm) []weekMonth {
	localizer := localizerFrom(r.Context())
	taken := map[int]string{}
	for _, b := range form.Plan.Bottles {
		if b.ID.String() != form.ID {
			for _, w := range b.Weeks {
				taken[w] = b.Products.Names()
			}
		}
	}
	weeks := app.YearWeeks(form.Plan.Year)
	if len(weeks) < care.MaxPlanWeeks {
		weeks = append(weeks, app.CalendarWeekView{Week: care.MaxPlanWeeks, Month: int(time.December)})
	}
	var months []weekMonth
	for _, w := range weeks {
		if len(months) == 0 || months[len(months)-1].Name != monthName(localizer, w.Month, form.Plan.Year) {
			months = append(months, weekMonth{Name: monthName(localizer, w.Month, form.Plan.Year)})
		}
		option := weekOption{Week: w.Week, Checked: slices.Contains(form.Input.Weeks, strconv.Itoa(w.Week)), Taken: taken[w.Week]}
		option.Dates = localizer.T("plans.week53_only")
		if w.From != "" {
			option.Dates = formatWeekRange(localizer.Locale(), w.From, w.To)
		}
		months[len(months)-1].Weeks = append(months[len(months)-1].Weeks, option)
	}
	return months
}

func monthName(localizer i18n.Localizer, month, year int) string {
	return localizer.T(fmt.Sprintf("month.%02d", month), strconv.Itoa(year))
}
