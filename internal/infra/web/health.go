package web

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
)

const (
	pageHealth   = "health"
	healthPath   = "/health"
	problemsPath = "/problems"
	treesField   = "trees"
	resultPrefix = "result-"

	suggestionGrace = 15 * time.Second
)

var caseSavedMessages = map[string]string{
	"opened":              "health.saved.opened",
	"check":               "health.saved.check",
	"updated":             "health.saved.updated",
	"diagnosed":           "health.saved.diagnosed",
	"suggested":           "health.saved.suggested",
	"dismissed":           "health.saved.dismissed",
	"observed":            "health.saved.observed",
	"observation_deleted": "health.saved.observation_deleted",
	"closed":              "health.saved.closed",
	"reopened":            "health.saved.reopened",
	"deleted":             "health.saved.deleted",
	"photos":              "health.saved.photos",
	"step":                "health.saved.step",
	"step_finished":       "health.saved.step_finished",
	"step_deleted":        "health.saved.step_deleted",
	"done":                "schedules.saved.done",
	"postponed":           "schedules.saved.postponed",
	"paused":              "schedules.saved.paused",
	"resumed":             "schedules.saved.resumed",
	savedSkipped:          "schedules.saved.skipped",
	savedSkippedLast:      "schedules.saved.skipped_last",
	savedMemoCreated:      "memos.saved.created",
	savedMemoUpdated:      "memos.saved.updated",
	savedMemoDeleted:      "memos.saved.deleted",
	savedMemoDone:         "memos.saved.done",
	savedMemoPostponed:    "memos.saved.postponed",
	savedDoneMemoDelete:   "memos.saved.done_deleted",
}

var problemSavedMessages = map[string]string{
	"created": "problems.saved.created",
	"updated": "problems.saved.updated",
	"deleted": "problems.saved.deleted",
}

func savedMessage(r *http.Request, messages map[string]string) string {
	if key, ok := messages[r.URL.Query().Get("saved")]; ok {
		return localizerFrom(r.Context()).T(key)
	}
	return ""
}

func casePath(id uuid.UUID) string { return healthPath + "/" + id.String() }

type healthPageData struct {
	Open   []app.CaseView
	Closed []app.CaseView
	Trees  []app.TreeView
	TreeID string
	Saved  string
}

func (a *server) listCases(r *http.Request, treeID uuid.UUID) ([]app.CaseView, error) {
	u, _ := currentUser(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.ListCasesQuery{
		OwnerID: u.ID, Locale: localizerFrom(r.Context()).Locale(), TreeID: treeID, At: time.Now(),
	})
	if err != nil {
		return nil, err
	}
	views, ok := result.([]app.CaseView)
	if !ok {
		return nil, errUnexpectedResult
	}
	return views, nil
}

func splitCases(views []app.CaseView) (open, closed []app.CaseView) {
	for i := range views {
		if views[i].Open {
			open = append(open, views[i])
		} else {
			closed = append(closed, views[i])
		}
	}
	return open, closed
}

func (a *server) healthPage(w http.ResponseWriter, r *http.Request) {
	treeID := optionalID(r.URL.Query().Get("tree"))
	views, err := a.listCases(r, treeID)
	if err != nil {
		a.fail(w, r, "Error listing cases", err)
		return
	}
	trees, err := a.listTreeViews(r)
	if err != nil {
		a.fail(w, r, "Error listing trees", err)
		return
	}
	data := &healthPageData{Trees: trees, TreeID: idOrEmpty(treeID), Saved: savedMessage(r, caseSavedMessages)}
	data.Open, data.Closed = splitCases(views)
	a.render(w, r, http.StatusOK, &view{Template: "health.html", Page: pageHealth, TitleKey: "health.title", Data: data})
}

type caseTreeOption struct {
	ID      uuid.UUID
	Name    string
	Checked bool
}

type caseTreeGroup struct {
	SpeciesID uuid.UUID
	Species   string
	Trees     []caseTreeOption
}

type caseForm struct {
	ID          string
	Input       app.CaseInput
	Groups      []caseTreeGroup
	Problems    []app.ProblemView
	Kinds       []health.Kind
	Certainties []health.Certainty
	Parts       []health.Part
	Today       string
	Error       string

	Rule         *app.RuleView
	CheckSpecies bool
	CheckDays    int
}

func (f *caseForm) setError(message string) { f.Error = message }

func (f *caseForm) HasPart(part health.Part) bool {
	return slices.Contains(f.Input.Parts, part.String())
}

