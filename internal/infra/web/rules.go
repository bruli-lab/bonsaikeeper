package web

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/rule"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
)

const (
	rulesPath        = "/rules"
	rulesAfterPath   = "/rules/after"
	rulesOfferDays   = 7
	rulesOpenedMonth = 3
)

var ruleSavedMessages = map[string]string{
	"created": "rules.saved.created",
	"updated": "rules.saved.updated",
	"deleted": "rules.saved.deleted",
}

type ruleCard struct {
	app.RuleView
	MonthNames string
	ApplyHref  string
	CaseHref   string
}

type ruleGroup struct {
	Trigger string
	Rules   []ruleCard
}

type rulesPageData struct {
	Groups   []ruleGroup
	Unused   []ruleCard
	Count    int
	Trigger  string
	Triggers []rule.Trigger
	Saved    string
}

type ruleOffer struct {
	Rules []ruleCard
	Open  bool
}

type monthOption struct {
	Value   int
	Name    string
	Checked bool
}

type ruleSpeciesOption struct {
	ID             string
	Name           string
	ScientificName string
	Checked        bool
}

type ruleFormInput struct {
	Trigger    string
	Title      string
	AllSpecies bool
	Species    []string
	Months     []int
	Products   []productDoseInput
	Method     string
	Notes      string
	Replaces   string
	Problem    string
}

type ruleForm struct {
	ID           string
	Input        ruleFormInput
	Triggers     []rule.Trigger
	Months       []monthOption
	MySpecies    []ruleSpeciesOption
	OtherSpecies []ruleSpeciesOption
	Products     productRows
	Methods      []product.Method
	Replaceable  []productChoice
	Problems     []app.ProblemView
	Error        string
}

type rulesAfterData struct {
	Kind  string
	Rules []ruleCard
	Back  string
}

func (f *ruleForm) setError(message string) { f.Error = message }

func (a *server) listRules(r *http.Request, query *app.ListRulesQuery) ([]app.RuleView, error) {
	u, _ := currentUser(r.Context())
	query.OwnerID, query.Locale = u.ID, localizerFrom(r.Context()).Locale()
	result, err := a.opts.Queries.Handle(r.Context(), *query)
	if err != nil {
		return nil, err
	}
	views, ok := result.([]app.RuleView)
	if !ok {
		return nil, errUnexpectedResult
	}
	return views, nil
}

func ruleCards(localize func(key string, args ...any) string, views []app.RuleView, treeIDs []uuid.UUID) []ruleCard {
	cards := make([]ruleCard, 0, len(views))
	for i := range views {
		card := ruleCard{RuleView: views[i]}
		names := make([]string, 0, len(views[i].Months))
		for _, m := range views[i].Months {
			names = append(names, localize("rules.month."+strconv.Itoa(m)))
		}
		card.MonthNames = strings.Join(names, ", ")
		q := url.Values{"rule": {views[i].ID.String()}}
		for _, id := range treeIDs {
			q.Add("tree", id.String())
		}
		if len(views[i].Products) > 0 && len(views[i].Trees) > 0 {
			card.ApplyHref = applicationsPath + "/new?" + q.Encode()
		}
		if views[i].Trigger == rule.Disease.String() && len(views[i].Trees) > 0 {
			card.CaseHref = healthPath + "/new?" + q.Encode()
		}
		cards = append(cards, card)
	}
	return cards
}

func (a *server) treeRules(r *http.Request, treeID uuid.UUID) ([]ruleCard, error) {
	ids := []uuid.UUID{treeID}
	views, err := a.listRules(r, &app.ListRulesQuery{TreeIDs: ids})
	if err != nil {
		return nil, err
	}
	return ruleCards(localizerFrom(r.Context()).T, views, ids), nil
}

func (a *server) monthRules(r *http.Request) (ruleOffer, error) {
	today, err := time.Parse(time.DateOnly, userToday(r))
	if err != nil {
		return ruleOffer{}, err
	}
	views, err := a.listRules(r, &app.ListRulesQuery{Month: today.Month()})
	if err != nil {
		return ruleOffer{}, err
	}
	return ruleOffer{Rules: ruleCards(localizerFrom(r.Context()).T, views, nil), Open: len(views) <= rulesOpenedMonth}, nil
}

