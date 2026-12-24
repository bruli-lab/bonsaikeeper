package web

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/google/uuid"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

const (
	pageApplications = "applications"
	applicationsPath = "/applications"
	treeHistoryLimit = 10
)

var applicationSavedMessages = map[string]string{
	"logged":         "applications.saved.logged",
	"logged_skipped": "applications.saved.logged_skipped",
	"updated":        "applications.saved.updated",
	"deleted":        "applications.saved.deleted",
}

type applicationCard struct {
	app.ApplicationView
	Date     string
	CaseHref string
}

type historyEntry struct {
	On          string
	Application *applicationCard
	Work        *workCard
}

type historyMonth struct {
	Key     string
	Label   string
	Entries []historyEntry
}

type applicationFilters struct {
	From      string
	To        string
	What      string
	Type      string
	ProductID string
	TreeID    string
	Active    bool
}

type applicationsPageData struct {
	Months   []historyMonth
	Count    int
	Filters  applicationFilters
	Kinds    []work.Kind
	Types    []product.Type
	Products []app.ProductView
	Trees    []app.TreeView
	Today    string
	Saved    string
}

const (
	whatApplications = "applications"
	whatWorks        = "works"
)

func applicationCards(locale string, views []app.ApplicationView) []applicationCard {
	cards := make([]applicationCard, 0, len(views))
	for i := range views {
		card := applicationCard{ApplicationView: views[i], Date: formatDate(locale, views[i].AppliedOn)}
		if views[i].CaseID != uuid.Nil {
			card.CaseHref = casePath(views[i].CaseID)
		}
		cards = append(cards, card)
	}
	return cards
}

func mergeHistory(applications []applicationCard, works []workCard) []historyEntry {
	entries := make([]historyEntry, 0, len(applications)+len(works))
	i, j := 0, 0
	for i < len(applications) || j < len(works) {
		if j >= len(works) || (i < len(applications) && applications[i].AppliedOn >= works[j].On) {
			entries = append(entries, historyEntry{On: applications[i].AppliedOn, Application: &applications[i]})
			i++
			continue
		}
		entries = append(entries, historyEntry{On: works[j].On, Work: &works[j]})
		j++
	}
	return entries
}

func groupHistory(localize func(key string, args ...any) string, entries []historyEntry) []historyMonth {
	var months []historyMonth
	for i := range entries {
		key := entries[i].On[:7]
		if len(months) == 0 || months[len(months)-1].Key != key {
			year, month, _ := strings.Cut(key, "-")
			months = append(months, historyMonth{Key: key, Label: localize("month."+month, year)})
		}
		last := &months[len(months)-1]
		last.Entries = append(last.Entries, entries[i])
	}
	return months
}

func historyFilters(q url.Values) applicationFilters {
	filters := applicationFilters{
		From: validDate(q.Get("from")), To: validDate(q.Get("to")), What: q.Get("what"), Type: q.Get("type"),
		ProductID: idOrEmpty(optionalID(q.Get("product"))), TreeID: idOrEmpty(optionalID(q.Get("tree"))),
	}
	if _, err := product.ParseType(filters.Type); err != nil {
		filters.Type = ""
	}
	if _, err := work.ParseKind(filters.What); err != nil && filters.What != whatApplications && filters.What != whatWorks {
		filters.What = ""
	}
	filters.Active = filters.From != "" || filters.To != "" || filters.What != "" || filters.Type != "" || filters.ProductID != "" || filters.TreeID != ""
	return filters
}

func (f *applicationFilters) wantsApplications() bool {
	return f.What == "" || f.What == whatApplications
}

func (f *applicationFilters) wantsWorks() bool {
	return f.What != whatApplications && f.Type == "" && f.ProductID == ""
}

func (f *applicationFilters) keepsWork(v *app.WorkView) bool {
	return (f.From == "" || v.On >= f.From) && (f.To == "" || v.On <= f.To)
}