func formIDs(values []string) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(values))
	for _, value := range values {
		id, err := uuid.Parse(value)
		if err != nil {
			id = uuid.Nil
		}
		ids = append(ids, id)
	}
	return ids
}

func diagnosisInputFrom(r *http.Request) app.DiagnosisInput {
	_ = r.ParseForm()
	return app.DiagnosisInput{
		Kind:        r.PostFormValue("kind"),
		ProblemID:   optionalID(r.PostFormValue("problem")),
		ProblemName: r.PostFormValue("problem_name"),
		Certainty:   r.PostFormValue("certainty"),
	}
}

func caseInputFrom(r *http.Request) app.CaseInput {
	_ = r.ParseForm()
	return app.CaseInput{
		TreeIDs:   formIDs(r.PostForm[treesField]),
		NoticedOn: r.PostFormValue("noticed_on"),
		Symptoms:  r.PostFormValue("symptoms"),
		Parts:     r.PostForm["parts"],
		Diagnosis: diagnosisInputFrom(r),
	}
}

func caseTreeGroups(trees []app.TreeView, checked []uuid.UUID) []caseTreeGroup {
	return treeGroups(trees, checked, true)
}

func treeGroups(trees []app.TreeView, checked []uuid.UUID, activeOnly bool) []caseTreeGroup {
	var groups []caseTreeGroup
	for i := range trees {
		t := &trees[i]
		selected := slices.Contains(checked, t.ID)
		if activeOnly && t.Status != tree.Active.String() && !selected {
			continue
		}
		at := slices.IndexFunc(groups, func(g caseTreeGroup) bool { return g.SpeciesID == t.SpeciesID })
		if at < 0 {
			groups = append(groups, caseTreeGroup{SpeciesID: t.SpeciesID, Species: t.Species})
			at = len(groups) - 1
		}
		groups[at].Trees = append(groups[at].Trees, caseTreeOption{ID: t.ID, Name: t.Name, Checked: selected})
	}
	return groups
}

func (a *server) listProblemViews(r *http.Request) ([]app.ProblemView, error) {
	u, _ := currentUser(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.ListProblemsQuery{UserID: u.ID, Locale: localizerFrom(r.Context()).Locale()})
	if err != nil {
		return nil, err
	}
	views, ok := result.([]app.ProblemView)
	if !ok {
		return nil, errUnexpectedResult
	}
	return views, nil
}

func (a *server) renderCaseForm(w http.ResponseWriter, r *http.Request, status int, form *caseForm) {
	trees, err := a.listTreeViews(r)
	if err != nil {
		a.fail(w, r, "Error listing trees", err)
		return
	}
	if form.Problems, err = a.listProblemViews(r); err != nil {
		a.fail(w, r, "Error listing problems", err)
		return
	}
	form.Groups = caseTreeGroups(trees, form.Input.TreeIDs)
	form.Kinds, form.Certainties, form.Parts, form.Today = health.Kinds, health.Certainties, health.AllParts, userToday(r)
	form.CheckDays = app.SpeciesCheckDays
	titleKey := "health.new"
	if form.ID != "" {
		titleKey = "health.edit_title"
	}
	a.render(w, r, status, &view{Template: "case_form.html", Page: pageHealth, TitleKey: titleKey, Data: form})
}

func (a *server) newCaseForm(w http.ResponseWriter, r *http.Request) {
	form := &caseForm{CheckSpecies: true, Input: app.CaseInput{
		NoticedOn: userToday(r),
		Diagnosis: app.DiagnosisInput{Kind: health.Unknown.String(), Certainty: health.Suspected.String()},
	}}
	if id := optionalID(r.URL.Query().Get("tree")); id != uuid.Nil {
		form.Input.TreeIDs = []uuid.UUID{id}
	}
	if value := r.URL.Query().Get("rule"); value != "" {
		v, ok := a.findRule(w, r, value)
		if !ok {
			return
		}
		form.Rule, form.Input.TreeIDs, form.Input.Diagnosis.ProblemID = v, formIDs(askedRuleTrees(r, v)), v.Problem.ID
	}
	a.renderCaseForm(w, r, http.StatusOK, form)
}