func (a *server) rulesPage(w http.ResponseWriter, r *http.Request) {
	views, err := a.listRules(r, &app.ListRulesQuery{})
	if err != nil {
		a.fail(w, r, "Error listing rules", err)
		return
	}
	data := &rulesPageData{Triggers: rule.Triggers, Saved: savedMessage(r, ruleSavedMessages), Count: len(views)}
	if trigger, err := rule.ParseTrigger(r.URL.Query().Get("trigger")); err == nil {
		data.Trigger = trigger.String()
	}
	cards := ruleCards(localizerFrom(r.Context()).T, views, nil)
	for i := range cards {
		card := &cards[i]
		switch {
		case data.Trigger != "" && card.Trigger != data.Trigger:
		case len(card.Trees) == 0:
			data.Unused = append(data.Unused, *card)
		case len(data.Groups) == 0 || data.Groups[len(data.Groups)-1].Trigger != card.Trigger:
			data.Groups = append(data.Groups, ruleGroup{Trigger: card.Trigger, Rules: []ruleCard{*card}})
		default:
			last := &data.Groups[len(data.Groups)-1]
			last.Rules = append(last.Rules, *card)
		}
	}
	a.render(w, r, http.StatusOK, &view{Template: "rules.html", Page: pageApplications, TitleKey: "rules.title", Data: data})
}

func ruleFormInputFrom(r *http.Request) ruleFormInput {
	in := ruleFormInput{
		Products: productDoseInputsFrom(r), Trigger: r.PostFormValue("trigger"), Title: r.PostFormValue("title"),
		AllSpecies: r.PostFormValue("all_species") == "true", Species: r.PostForm["species"], Method: r.PostFormValue("method"), Notes: r.PostFormValue("notes"),
		Replaces: r.PostFormValue("replaces"), Problem: r.PostFormValue("problem"),
	}
	for _, value := range r.PostForm["months"] {
		if month, err := strconv.Atoi(value); err == nil {
			in.Months = append(in.Months, month)
		}
	}
	return in
}

func (in *ruleFormInput) appInput() app.RuleInput {
	return app.RuleInput{
		Trigger: in.Trigger, Title: in.Title, AllSpecies: in.AllSpecies, SpeciesIDs: formIDs(in.Species), Months: in.Months,
		Products: appProductInputs(in.Products), Method: in.Method, Notes: in.Notes,
		ReplacesID: optionalID(in.Replaces), ProblemID: optionalID(in.Problem),
	}
}

func (a *server) renderRuleForm(w http.ResponseWriter, r *http.Request, status int, form *ruleForm) {
	species, err := a.findAllSpecies(r)
	if err != nil {
		a.fail(w, r, "Error listing species", err)
		return
	}
	for i := range species {
		s := &species[i]
		option := ruleSpeciesOption{
			ID: s.ID.String(), Name: s.Name, ScientificName: s.ScientificName, Checked: slices.Contains(form.Input.Species, s.ID.String()),
		}
		if s.Mine || option.Checked {
			form.MySpecies = append(form.MySpecies, option)
			continue
		}
		form.OtherSpecies = append(form.OtherSpecies, option)
	}
	if form.Products, err = a.productRows(r, form.Input.Products); err != nil {
		a.fail(w, r, "Error listing products", err)
		return
	}
	if form.Replaceable, err = a.replaceableProducts(r, form.Input.Replaces); err != nil {
		a.fail(w, r, "Error listing products", err)
		return
	}
	if form.Problems, err = a.listProblemViews(r); err != nil {
		a.fail(w, r, "Error listing problems", err)
		return
	}
	form.Products.Hint = "rules.products_hint"
	localizer := localizerFrom(r.Context())
	for month := 1; month <= 12; month++ {
		form.Months = append(form.Months, monthOption{
			Value: month, Name: localizer.T("rules.month." + strconv.Itoa(month)), Checked: slices.Contains(form.Input.Months, month),
		})
	}
	form.Triggers, form.Methods = rule.Triggers, care.Methods
	titleKey := "rules.new"
	if form.ID != "" {
		titleKey = "rules.edit"
	}
	a.render(w, r, status, &view{Template: "rule_form.html", Page: pageApplications, TitleKey: titleKey, Data: form})
}

func (a *server) replaceableProducts(r *http.Request, selected string) ([]productChoice, error) {
	products, err := a.listProductViews(r)
	if err != nil {
		return nil, err
	}
	choices := make([]productChoice, 0, len(products))
	for i := range products {
		id := products[i].ID.String()
		choices = append(choices, productChoice{ID: id, Name: productLabel(&products[i]), Selected: id == selected})
	}
	return choices, nil
}

func (a *server) newRuleForm(w http.ResponseWriter, r *http.Request) {
	form := &ruleForm{Input: ruleFormInput{Species: r.URL.Query()["species"]}}
	if trigger, err := rule.ParseTrigger(r.URL.Query().Get("trigger")); err == nil {
		form.Input.Trigger = trigger.String()
	}
	a.renderRuleForm(w, r, http.StatusOK, form)
}

func (a *server) createRule(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	form := &ruleForm{Input: ruleFormInputFrom(r)}
	a.saveRule(w, r, app.CreateRuleCmd{ID: uuid.New(), OwnerID: u.ID, Input: form.Input.appInput(), At: time.Now()}, form, "created")
}