func (a *server) historyApplications(r *http.Request, filters *applicationFilters) ([]applicationCard, error) {
	if !filters.wantsApplications() {
		return nil, nil
	}
	views, err := a.listApplications(r, &app.ListApplicationsQuery{
		From: filters.From, To: filters.To, Type: filters.Type, ProductID: optionalID(filters.ProductID), TreeID: optionalID(filters.TreeID),
	})
	if err != nil {
		return nil, err
	}
	return applicationCards(localizerFrom(r.Context()).Locale(), views), nil
}

func (a *server) historyWorks(r *http.Request, filters *applicationFilters) ([]workCard, error) {
	if !filters.wantsWorks() {
		return nil, nil
	}
	kind := ""
	if filters.What != whatWorks {
		kind = filters.What
	}
	u, _ := currentUser(r.Context())
	views, err := a.listWorks(r, app.ListWorksQuery{OwnerID: u.ID, TreeID: optionalID(filters.TreeID), Kind: kind})
	if err != nil {
		return nil, err
	}
	kept := make([]app.WorkView, 0, len(views))
	for i := range views {
		if filters.keepsWork(&views[i]) {
			kept = append(kept, views[i])
		}
	}
	return a.workCards(r, kept, ""), nil
}

func optionalID(value string) uuid.UUID {
	id, err := uuid.Parse(value)
	if err != nil {
		return uuid.Nil
	}
	return id
}

func (a *server) listApplications(r *http.Request, query *app.ListApplicationsQuery) ([]app.ApplicationView, error) {
	u, _ := currentUser(r.Context())
	query.OwnerID, query.Locale = u.ID, localizerFrom(r.Context()).Locale()
	result, err := a.opts.Queries.Handle(r.Context(), *query)
	if err != nil {
		return nil, err
	}
	views, ok := result.([]app.ApplicationView)
	if !ok {
		return nil, errUnexpectedResult
	}
	return views, nil
}

func (a *server) listProductViews(r *http.Request) ([]app.ProductView, error) {
	u, _ := currentUser(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.ListProductsQuery{UserID: u.ID, Locale: localizerFrom(r.Context()).Locale()})
	if err != nil {
		return nil, err
	}
	views, ok := result.([]app.ProductView)
	if !ok {
		return nil, errUnexpectedResult
	}
	return views, nil
}

func (a *server) listTreeViews(r *http.Request) ([]app.TreeView, error) {
	return a.listTrees(r, false)
}

func (a *server) applicationsPage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filters := historyFilters(q)
	applications, err := a.historyApplications(r, &filters)
	if err != nil {
		a.fail(w, r, "Error listing applications", err)
		return
	}
	works, err := a.historyWorks(r, &filters)
	if err != nil {
		a.fail(w, r, "Error listing works", err)
		return
	}
	products, err := a.listProductViews(r)
	if err != nil {
		a.fail(w, r, "Error listing products", err)
		return
	}
	trees, err := a.listTreeViews(r)
	if err != nil {
		a.fail(w, r, "Error listing trees", err)
		return
	}
	localizer := localizerFrom(r.Context())
	entries := mergeHistory(applications, works)
	data := &applicationsPageData{
		Months: groupHistory(localizer.T, entries), Count: len(entries), Filters: filters,
		Kinds: work.Kinds, Types: product.Types, Products: products, Trees: trees, Today: userToday(r),
	}
	data.Saved = savedMessage(r, applicationSavedMessages)
	if data.Saved == "" {
		data.Saved = savedMessage(r, workSavedMessages)
	}
	a.render(w, r, http.StatusOK, &view{Template: "applications.html", Page: pageApplications, TitleKey: "applications.tab", Data: data})
}

func validDate(value string) string {
	if _, err := time.Parse(time.DateOnly, value); err != nil {
		return ""
	}
	return value
}

type productChoice struct {
	ID       string
	Name     string
	Dose     string
	Methods  string
	Selected bool
}

type speciesTrees struct {
	ID       string
	Name     string
	Trees    string
	Count    int
	Selected bool
}

type productDoseInput struct {
	ProductID string
	Dose      string
}