func (a *server) openCase(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	form := &caseForm{Input: caseInputFrom(r), CheckSpecies: r.PostFormValue("check_species") == "true"}
	if value := r.PostFormValue("rule"); value != "" {
		v, ok := a.findRule(w, r, value)
		if !ok {
			return
		}
		form.Rule = v
	}
	cmd := app.OpenCaseCmd{ID: uuid.New(), OwnerID: u.ID, Input: form.Input, At: time.Now()}
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		a.caseFormError(w, r, err, form)
		return
	}
	if form.CheckSpecies {
		if err := a.remindSpeciesCheck(r, cmd.ID); err != nil {
			a.opts.Log.WarnContext(r.Context(), "Error planning the species check", "case", cmd.ID, "err", err)
		}
	}
	if form.Rule != nil && len(form.Rule.Products) > 0 {
		http.Redirect(w, r, schedulesPath+"/new?case="+cmd.ID.String()+"&rule="+form.Rule.ID.String()+"&saved=opened", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, casePath(cmd.ID)+"?saved=opened", http.StatusSeeOther)
}

func (a *server) remindSpeciesCheck(r *http.Request, caseID uuid.UUID) error {
	u, _ := currentUser(r.Context())
	localizer, now := localizerFrom(r.Context()), time.Now()
	result, err := a.opts.Queries.Handle(r.Context(), app.FindCaseQuery{ID: caseID, OwnerID: u.ID, Locale: localizer.Locale(), At: now})
	if err != nil {
		return err
	}
	v, ok := result.(app.CaseView)
	if !ok {
		return errUnexpectedResult
	}
	title := localizer.T("health.check.memo_unknown")
	if v.Diagnosis.Problem != "" {
		title = localizer.T("health.check.memo", v.Diagnosis.Problem)
	}
	_, err = a.opts.Commands.Handle(r.Context(), app.PlanSpeciesCheckCmd{CaseID: caseID, OwnerID: u.ID, Title: title, At: now})
	return err
}

func (a *server) planSpeciesCheck(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	err = a.remindSpeciesCheck(r, id)
	switch {
	case errors.Is(err, health.ErrCaseNotFound):
		a.notFound(w, r)
	case errors.Is(err, health.ErrCaseClosed):
		http.Redirect(w, r, casePath(id), http.StatusSeeOther)
	case err != nil:
		a.fail(w, r, "Error planning the species check", err)
	default:
		http.Redirect(w, r, casePath(id)+"?saved=check#species-check", http.StatusSeeOther)
	}
}

func (a *server) caseAdvice(r *http.Request, caseID uuid.UUID) (app.CaseAdviceView, error) {
	u, _ := currentUser(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.CaseAdviceQuery{
		CaseID: caseID, OwnerID: u.ID, Locale: localizerFrom(r.Context()).Locale(), At: time.Now(),
	})
	if err != nil {
		return app.CaseAdviceView{}, err
	}
	v, ok := result.(app.CaseAdviceView)
	if !ok {
		return app.CaseAdviceView{}, errUnexpectedResult
	}
	return v, nil
}

func clashesByStep(clashes []app.ClashView) map[uuid.UUID][]app.ClashView {
	out := make(map[uuid.UUID][]app.ClashView, len(clashes))
	for i := range clashes {
		out[clashes[i].StepID] = append(out[clashes[i].StepID], clashes[i])
	}
	return out
}

func (a *server) caseFormError(w http.ResponseWriter, r *http.Request, err error, form *caseForm) {
	if errors.Is(err, health.ErrCaseNotFound) {
		a.notFound(w, r)
		return
	}
	if errors.Is(err, health.ErrCaseClosed) {
		http.Redirect(w, r, healthPath+"/"+form.ID, http.StatusSeeOther)
		return
	}
	a.formError(w, r, err, form, func(status int) { a.renderCaseForm(w, r, status, form) })
}

func (a *server) findCase(w http.ResponseWriter, r *http.Request) (app.CaseView, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return app.CaseView{}, false
	}
	return a.findCaseByID(w, r, id)
}

func (a *server) findCaseByID(w http.ResponseWriter, r *http.Request, id uuid.UUID) (app.CaseView, bool) {
	u, _ := currentUser(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.FindCaseQuery{ID: id, OwnerID: u.ID, Locale: localizerFrom(r.Context()).Locale(), At: time.Now()})
	switch {
	case errors.Is(err, health.ErrCaseNotFound):
		a.notFound(w, r)
		return app.CaseView{}, false
	case err != nil:
		a.fail(w, r, "Error finding case", err)
		return app.CaseView{}, false
	}
	v, ok := result.(app.CaseView)
	if !ok {
		a.fail(w, r, "Error finding case", errUnexpectedResult)
		return app.CaseView{}, false
	}
	return v, true
}