func (a *server) findRule(w http.ResponseWriter, r *http.Request, value string) (*app.RuleView, bool) {
	id, err := uuid.Parse(value)
	if err != nil {
		a.notFound(w, r)
		return nil, false
	}
	u, _ := currentUser(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.FindRuleQuery{ID: id, OwnerID: u.ID, Locale: localizerFrom(r.Context()).Locale()})
	switch {
	case errors.Is(err, rule.ErrNotFound):
		a.notFound(w, r)
		return nil, false
	case err != nil:
		a.fail(w, r, "Error finding rule", err)
		return nil, false
	}
	v, ok := result.(app.RuleView)
	if !ok {
		a.fail(w, r, "Error finding rule", errUnexpectedResult)
		return nil, false
	}
	return &v, true
}

func (a *server) rulePage(w http.ResponseWriter, r *http.Request) {
	v, ok := a.findRule(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	a.renderRuleForm(w, r, http.StatusOK, &ruleForm{ID: v.ID.String(), Input: ruleFormInput{
		Trigger: v.Trigger, Title: v.Title, AllSpecies: v.AllSpecies, Species: treeIDsOf(v.Species), Months: v.Months,
		Products: productDoseInputsOf(v.Products), Method: v.Method, Notes: v.Notes, Replaces: refID(v.Replaces), Problem: refID(v.Problem),
	}})
}

func (a *server) updateRule(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	u, _ := currentUser(r.Context())
	form := &ruleForm{ID: id.String(), Input: ruleFormInputFrom(r)}
	a.saveRule(w, r, app.UpdateRuleCmd{ID: id, OwnerID: u.ID, Input: form.Input.appInput(), At: time.Now()}, form, "updated")
}

func (a *server) saveRule(w http.ResponseWriter, r *http.Request, cmd cqs.Command, form *ruleForm, saved string) {
	_, err := a.opts.Commands.Handle(r.Context(), cmd)
	switch {
	case err == nil:
		http.Redirect(w, r, rulesPath+"?saved="+saved, http.StatusSeeOther)
	case errors.Is(err, rule.ErrNotFound):
		a.notFound(w, r)
	default:
		a.formError(w, r, err, form, func(status int) { a.renderRuleForm(w, r, status, form) })
	}
}

func (a *server) deleteRule(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	u, _ := currentUser(r.Context())
	_, err = a.opts.Commands.Handle(r.Context(), app.DeleteRuleCmd{ID: id, OwnerID: u.ID})
	switch {
	case errors.Is(err, rule.ErrNotFound):
		a.notFound(w, r)
	case err != nil:
		a.fail(w, r, "Error deleting rule", err)
	default:
		http.Redirect(w, r, rulesPath+"?saved=deleted", http.StatusSeeOther)
	}
}

func refID(ref app.NamedRef) string {
	if ref.ID == uuid.Nil {
		return ""
	}
	return ref.ID.String()
}

type finishedWork struct {
	Kind    string
	TreeIDs []uuid.UUID
	On      string
	Back    string
	CaseID  uuid.UUID
}

func (a *server) rulesOfferHref(r *http.Request, done *finishedWork) string {
	today := userToday(r)
	if on, err := care.ParseDate(done.On); err != nil || on.AddDays(rulesOfferDays).String() < today || len(done.TreeIDs) == 0 {
		return ""
	}
	views, err := a.listRules(r, &app.ListRulesQuery{TreeIDs: done.TreeIDs, WorkKind: done.Kind})
	if err != nil {
		a.opts.Log.WarnContext(r.Context(), "Error looking for the rules of a work", "kind", done.Kind, "err", err)
		return ""
	}
	if len(views) == 0 {
		return ""
	}
	q := url.Values{"kind": {done.Kind}, "back": {done.Back}}
	if done.CaseID != uuid.Nil {
		q.Set("case", done.CaseID.String())
	}
	for _, id := range done.TreeIDs {
		q.Add("tree", id.String())
	}
	return rulesAfterPath + "?" + q.Encode()
}

func (a *server) rulesAfterPage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	kind, err := work.ParseKind(q.Get("kind"))
	treeIDs := formIDs(q["tree"])
	if err != nil || len(treeIDs) == 0 {
		a.notFound(w, r)
		return
	}
	views, err := a.listRules(r, &app.ListRulesQuery{TreeIDs: treeIDs, WorkKind: kind.String()})
	if err != nil {
		a.fail(w, r, "Error listing rules", err)
		return
	}
	data := &rulesAfterData{
		Kind: kind.String(), Rules: ruleCards(localizerFrom(r.Context()).T, views, treeIDs), Back: workBack(q.Get("back"), optionalID(q.Get("case")), false),
	}
	a.render(w, r, http.StatusOK, &view{Template: "rules_after.html", Page: pageApplications, TitleKey: "rules.after_title", Data: data})
}