type productRow struct {
	Index  int
	Dose   string
	Mine   []productChoice
	Others []productChoice
	Empty  bool
}

type productRows struct {
	Rows []productRow
	Max  int
	Hint string
}

func productDoseInputsFrom(r *http.Request) []productDoseInput {
	if err := r.ParseForm(); err != nil {
		return nil
	}
	ids, doses := r.PostForm["product"], r.PostForm["dose"]
	inputs := make([]productDoseInput, 0, len(ids))
	for i := range max(len(ids), len(doses)) {
		var in productDoseInput
		if i < len(ids) {
			in.ProductID = strings.TrimSpace(ids[i])
		}
		if i < len(doses) {
			in.Dose = doses[i]
		}
		if in.ProductID == "" && strings.TrimSpace(in.Dose) == "" {
			continue
		}
		inputs = append(inputs, in)
	}
	return inputs
}

func appProductInputs(inputs []productDoseInput) []app.ProductDoseInput {
	out := make([]app.ProductDoseInput, 0, len(inputs))
	for _, in := range inputs {
		out = append(out, app.ProductDoseInput{ProductID: optionalID(in.ProductID), Dose: in.Dose})
	}
	return out
}

func productDoseInputsOf(views []app.ProductDoseView) []productDoseInput {
	out := make([]productDoseInput, 0, len(views))
	for _, v := range views {
		out = append(out, productDoseInput{ProductID: v.ID.String(), Dose: v.Dose})
	}
	return out
}

func initialProducts(r *http.Request) []productDoseInput {
	if id := optionalID(r.URL.Query().Get("product")); id != uuid.Nil {
		return []productDoseInput{{ProductID: id.String()}}
	}
	return nil
}

type dosingFormInput struct {
	WaterLitres string
	MixMl       string
	BottleMl    string
}

func dosingFormInputFrom(r *http.Request) dosingFormInput {
	return dosingFormInput{WaterLitres: r.PostFormValue("water_litres"), MixMl: r.PostFormValue("mix_ml"), BottleMl: r.PostFormValue("bottle_ml")}
}

func defaultDosingInput(r *http.Request) dosingFormInput {
	u, _ := currentUser(r.Context())
	l := localizerFrom(r.Context())
	return dosingFormInput{WaterLitres: l.Num(u.DosingWater), MixMl: l.Num(u.DosingMix), BottleMl: l.Num(care.DefaultBottleMl)}
}

func dosingInputOf(r *http.Request, recipe *app.RecipeView) dosingFormInput {
	in := defaultDosingInput(r)
	if recipe == nil {
		return in
	}
	l := localizerFrom(r.Context())
	if recipe.BottleMl > 0 {
		in.BottleMl = l.Num(recipe.BottleMl)
		return in
	}
	in.WaterLitres, in.MixMl = l.Num(recipe.WaterLitres), l.Num(recipe.MixMl)
	return in
}

func (in dosingFormInput) appInput() app.DosingInput {
	return app.DosingInput{WaterLitres: in.WaterLitres, MixMl: in.MixMl, BottleMl: in.BottleMl}
}

type applicationFormInput struct {
	Products  []productDoseInput
	AppliedOn string
	Method    string
	Dosing    dosingFormInput
	Notes     string
	Species   []string
	Repeat    repeatFormInput
	Trees     []string
	Listed    bool
	RuleID    string
	Skip      []string
}

type applicationForm struct {
	ID       string
	Input    applicationFormInput
	View     *app.ApplicationView
	Trees    []treeChoice
	Products productRows
	Species  []speciesTrees
	Rule     *app.RuleView
	Groups   []caseTreeGroup
	Advice   app.ApplicationAdviceView
	Replaced []replacedSchedule
	Posted   bool
	Methods  []product.Method
	Repeat   repeatFields
	Today    string
	Saved    string
	Error    string
}

func (f *applicationForm) setError(message string) { f.Error = message }