func (a *server) editCaseForm(w http.ResponseWriter, r *http.Request) {
	v, ok := a.findCase(w, r)
	if !ok {
		return
	}
	if !v.Open {
		http.Redirect(w, r, casePath(v.ID), http.StatusSeeOther)
		return
	}
	in := app.CaseInput{NoticedOn: v.NoticedOn, Symptoms: v.Symptoms, Parts: v.Parts}
	for _, t := range v.Trees {
		in.TreeIDs = append(in.TreeIDs, t.ID)
	}
	a.renderCaseForm(w, r, http.StatusOK, &caseForm{ID: v.ID.String(), Input: in})
}

func (a *server) updateCase(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	u, _ := currentUser(r.Context())
	form := &caseForm{ID: id.String(), Input: caseInputFrom(r)}
	if _, err = a.opts.Commands.Handle(r.Context(), app.UpdateCaseCmd{ID: id, OwnerID: u.ID, Input: form.Input, At: time.Now()}); err != nil {
		a.caseFormError(w, r, err, form)
		return
	}
	http.Redirect(w, r, casePath(id)+"?saved=updated", http.StatusSeeOther)
}

type observationInput struct {
	On    string
	Trend string
	Notes string
}

type closeInput struct {
	ClosedOn string
	Results  map[uuid.UUID]string
	Lessons  string
}

func (c *closeInput) Result(treeID uuid.UUID) string { return c.Results[treeID] }

type caseDetailData struct {
	Case        app.CaseView
	Problems    []app.ProblemView
	Kinds       []health.Kind
	Certainties []health.Certainty
	Trends      []health.Trend
	Results     []health.Result
	Diagnosis   app.DiagnosisInput
	Observation observationInput
	Close       closeInput
	Limits      uploadLimits
	Today       string
	Saved       string
	Error       string
	Section     string
	Steps       []scheduleCard
	Treatments  []applicationCard
	Planned     []workCard
	Works       []workCard
	Memos       []memoCard
	DoneMemos   []doneMemoCard
	Reuse       []app.TreatmentView
	Rules       []app.RuleView
	Suggest     bool
	Context     string
	Advice      app.CaseAdviceView
	Clashes     map[uuid.UUID][]app.ClashView
	CheckDays   int
}

func (d *caseDetailData) setError(message string) { d.Error = message }

func (a *server) casePage(w http.ResponseWriter, r *http.Request) {
	saved := savedMessage(r, caseSavedMessages)
	if saved == "" {
		saved = savedMessage(r, workSavedMessages)
	}
	a.renderCaseDetail(w, r, http.StatusOK, &caseDetailData{Saved: saved})
}

func (a *server) renderCaseDetail(w http.ResponseWriter, r *http.Request, status int, data *caseDetailData) {
	v, ok := a.findCase(w, r)
	if !ok {
		return
	}
	problems, err := a.listProblemViews(r)
	if err != nil {
		a.fail(w, r, "Error listing problems", err)
		return
	}
	data.Case, data.Problems, data.Limits, data.Today = v, problems, limits, userToday(r)
	data.Suggest = a.opts.DiagnosisEnabled
	data.Kinds, data.Certainties, data.Trends, data.Results = health.Kinds, health.Certainties, health.Trends, health.Results
	if data.Diagnosis.Certainty == "" {
		data.Diagnosis = app.DiagnosisInput{
			Kind: v.Diagnosis.Kind, ProblemID: v.Diagnosis.ProblemID, Certainty: v.Diagnosis.Certainty,
		}
		if v.Diagnosis.ProblemID == uuid.Nil {
			data.Diagnosis.ProblemName = v.Diagnosis.Problem
		}
	}
	if data.Close.ClosedOn == "" {
		data.Close.ClosedOn = data.Today
	}
	if v.Open {
		if data.Advice, err = a.caseAdvice(r, v.ID); err != nil {
			a.fail(w, r, "Error finding the case advice", err)
			return
		}
		data.Clashes, data.CheckDays = clashesByStep(data.Advice.Clashes), app.SpeciesCheckDays
	}
	if err = a.caseTreatment(r, &v, data); err != nil {
		a.fail(w, r, "Error listing the treatment", err)
		return
	}
	a.render(w, r, status, &view{Template: "case.html", Page: pageHealth, TitleKey: "health.case_title", Data: data})
}