func (a *server) fillFromRule(w http.ResponseWriter, r *http.Request, form *applicationForm, value string) bool {
	v, ok := a.findRule(w, r, value)
	if !ok {
		return false
	}
	form.Rule = v
	form.Input.RuleID, form.Input.Listed = v.ID.String(), true
	form.Input.Products, form.Input.Method, form.Input.Notes = productDoseInputsOf(v.Products), v.Method, v.Notes
	form.Input.Trees = askedRuleTrees(r, v)
	return true
}

func askedRuleTrees(r *http.Request, v *app.RuleView) []string {
	asked := r.URL.Query()["tree"]
	return slices.DeleteFunc(treeIDsOf(v.Trees), func(id string) bool { return len(asked) > 0 && !slices.Contains(asked, id) })
}

type replacedSchedule struct {
	app.ReplacedScheduleView
	Date     string
	Href     string
	LeftHref string
	Ticked   bool
	Covered  bool
}

func (a *server) replacedSchedules(r *http.Request, form *applicationForm) error {
	if _, err := care.ParseDate(form.Input.AppliedOn); err != nil || form.Rule.Replaces.ID == uuid.Nil || len(form.Input.Trees) == 0 {
		return nil
	}
	u, _ := currentUser(r.Context())
	locale := localizerFrom(r.Context()).Locale()
	result, err := a.opts.Queries.Handle(r.Context(), app.ReplacedSchedulesQuery{
		OwnerID: u.ID, Locale: locale, ProductID: form.Rule.Replaces.ID, TreeIDs: formIDs(form.Input.Trees), On: form.Input.AppliedOn,
	})
	if err != nil {
		return err
	}
	views, ok := result.([]app.ReplacedScheduleView)
	if !ok {
		return errUnexpectedResult
	}
	for i := range views {
		v := &views[i]
		href := schedulesPath + "/" + v.ID.String()
		form.Replaced = append(form.Replaced, replacedSchedule{
			ReplacedScheduleView: *v, Date: formatDate(locale, v.DueOn), Href: href,
			LeftHref: href + "?" + url.Values{"tree": treeIDsOf(v.Left)}.Encode() + "#actions-title",
			Ticked:   !form.Posted || slices.Contains(form.Input.Skip, v.ID.String()),
			Covered:  len(v.Left) == 0,
		})
	}
	return nil
}

func (f *applicationForm) dropSkippedClashes() {
	f.Advice.Clashes = slices.DeleteFunc(f.Advice.Clashes, func(c app.ClashView) bool {
		return !c.Application && slices.ContainsFunc(f.Replaced, func(s replacedSchedule) bool { return s.ID == c.OtherID && s.Covered && s.Ticked })
	})
}

func (a *server) ruleApplicationTrees(r *http.Request, form *applicationForm) error {
	trees, err := a.listTreeViews(r)
	if err != nil {
		return err
	}
	trees = slices.DeleteFunc(slices.Clone(trees), func(t app.TreeView) bool {
		return !slices.ContainsFunc(form.Rule.Trees, func(ref app.NamedRef) bool { return ref.ID == t.ID })
	})
	form.Groups = treeGroups(trees, formIDs(form.Input.Trees), true)
	if err := a.replacedSchedules(r, form); err != nil {
		return err
	}
	if err := a.applicationAdvice(r, form); err != nil {
		return err
	}
	form.dropSkippedClashes()
	return nil
}

func (a *server) applicationAdvice(r *http.Request, form *applicationForm) error {
	in := &form.Input
	treeIDs := formIDs(in.Trees)
	_, dateErr := care.ParseDate(in.AppliedOn)
	_, methodErr := care.ParseMethod(in.Method)
	productIDs := make([]uuid.UUID, 0, len(in.Products))
	for _, p := range in.Products {
		if id := optionalID(p.ProductID); id != uuid.Nil {
			productIDs = append(productIDs, id)
		}
	}
	if dateErr != nil || methodErr != nil || len(treeIDs) == 0 || len(productIDs) == 0 {
		return nil
	}
	u, _ := currentUser(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.ApplicationAdviceQuery{
		OwnerID: u.ID, Locale: localizerFrom(r.Context()).Locale(), ProductIDs: productIDs, Method: in.Method, TreeIDs: treeIDs, On: in.AppliedOn, At: time.Now(),
	})
	if err != nil {
		return err
	}
	v, ok := result.(app.ApplicationAdviceView)
	if !ok {
		return errUnexpectedResult
	}
	form.Advice = v
	return nil
}