func applicationFormInputFrom(r *http.Request) applicationFormInput {
	return applicationFormInput{
		Products:  productDoseInputsFrom(r),
		AppliedOn: r.PostFormValue("applied_on"),
		Method:    r.PostFormValue("method"),
		Dosing:    dosingFormInputFrom(r),
		Notes:     r.PostFormValue("notes"),
		Species:   r.PostForm["species"],
		Repeat:    repeatFormInputFrom(r),
		Trees:     r.PostForm["trees"],
		Listed:    r.PostFormValue("trees_listed") == "true",
		RuleID:    r.PostFormValue("rule"),
		Skip:      r.PostForm["skip"],
	}
}

type treeChoice struct {
	ID      string
	Name    string
	Checked bool
}

func treeChoices(trees []app.NamedRef, checked []string) []treeChoice {
	out := make([]treeChoice, 0, len(trees))
	for _, t := range trees {
		out = append(out, treeChoice{ID: t.ID.String(), Name: t.Name, Checked: slices.Contains(checked, t.ID.String())})
	}
	return out
}

func treeIDsOf(trees []app.NamedRef) []string {
	out := make([]string, 0, len(trees))
	for _, t := range trees {
		out = append(out, t.ID.String())
	}
	return out
}

func chosenTrees(listed bool, values []string) []uuid.UUID {
	if !listed {
		return nil
	}
	out := make([]uuid.UUID, 0, len(values))
	for _, value := range values {
		if id, err := uuid.Parse(value); err == nil {
			out = append(out, id)
		}
	}
	return out
}

func (in *applicationFormInput) appInput() app.ApplicationInput {
	return app.ApplicationInput{
		Products: appProductInputs(in.Products), AppliedOn: in.AppliedOn, Method: in.Method, Dosing: in.Dosing.appInput(), Notes: in.Notes,
	}
}

func (in *applicationFormInput) speciesIDs() []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(in.Species))
	for _, value := range in.Species {
		if id := optionalID(value); id != uuid.Nil {
			ids = append(ids, id)
		}
	}
	return ids
}

func (a *server) renderApplicationForm(w http.ResponseWriter, r *http.Request, status int, form *applicationForm) {
	var err error
	form.Products, err = a.productRows(r, form.Input.Products)
	if err != nil {
		a.fail(w, r, "Error listing products", err)
		return
	}
	if form.View != nil {
		form.Trees = treeChoices(form.View.Trees, form.Input.Trees)
	}
	if form.Rule != nil {
		if err := a.ruleApplicationTrees(r, form); err != nil {
			a.fail(w, r, "Error preparing the application of a rule", err)
			return
		}
	} else if form.ID == "" {
		trees, err := a.listTreeViews(r)
		if err != nil {
			a.fail(w, r, "Error listing trees", err)
			return
		}
		form.Species = activeSpecies(localizerFrom(r.Context()).Locale(), trees, form.Input.Species)
	}
	form.Methods, form.Today = care.Methods, userToday(r)
	form.Repeat = newRepeatFields(localizerFrom(r.Context()).T, &form.Input.Repeat, form.Input.AppliedOn, "")
	titleKey := "applications.new"
	if form.ID != "" {
		titleKey = "applications.details"
	}
	a.render(w, r, status, &view{Template: "application_form.html", Page: pageApplications, TitleKey: titleKey, Data: form})
}

func (a *server) productRows(r *http.Request, inputs []productDoseInput) (productRows, error) {
	products, err := a.listProductViews(r)
	if err != nil {
		return productRows{}, err
	}
	if len(inputs) == 0 {
		inputs = []productDoseInput{{}}
	}
	rows := productRows{Rows: make([]productRow, 0, len(inputs)), Max: care.MaxProducts}
	for i, in := range inputs {
		row := productRow{Index: i, Dose: in.Dose, Empty: in.ProductID == ""}
		for j := range products {
			choice := productChoice{
				ID: products[j].ID.String(), Name: productLabel(&products[j]), Dose: products[j].Dose, Methods: strings.Join(products[j].Methods, " "),
				Selected: products[j].ID.String() == in.ProductID,
			}
			if products[j].Mine || choice.Selected {
				row.Mine = append(row.Mine, choice)
				continue
			}
			row.Others = append(row.Others, choice)
		}
		rows.Rows = append(rows.Rows, row)
	}
	return rows, nil
}

