package app

import (
	"context"
	"slices"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/google/uuid"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

type ProblemInput struct {
	Catalan       string
	English       string
	Kind          string
	SignsCatalan  string
	SignsEnglish  string
	AdviceCatalan string
	AdviceEnglish string
}

type ProblemView struct {
	ID            uuid.UUID
	Name          string
	Catalan       string
	English       string
	Kind          string
	Signs         string
	Advice        string
	SignsCatalan  string
	SignsEnglish  string
	AdviceCatalan string
	AdviceEnglish string
	Catalog       bool
	Editable      bool
}

func (in *ProblemInput) details() (health.ProblemDetails, error) {
	var (
		d   health.ProblemDetails
		err error
	)
	if d.Names.Catalan, err = health.ParseName(in.Catalan); err != nil {
		return d, err
	}
	if d.Names.English, err = health.ParseName(in.English); err != nil {
		return d, err
	}
	if d.Kind, err = health.ParseKind(in.Kind); err != nil {
		return d, err
	}
	if d.Signs.Catalan, err = health.ParseText(in.SignsCatalan, health.MaxSignsLength, health.ErrInvalidSigns); err != nil {
		return d, err
	}
	if d.Signs.English, err = health.ParseText(in.SignsEnglish, health.MaxSignsLength, health.ErrInvalidSigns); err != nil {
		return d, err
	}
	if d.Advice.Catalan, err = health.ParseText(in.AdviceCatalan, health.MaxAdviceLength, health.ErrInvalidAdvice); err != nil {
		return d, err
	}
	if d.Advice.English, err = health.ParseText(in.AdviceEnglish, health.MaxAdviceLength, health.ErrInvalidAdvice); err != nil {
		return d, err
	}
	return d, nil
}

func newProblemView(p *health.Problem, userID uuid.UUID, admin bool, locale string) ProblemView {
	d := p.Details()
	return ProblemView{
		ID: p.ID(), Name: d.Names.For(locale), Catalan: d.Names.Catalan.String(), English: d.Names.English.String(), Kind: d.Kind.String(),
		Signs: d.Signs.For(locale), Advice: d.Advice.For(locale),
		SignsCatalan: d.Signs.Catalan.String(), SignsEnglish: d.Signs.English.String(),
		AdviceCatalan: d.Advice.Catalan.String(), AdviceEnglish: d.Advice.English.String(),
		Catalog: p.IsCatalog(), Editable: p.EditableBy(userID, admin),
	}
}

func findVisibleProblem(ctx context.Context, problems ProblemRepository, id, userID uuid.UUID) (*health.Problem, error) {
	p, err := problems.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !p.VisibleTo(userID) {
		return nil, health.ErrProblemNotFound
	}
	return p, nil
}

func findEditableProblem(ctx context.Context, users UserRepository, problems ProblemRepository, id, actorID uuid.UUID) (*health.Problem, error) {
	p, err := findVisibleProblem(ctx, problems, id, actorID)
	if err != nil {
		return nil, err
	}
	admin, err := isAdmin(ctx, users, actorID)
	if err != nil {
		return nil, err
	}
	if !p.EditableBy(actorID, admin) {
		return nil, user.ErrForbidden
	}
	return p, nil
}

type DiagnosisInput struct {
	Kind        string
	ProblemID   uuid.UUID
	ProblemName string
	Certainty   string
}

func (in *DiagnosisInput) diagnosis() (health.Diagnosis, error) {
	kind, err := health.ParseKind(in.Kind)
	if err != nil {
		return health.Diagnosis{}, err
	}
	certainty, err := health.ParseCertainty(in.Certainty)
	if err != nil {
		return health.Diagnosis{}, err
	}
	name := in.ProblemName
	if in.ProblemID != uuid.Nil {
		name = ""
	}
	return health.NewDiagnosis(kind, in.ProblemID, name, certainty)
}

type CaseInput struct {
	TreeIDs   []uuid.UUID
	NoticedOn string
	Symptoms  string
	Parts     []string
	Diagnosis DiagnosisInput
}

func (in *CaseInput) details() (health.CaseDetails, error) {
	var (
		d   health.CaseDetails
		err error
	)
	if d.NoticedOn, err = health.ParseDate(in.NoticedOn); err != nil {
		return d, err
	}
	if d.Symptoms, err = health.ParseText(in.Symptoms, health.MaxSymptomsLength, health.ErrInvalidSymptoms); err != nil {
		return d, err
	}
	if d.Parts, err = health.ParseParts(in.Parts); err != nil {
		return d, err
	}
	return d, nil
}

type CaseTreeView struct {
	ID        uuid.UUID
	Name      string
	SpeciesID uuid.UUID
	Species   string
	Active    bool
	Result    string
}

type DiagnosisView struct {
	Kind      string
	ProblemID uuid.UUID
	Problem   string
	Certainty string
}

func (v DiagnosisView) Catalog() bool { return v.ProblemID != uuid.Nil }

type ObservationView struct {
	ID        uuid.UUID
	On        string
	Trend     string
	Notes     string
	Diagnosis *DiagnosisView
}

type CaseView struct {
	ID           uuid.UUID
	Trees        []CaseTreeView
	NoticedOn    string
	Symptoms     string
	Parts        []string
	Diagnosis    DiagnosisView
	Open         bool
	ClosedOn     string
	Lessons      string
	Days         int
	Observations []ObservationView
	Photos       []PhotoView
	Suggestion   *SuggestionView
}

type CandidateView struct {
	ProblemID  uuid.UUID
	Problem    string
	Kind       string
	Confidence string
	Reason     string
	Check      string
	Current    bool
}

type SuggestionView struct {
	On         string
	Model      string
	Candidates []CandidateView
	Dismissed  []string
	Context    string
	Stale      bool
}

func (v *CaseView) Includes(treeID uuid.UUID) bool {
	return slices.ContainsFunc(v.Trees, func(t CaseTreeView) bool { return t.ID == treeID })
}

type caseReader struct {
	users    UserRepository
	species  SpeciesRepository
	trees    TreeRepository
	problems ProblemRepository
	cases    CaseRepository
}

type caseNames struct {
	trees    map[uuid.UUID]*tree.Tree
	species  map[uuid.UUID]string
	problems map[uuid.UUID]*health.Problem
	locale   string
	collator *collate.Collator
	today    health.Date
	location *time.Location
}

func (r *caseReader) names(ctx context.Context, ownerID uuid.UUID, locale string, at time.Time) (*caseNames, error) {
	now, err := ownerNow(ctx, r.users, ownerID, at)
	if err != nil {
		return nil, err
	}
	all, err := r.species.FindAll(ctx)
	if err != nil {
		return nil, err
	}
	trees, err := r.trees.FindByOwner(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	problems, err := r.problems.FindVisible(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	n := &caseNames{
		trees:    make(map[uuid.UUID]*tree.Tree, len(trees)),
		species:  make(map[uuid.UUID]string, len(all)),
		problems: make(map[uuid.UUID]*health.Problem, len(problems)),
		locale:   locale,
		collator: collate.New(language.Make(locale), collate.IgnoreCase),
		today:    health.DateOf(now),
		location: now.Location(),
	}
	for _, t := range trees {
		n.trees[t.ID()] = t
	}
	for _, s := range all {
		n.species[s.ID()] = speciesName(s, locale)
	}
	for _, p := range problems {
		n.problems[p.ID()] = p
	}
	return n, nil
}

func (n *caseNames) diagnosisView(d health.Diagnosis) DiagnosisView {
	v := DiagnosisView{Kind: d.Kind.String(), ProblemID: d.ProblemID, Problem: d.ProblemName, Certainty: d.Certainty.String()}
	if p, ok := n.problems[d.ProblemID]; ok {
		v.Problem = p.Details().Names.For(n.locale)
	}
	return v
}

func (n *caseNames) view(c *health.Case) CaseView {
	d := c.Data()
	v := CaseView{
		ID: d.ID, NoticedOn: d.Details.NoticedOn.String(), Symptoms: d.Details.Symptoms.String(), Diagnosis: n.diagnosisView(d.Diagnosis),
		Open: c.IsOpen(), ClosedOn: d.ClosedOn.String(), Lessons: d.Lessons.String(),
	}
	for _, p := range d.Details.Parts.List() {
		v.Parts = append(v.Parts, p.String())
	}
	end := n.today
	if !c.IsOpen() {
		end = d.ClosedOn
	}
	v.Days = d.Details.NoticedOn.DaysUntil(end)
	for _, ct := range d.Trees {
		t, ok := n.trees[ct.TreeID]
		if !ok {
			continue
		}
		td := t.Details()
		v.Trees = append(v.Trees, CaseTreeView{
			ID: ct.TreeID, Name: td.Name.String(), SpeciesID: td.SpeciesID, Species: n.species[td.SpeciesID],
			Active: t.IsActive(), Result: ct.Result.String(),
		})
	}
	return v
}

func (n *caseNames) observationView(o *health.Observation) ObservationView {
	d := o.Data()
	v := ObservationView{ID: d.ID, On: d.On.String(), Trend: d.Trend.String(), Notes: d.Notes.String()}
	if o.IsDiagnosis() {
		dv := n.diagnosisView(d.Diagnosis)
		v.Diagnosis = &dv
	}
	return v
}

func findOwnCase(ctx context.Context, cases CaseRepository, id, ownerID uuid.UUID) (*health.Case, error) {
	c, err := cases.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !c.OwnedBy(ownerID) {
		return nil, health.ErrCaseNotFound
	}
	return c, nil
}

type caseWriter struct {
	users    UserRepository
	trees    TreeRepository
	problems ProblemRepository
	cases    CaseRepository
}

func (w caseWriter) today(ctx context.Context, ownerID uuid.UUID, at time.Time) (health.Date, time.Time, error) {
	now, err := ownerNow(ctx, w.users, ownerID, at)
	if err != nil {
		return health.Date{}, time.Time{}, err
	}
	return health.DateOf(now), now, nil
}

func (w caseWriter) checkTrees(ctx context.Context, ownerID uuid.UUID, ids []uuid.UUID) error {
	trees, err := w.trees.FindByOwner(ctx, ownerID)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if !slices.ContainsFunc(trees, func(t *tree.Tree) bool { return t.ID() == id }) {
			return health.ErrInvalidTrees
		}
	}
	return nil
}

func (w caseWriter) diagnosis(ctx context.Context, ownerID uuid.UUID, in *DiagnosisInput) (health.Diagnosis, error) {
	input := *in
	if input.ProblemID != uuid.Nil {
		p, err := findVisibleProblem(ctx, w.problems, input.ProblemID, ownerID)
		if err != nil {
			return health.Diagnosis{}, err
		}
		input.Kind = p.Details().Kind.String()
	}
	return input.diagnosis()
}

func parseObservedOn(value string, today health.Date) (health.Date, error) {
	if value == "" {
		return today, nil
	}
	d, err := health.ParseDate(value)
	if err != nil {
		return health.Date{}, health.ErrInvalidObservedOn
	}
	return d, nil
}

type caseChange func(c *health.Case, today health.Date, now time.Time) (*health.Observation, error)

func (w caseWriter) change(ctx context.Context, id, ownerID uuid.UUID, at time.Time, apply caseChange) error {
	c, err := findOwnCase(ctx, w.cases, id, ownerID)
	if err != nil {
		return err
	}
	today, now, err := w.today(ctx, ownerID, at)
	if err != nil {
		return err
	}
	o, err := apply(c, today, now)
	if err != nil {
		return err
	}
	return w.cases.Update(ctx, c, o)
}

func (n *caseNames) suggestionView(c *health.Case, s *health.Suggestion, fingerprint string) *SuggestionView {
	d := s.Data()
	v := &SuggestionView{On: health.DateOf(d.CreatedAt.In(n.location)).String(), Model: d.Model, Context: d.Context, Stale: !s.Matches(fingerprint)}
	current := c.Diagnosis()
	for _, id := range d.Dismissed {
		if p, ok := n.problems[id]; ok && p.VisibleTo(c.OwnerID()) {
			v.Dismissed = append(v.Dismissed, p.Details().Names.For(n.locale))
		}
	}
	for _, cand := range d.Candidates {
		p, ok := n.problems[cand.ProblemID]
		if !ok || !p.VisibleTo(c.OwnerID()) || s.IsDismissed(cand.ProblemID) {
			continue
		}
		pd := p.Details()
		v.Candidates = append(v.Candidates, CandidateView{
			ProblemID: cand.ProblemID, Problem: pd.Names.For(n.locale), Kind: pd.Kind.String(), Confidence: cand.Confidence.String(),
			Reason: cand.Reason, Check: cand.Check, Current: current.ProblemID == cand.ProblemID,
		})
	}
	return v
}