func (a *server) caseAction(w http.ResponseWriter, r *http.Request, data *caseDetailData, cmd func(id, ownerID uuid.UUID) cqs.Command, saved string) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	u, _ := currentUser(r.Context())
	_, err = a.opts.Commands.Handle(r.Context(), cmd(id, u.ID))
	switch {
	case errors.Is(err, health.ErrCaseNotFound), errors.Is(err, health.ErrObservationNotFound):
		a.notFound(w, r)
	case errors.Is(err, health.ErrCaseClosed), errors.Is(err, health.ErrCaseOpen):
		http.Redirect(w, r, casePath(id), http.StatusSeeOther)
	case err != nil:
		a.formError(w, r, err, data, func(status int) { a.renderCaseDetail(w, r, status, data) })
	default:
		http.Redirect(w, r, casePath(id)+"?saved="+saved, http.StatusSeeOther)
	}
}

func (a *server) diagnoseCase(w http.ResponseWriter, r *http.Request) {
	data := &caseDetailData{Diagnosis: diagnosisInputFrom(r), Section: "diagnosis"}
	if data.Diagnosis.Certainty == "" {
		data.Diagnosis.Certainty = health.Suspected.String()
	}
	a.caseAction(w, r, data, func(id, ownerID uuid.UUID) cqs.Command {
		return app.DiagnoseCaseCmd{
			ID: id, ObservationID: uuid.New(), OwnerID: ownerID, Diagnosis: data.Diagnosis, On: r.PostFormValue("on"), At: time.Now(),
		}
	}, "diagnosed")
}

func (a *server) suggestDiagnosis(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	if a.opts.DiagnosisTimeout > 0 {
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(a.opts.DiagnosisTimeout + suggestionGrace))
	}
	u, _ := currentUser(r.Context())
	note := r.PostFormValue("context")
	cmd := app.SuggestDiagnosisCmd{CaseID: id, OwnerID: u.ID, Locale: localizerFrom(r.Context()).Locale(), Context: note, At: time.Now()}
	_, err = a.opts.Commands.Handle(r.Context(), cmd)
	switch {
	case errors.Is(err, health.ErrCaseNotFound):
		a.notFound(w, r)
	case errors.Is(err, health.ErrCaseClosed):
		http.Redirect(w, r, casePath(id), http.StatusSeeOther)
	case err != nil:
		if errors.Is(err, health.ErrSuggestionFailed) || errors.Is(err, health.ErrSuggestionRefused) {
			a.opts.Log.WarnContext(r.Context(), "Error suggesting a diagnosis", "case", id, "err", err)
		}
		data := &caseDetailData{Section: "suggestion", Context: note}
		a.formError(w, r, err, data, func(status int) { a.renderCaseDetail(w, r, status, data) })
	default:
		http.Redirect(w, r, casePath(id)+"?saved=suggested#suggestion", http.StatusSeeOther)
	}
}