func productLabel(p *app.ProductView) string {
	if p.Brand == "" {
		return p.Name
	}
	return p.Name + " (" + p.Brand + ")"
}

func activeSpecies(locale string, trees []app.TreeView, selected []string) []speciesTrees {
	byID := map[uuid.UUID]*speciesTrees{}
	names := map[uuid.UUID][]string{}
	var order []uuid.UUID
	for i := range trees {
		if trees[i].Status != tree.Active.String() {
			continue
		}
		if _, ok := byID[trees[i].SpeciesID]; !ok {
			id := trees[i].SpeciesID.String()
			byID[trees[i].SpeciesID] = &speciesTrees{ID: id, Name: trees[i].Species, Selected: slices.Contains(selected, id)}
			order = append(order, trees[i].SpeciesID)
		}
		byID[trees[i].SpeciesID].Count++
		names[trees[i].SpeciesID] = append(names[trees[i].SpeciesID], trees[i].Name)
	}
	collator := collate.New(language.Make(locale), collate.IgnoreCase)
	out := make([]speciesTrees, 0, len(order))
	for _, id := range order {
		s := byID[id]
		s.Trees = strings.Join(names[id], ", ")
		out = append(out, *s)
	}
	slices.SortFunc(out, func(x, y speciesTrees) int { return collator.CompareString(x.Name, y.Name) })
	return out
}

func (a *server) newApplicationForm(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	input := applicationFormInput{
		AppliedOn: userToday(r), Repeat: defaultRepeatInput(presetOnce), Products: initialProducts(r), Species: q["species"], Dosing: defaultDosingInput(r),
	}
	form := &applicationForm{Input: input}
	if value := q.Get("rule"); value != "" && !a.fillFromRule(w, r, form, value) {
		return
	}
	a.renderApplicationForm(w, r, http.StatusOK, form)
}

func (a *server) logApplication(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	form := &applicationForm{Input: applicationFormInputFrom(r), Posted: true}
	if form.Input.RuleID != "" {
		v, ok := a.findRule(w, r, form.Input.RuleID)
		if !ok {
			return
		}
		form.Rule, form.Input.Repeat = v, defaultRepeatInput(presetOnce)
	}
	if err := form.Input.Repeat.validate(form.Input.AppliedOn); err != nil && !errors.Is(err, care.ErrInvalidAppliedOn) {
		a.applicationCommandError(w, r, err, form)
		return
	}
	at := time.Now()
	cmd := app.LogApplicationCmd{ID: uuid.New(), OwnerID: u.ID, Input: form.Input.appInput(), SpeciesIDs: form.Input.speciesIDs(), At: at}
	if form.Rule != nil {
		cmd.TreeIDs = chosenTrees(true, form.Input.Trees)
		cmd.ReplacesID, cmd.SkipIDs = form.Rule.Replaces.ID, formIDs(form.Input.Skip)
	}
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		a.applicationCommandError(w, r, err, form)
		return
	}
	if !form.Input.Repeat.repeats() {
		saved := "logged"
		if len(cmd.SkipIDs) > 0 {
			saved = "logged_skipped"
		}
		http.Redirect(w, r, applicationsPath+"?saved="+saved, http.StatusSeeOther)
		return
	}
	in := form.Input
	schedule := app.CreateScheduleCmd{
		ID: uuid.New(), OwnerID: u.ID, SpeciesIDs: in.speciesIDs(), DoneOn: in.AppliedOn, At: at,
		Input: app.ScheduleInput{
			Products: appProductInputs(in.Products), Method: in.Method, Dosing: in.Dosing.appInput(), Notes: in.Notes, NextOn: in.AppliedOn,
			Repeat: in.Repeat.appInput(in.AppliedOn),
		},
	}
	if _, err := a.opts.Commands.Handle(r.Context(), schedule); err != nil {
		a.fail(w, r, "Error scheduling the logged application", err)
		return
	}
	http.Redirect(w, r, schedulesPath+"?saved=repeats", http.StatusSeeOther)
}

func (a *server) findApplication(w http.ResponseWriter, r *http.Request) (*app.ApplicationView, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return nil, false
	}
	u, _ := currentUser(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.FindApplicationQuery{ID: id, OwnerID: u.ID, Locale: localizerFrom(r.Context()).Locale()})
	switch {
	case errors.Is(err, care.ErrNotFound):
		a.notFound(w, r)
		return nil, false
	case err != nil:
		a.fail(w, r, "Error finding application", err)
		return nil, false
	}
	v, ok := result.(app.ApplicationView)
	if !ok {
		a.fail(w, r, "Error finding application", errUnexpectedResult)
		return nil, false
	}
	return &v, true
}

func (a *server) applicationPage(w http.ResponseWriter, r *http.Request) {
	v, ok := a.findApplication(w, r)
	if !ok {
		return
	}
	form := &applicationForm{ID: v.ID.String(), View: v, Input: applicationFormInput{
		Products: productDoseInputsOf(v.Products), AppliedOn: v.AppliedOn, Method: v.Method, Notes: v.Notes, Dosing: dosingInputOf(r, v.Recipe),
		Trees: treeIDsOf(v.Trees), Listed: true,
	}}
	if key, found := applicationSavedMessages[r.URL.Query().Get("saved")]; found {
		form.Saved = localizerFrom(r.Context()).T(key)
	}
	a.renderApplicationForm(w, r, http.StatusOK, form)
}

func (a *server) updateApplication(w http.ResponseWriter, r *http.Request) {
	v, ok := a.findApplication(w, r)
	if !ok {
		return
	}
	u, _ := currentUser(r.Context())
	form := &applicationForm{ID: v.ID.String(), View: v, Input: applicationFormInputFrom(r)}
	cmd := app.UpdateApplicationCmd{
		ID: v.ID, OwnerID: u.ID, Input: form.Input.appInput(), TreeIDs: chosenTrees(form.Input.Listed, form.Input.Trees), At: time.Now(),
	}
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		a.applicationCommandError(w, r, err, form)
		return
	}
	http.Redirect(w, r, applicationsPath+"/"+v.ID.String()+"?saved=updated", http.StatusSeeOther)
}

func (a *server) deleteApplication(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	u, _ := currentUser(r.Context())
	_, err = a.opts.Commands.Handle(r.Context(), app.DeleteApplicationCmd{ID: id, OwnerID: u.ID})
	switch {
	case errors.Is(err, care.ErrNotFound):
		a.notFound(w, r)
	case err != nil:
		a.fail(w, r, "Error deleting application", err)
	default:
		http.Redirect(w, r, applicationsPath+"?saved=deleted", http.StatusSeeOther)
	}
}

func (a *server) applicationCommandError(w http.ResponseWriter, r *http.Request, err error, form *applicationForm) {
	if errors.Is(err, care.ErrNotFound) {
		a.notFound(w, r)
		return
	}
	a.formError(w, r, err, form, func(status int) { a.renderApplicationForm(w, r, status, form) })
}

func (a *server) treeHistory(r *http.Request, data *treeDetailData) error {
	treeID := data.Tree.ID
	views, err := a.listApplications(r, &app.ListApplicationsQuery{TreeID: treeID})
	if err != nil {
		return err
	}
	u, _ := currentUser(r.Context())
	done, err := a.listWorks(r, app.ListWorksQuery{OwnerID: u.ID, TreeID: treeID})
	if err != nil {
		return err
	}
	planned, err := a.listPlannedWorks(r, treeID)
	if err != nil {
		return err
	}
	back := backTree + treeID.String()
	entries := mergeHistory(applicationCards(localizerFrom(r.Context()).Locale(), views), a.workCards(r, done, back))
	data.History, data.HistoryTotal = entries[:min(len(entries), treeHistoryLimit)], len(entries)
	data.plannedWorks = a.workCards(r, planned, back)
	return nil
}