func (a *server) dismissCandidate(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	problemID, err := uuid.Parse(r.PathValue("problem"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	u, _ := currentUser(r.Context())
	_, err = a.opts.Commands.Handle(r.Context(), app.DismissCandidateCmd{CaseID: id, OwnerID: u.ID, ProblemID: problemID})
	switch {
	case errors.Is(err, health.ErrCaseNotFound), errors.Is(err, health.ErrSuggestionNotFound), errors.Is(err, health.ErrCandidateNotFound):
		a.notFound(w, r)
	case errors.Is(err, health.ErrCaseClosed):
		http.Redirect(w, r, casePath(id), http.StatusSeeOther)
	case err != nil:
		a.fail(w, r, "Error dismissing a candidate", err)
	default:
		http.Redirect(w, r, casePath(id)+"?saved=dismissed#suggestion", http.StatusSeeOther)
	}
}

func (a *server) addObservation(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	in := observationInput{On: r.PostFormValue("on"), Trend: r.PostFormValue("trend"), Notes: r.PostFormValue("notes")}
	data := &caseDetailData{Observation: in, Section: "observation"}
	a.caseAction(w, r, data, func(id, ownerID uuid.UUID) cqs.Command {
		return app.AddObservationCmd{ID: uuid.New(), CaseID: id, OwnerID: ownerID, On: in.On, Trend: in.Trend, Notes: in.Notes, At: time.Now()}
	}, "observed")
}

func (a *server) deleteObservation(w http.ResponseWriter, r *http.Request) {
	observationID, err := uuid.Parse(r.PathValue("observation"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	a.caseAction(w, r, &caseDetailData{}, func(id, ownerID uuid.UUID) cqs.Command {
		return app.DeleteObservationCmd{ID: observationID, CaseID: id, OwnerID: ownerID}
	}, "observation_deleted")
}

func (a *server) closeCase(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	in := closeInput{ClosedOn: r.PostFormValue("closed_on"), Lessons: r.PostFormValue("lessons"), Results: map[uuid.UUID]string{}}
	for key, values := range r.PostForm {
		raw, found := strings.CutPrefix(key, resultPrefix)
		if !found || len(values) == 0 {
			continue
		}
		if treeID, err := uuid.Parse(raw); err == nil {
			in.Results[treeID] = values[0]
		}
	}
	data := &caseDetailData{Close: in, Section: "close"}
	a.caseAction(w, r, data, func(id, ownerID uuid.UUID) cqs.Command {
		return app.CloseCaseCmd{ID: id, OwnerID: ownerID, ClosedOn: in.ClosedOn, Results: in.Results, Lessons: in.Lessons, At: time.Now()}
	}, "closed")
}

func (a *server) reopenCase(w http.ResponseWriter, r *http.Request) {
	a.caseAction(w, r, &caseDetailData{}, func(id, ownerID uuid.UUID) cqs.Command {
		return app.ReopenCaseCmd{ID: id, OwnerID: ownerID, At: time.Now()}
	}, "reopened")
}

func (a *server) deleteCase(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	u, _ := currentUser(r.Context())
	_, err = a.opts.Commands.Handle(r.Context(), app.DeleteCaseCmd{ID: id, OwnerID: u.ID})
	switch {
	case errors.Is(err, health.ErrCaseNotFound):
		a.notFound(w, r)
	case err != nil:
		a.fail(w, r, "Error deleting case", err)
	default:
		http.Redirect(w, r, healthPath+"?saved=deleted", http.StatusSeeOther)
	}
}

type problemGroup struct {
	Kind  string
	Items []app.ProblemView
}

type problemsPageData struct {
	Groups  []problemGroup
	IsAdmin bool
	Saved   string
}

func groupProblems(views []app.ProblemView) []problemGroup {
	groups := make([]problemGroup, 0, len(health.Kinds))
	for _, k := range health.Kinds {
		group := problemGroup{Kind: k.String()}
		for i := range views {
			if views[i].Kind == k.String() {
				group.Items = append(group.Items, views[i])
			}
		}
		if len(group.Items) > 0 {
			groups = append(groups, group)
		}
	}
	return groups
}

func (a *server) problemsPage(w http.ResponseWriter, r *http.Request) {
	views, err := a.listProblemViews(r)
	if err != nil {
		a.fail(w, r, "Error listing problems", err)
		return
	}
	u, _ := currentUser(r.Context())
	data := &problemsPageData{Groups: groupProblems(views), IsAdmin: u.IsAdmin, Saved: savedMessage(r, problemSavedMessages)}
	a.render(w, r, http.StatusOK, &view{Template: "problems.html", Page: pageHealth, TitleKey: "problems.title", Data: data})
}

type problemDetailData struct {
	Problem   app.ProblemView
	Knowledge app.KnowledgeView
	Saved     string
	Error     string
}

const reuseLimit = 3

func (a *server) problemKnowledge(r *http.Request, problemID uuid.UUID) (app.KnowledgeView, error) {
	u, _ := currentUser(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.ProblemKnowledgeQuery{
		ProblemID: problemID, OwnerID: u.ID, Locale: localizerFrom(r.Context()).Locale(), At: time.Now(),
	})
	if err != nil {
		return app.KnowledgeView{}, err
	}
	k, ok := result.(app.KnowledgeView)
	if !ok {
		return app.KnowledgeView{}, errUnexpectedResult
	}
	return k, nil
}

func (a *server) findProblem(w http.ResponseWriter, r *http.Request) (app.ProblemView, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return app.ProblemView{}, false
	}
	u, _ := currentUser(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.FindProblemQuery{ID: id, UserID: u.ID, Locale: localizerFrom(r.Context()).Locale()})
	switch {
	case errors.Is(err, health.ErrProblemNotFound):
		a.notFound(w, r)
		return app.ProblemView{}, false
	case err != nil:
		a.fail(w, r, "Error finding problem", err)
		return app.ProblemView{}, false
	}
	v, ok := result.(app.ProblemView)
	if !ok {
		a.fail(w, r, "Error finding problem", errUnexpectedResult)
		return app.ProblemView{}, false
	}
	return v, true
}

func (a *server) problemPage(w http.ResponseWriter, r *http.Request) {
	v, ok := a.findProblem(w, r)
	if !ok {
		return
	}
	a.renderProblemDetail(w, r, http.StatusOK, &problemDetailData{Problem: v, Saved: savedMessage(r, problemSavedMessages)})
}

func (a *server) renderProblemDetail(w http.ResponseWriter, r *http.Request, status int, data *problemDetailData) {
	k, err := a.problemKnowledge(r, data.Problem.ID)
	if err != nil {
		a.fail(w, r, "Error building the problem knowledge", err)
		return
	}
	data.Knowledge = k
	a.render(w, r, status, &view{Template: "problem.html", Page: pageHealth, TitleKey: "problems.details", Data: data})
}

type problemForm struct {
	ID          string
	Scope       string
	ChooseScope bool
	Input       app.ProblemInput
	Kinds       []health.Kind
	Error       string
}

func (f *problemForm) setError(message string) { f.Error = message }

func problemInputFrom(r *http.Request) app.ProblemInput {
	_ = r.ParseForm()
	return app.ProblemInput{
		Catalan:       r.PostFormValue("name_ca"),
		English:       r.PostFormValue("name_en"),
		Kind:          r.PostFormValue("kind"),
		SignsCatalan:  r.PostFormValue("signs_ca"),
		SignsEnglish:  r.PostFormValue("signs_en"),
		AdviceCatalan: r.PostFormValue("advice_ca"),
		AdviceEnglish: r.PostFormValue("advice_en"),
	}
}

func (a *server) renderProblemForm(w http.ResponseWriter, r *http.Request, status int, form *problemForm) {
	form.Kinds = slices.DeleteFunc(slices.Clone(health.Kinds), func(k health.Kind) bool { return k == health.Unknown })
	titleKey := "problems.new"
	if form.ID != "" {
		titleKey = "problems.edit_title"
	}
	a.render(w, r, status, &view{Template: "problem_form.html", Page: pageHealth, TitleKey: titleKey, Data: form})
}

func (a *server) newProblemForm(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	form := &problemForm{Scope: scopePrivate, ChooseScope: u.IsAdmin}
	if u.IsAdmin && r.URL.Query().Get("catalog") == "1" {
		form.Scope = scopeCatalog
	}
	a.renderProblemForm(w, r, http.StatusOK, form)
}

func (a *server) createProblem(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	form := &problemForm{Scope: scopePrivate, ChooseScope: u.IsAdmin, Input: problemInputFrom(r)}
	if u.IsAdmin && r.PostFormValue("scope") == scopeCatalog {
		form.Scope = scopeCatalog
	}
	cmd := app.CreateProblemCmd{ID: uuid.New(), ActorID: u.ID, Catalog: form.Scope == scopeCatalog, Input: form.Input, At: time.Now()}
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		a.problemCommandError(w, r, err, form)
		return
	}
	http.Redirect(w, r, problemsPath+"/"+cmd.ID.String()+"?saved=created", http.StatusSeeOther)
}

func (a *server) editProblemForm(w http.ResponseWriter, r *http.Request) {
	v, ok := a.findProblem(w, r)
	if !ok {
		return
	}
	if !v.Editable {
		a.notFound(w, r)
		return
	}
	a.renderProblemForm(w, r, http.StatusOK, &problemForm{ID: v.ID.String(), Scope: productScope(v.Catalog), Input: app.ProblemInput{
		Catalan: v.Catalan, English: v.English, Kind: v.Kind, SignsCatalan: v.SignsCatalan, SignsEnglish: v.SignsEnglish,
		AdviceCatalan: v.AdviceCatalan, AdviceEnglish: v.AdviceEnglish,
	}})
}

func (a *server) updateProblem(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	u, _ := currentUser(r.Context())
	form := &problemForm{ID: id.String(), Scope: productScope(r.PostFormValue("scope") == scopeCatalog), Input: problemInputFrom(r)}
	if _, err = a.opts.Commands.Handle(r.Context(), app.UpdateProblemCmd{ID: id, ActorID: u.ID, Input: form.Input, At: time.Now()}); err != nil {
		a.problemCommandError(w, r, err, form)
		return
	}
	http.Redirect(w, r, problemsPath+"/"+id.String()+"?saved=updated", http.StatusSeeOther)
}

func (a *server) deleteProblem(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		a.notFound(w, r)
		return
	}
	u, _ := currentUser(r.Context())
	_, err = a.opts.Commands.Handle(r.Context(), app.DeleteProblemCmd{ID: id, ActorID: u.ID})
	switch {
	case errors.Is(err, health.ErrProblemInUse):
		v, ok := a.findProblem(w, r)
		if !ok {
			return
		}
		a.renderProblemDetail(w, r, http.StatusConflict, &problemDetailData{Problem: v, Error: localizerFrom(r.Context()).T("error.problem.in_use")})
	case errors.Is(err, user.ErrForbidden), errors.Is(err, health.ErrProblemNotFound):
		a.notFound(w, r)
	case err != nil:
		a.fail(w, r, "Error deleting problem", err)
	default:
		http.Redirect(w, r, problemsPath+"?saved=deleted", http.StatusSeeOther)
	}
}

func (a *server) problemCommandError(w http.ResponseWriter, r *http.Request, err error, form *problemForm) {
	if errors.Is(err, user.ErrForbidden) || errors.Is(err, health.ErrProblemNotFound) {
		a.notFound(w, r)
		return
	}
	a.formError(w, r, err, form, func(status int) { a.renderProblemForm(w, r, status, form) })
}

func (a *server) caseWorks(r *http.Request, v *app.CaseView, data *caseDetailData) error {
	u, _ := currentUser(r.Context())
	if v.Open {
		planned, err := a.listWorks(r, app.ListPlannedWorksQuery{OwnerID: u.ID, CaseID: v.ID})
		if err != nil {
			return err
		}
		data.Planned = a.workCards(r, planned, backCase)
	}
	done, err := a.listWorks(r, app.ListWorksQuery{OwnerID: u.ID, CaseID: v.ID})
	if err != nil {
		return err
	}
	data.Works = a.workCards(r, done, backCase)
	for _, cards := range [][]workCard{data.Planned, data.Works} {
		for i := range cards {
			cards[i].CaseHref = ""
		}
	}
	return nil
}

func (a *server) caseMemos(r *http.Request, v *app.CaseView, data *caseDetailData) error {
	if v.Open {
		memos, err := a.listMemos(r, uuid.Nil, v.ID)
		if err != nil {
			return err
		}
		data.Memos = a.memoCards(r, memos, backCase)
	}
	done, err := a.listDoneMemos(r, v.ID, 0)
	if err != nil {
		return err
	}
	data.DoneMemos = a.doneMemoCards(r, done.Items, backCase)
	return nil
}

func (a *server) caseRules(r *http.Request, v *app.CaseView, steps []scheduleCard) ([]app.RuleView, error) {
	var treeIDs []uuid.UUID
	for _, t := range v.Trees {
		if t.Active {
			treeIDs = append(treeIDs, t.ID)
		}
	}
	if len(treeIDs) == 0 {
		return nil, nil
	}
	views, err := a.listRules(r, &app.ListRulesQuery{TreeIDs: treeIDs, Problem: v.Diagnosis.ProblemID})
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(views, func(rule app.RuleView) bool {
		return slices.ContainsFunc(steps, func(s scheduleCard) bool { return hasProducts(s.Products, rule.Products) })
	}), nil
}

func hasProducts(products, wanted app.ProductDoses) bool {
	return len(wanted) > 0 && !slices.ContainsFunc(wanted, func(w app.ProductDoseView) bool {
		return !slices.ContainsFunc(products, func(p app.ProductDoseView) bool { return p.ID == w.ID })
	})
}

func (a *server) caseTreatment(r *http.Request, v *app.CaseView, data *caseDetailData) error {
	if v.Open {
		steps, err := a.listSchedules(r, &app.ListSchedulesQuery{CaseID: v.ID})
		if err != nil {
			return err
		}
		data.Steps = a.scheduleCards(r, steps, backCase)
		for i := range data.Steps {
			data.Steps[i].CaseHref = ""
		}
	}
	if err := a.caseWorks(r, v, data); err != nil {
		return err
	}
	if err := a.caseMemos(r, v, data); err != nil {
		return err
	}
	applied, err := a.listApplications(r, &app.ListApplicationsQuery{CaseID: v.ID})
	if err != nil {
		return err
	}
	data.Treatments = applicationCards(localizerFrom(r.Context()).Locale(), applied)
	for i := range data.Treatments {
		data.Treatments[i].CaseHref = ""
	}
	if !v.Open || !v.Diagnosis.Catalog() {
		return nil
	}
	if data.Rules, err = a.caseRules(r, v, data.Steps); err != nil {
		return err
	}
	k, err := a.problemKnowledge(r, v.Diagnosis.ProblemID)
	switch {
	case errors.Is(err, health.ErrProblemNotFound):
		return nil
	case err != nil:
		return err
	}
	data.Reuse = k.Treatments[:min(len(k.Treatments), reuseLimit)]
	return nil
}
