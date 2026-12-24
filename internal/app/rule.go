package app

import (
	"context"
	"slices"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/rule"
	"github.com/google/uuid"
)

type RuleInput struct {
	Trigger    string
	Title      string
	AllSpecies bool
	SpeciesIDs []uuid.UUID
	Months     []int
	Products   []ProductDoseInput
	Method     string
	Notes      string
	ReplacesID uuid.UUID
	ProblemID  uuid.UUID
}

type RuleView struct {
	ID         uuid.UUID
	Trigger    string
	Title      string
	AllSpecies bool
	Species    []NamedRef
	Months     []int
	Products   ProductDoses
	Method     string
	Notes      string
	Trees      []NamedRef
	Replaces   NamedRef
	Problem    NamedRef
}

func (in *RuleInput) details() (rule.Details, error) {
	var (
		d   = rule.Details{AllSpecies: in.AllSpecies, SpeciesIDs: in.SpeciesIDs, ReplacesID: in.ReplacesID, ProblemID: in.ProblemID}
		err error
	)
	if d.Trigger, err = rule.ParseTrigger(in.Trigger); err != nil {
		return rule.Details{}, err
	}
	if d.Title, err = rule.ParseTitle(in.Title); err != nil {
		return rule.Details{}, err
	}
	if d.Months, err = rule.NewMonths(in.Months...); err != nil {
		return rule.Details{}, err
	}
	if d.Notes, err = care.ParseNotes(in.Notes); err != nil {
		return rule.Details{}, err
	}
	if len(in.Products) == 0 {
		return d, nil
	}
	if d.Products, err = parseProducts(in.Products); err != nil {
		return rule.Details{}, err
	}
	if d.Method, err = care.ParseMethod(in.Method); err != nil {
		return rule.Details{}, err
	}
	return d, nil
}

func checkRuleReferences(ctx context.Context, products ProductRepository, problems ProblemRepository, ownerID uuid.UUID, d *rule.Details) error {
	if err := checkVisibleProducts(ctx, products, ownerID, d.Products); err != nil {
		return err
	}
	if d.ReplacesID != uuid.Nil {
		if err := checkVisibleProducts(ctx, products, ownerID, []care.ProductDose{{ProductID: d.ReplacesID}}); err != nil {
			return err
		}
	}
	if d.ProblemID == uuid.Nil || d.Trigger != rule.Disease {
		return nil
	}
	_, err := findVisibleProblem(ctx, problems, d.ProblemID, ownerID)
	return err
}

type ruleReader struct {
	names    applicationReader
	problems ProblemRepository
}

type ruleNames struct {
	*applicationNames
	scientific map[uuid.UUID]string
	problems   map[uuid.UUID]string
}

func (r *ruleReader) load(ctx context.Context, ownerID uuid.UUID, locale string, rules ...*rule.Rule) (*ruleNames, error) {
	names, err := r.names.names(ctx, ownerID, locale)
	if err != nil {
		return nil, err
	}
	out := &ruleNames{applicationNames: names, scientific: names.scientificNames(), problems: map[uuid.UUID]string{}}
	if !slices.ContainsFunc(rules, func(r *rule.Rule) bool { return r.Details().ProblemID != uuid.Nil }) {
		return out, nil
	}
	problems, err := r.problems.FindVisible(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	for _, p := range problems {
		out.problems[p.ID()] = p.Details().Names.For(locale)
	}
	return out, nil
}

func findOwnRule(ctx context.Context, rules RuleRepository, id, ownerID uuid.UUID) (*rule.Rule, error) {
	r, err := rules.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !r.OwnedBy(ownerID) {
		return nil, rule.ErrNotFound
	}
	return r, nil
}

func (n *applicationNames) scientificNames() map[uuid.UUID]string {
	names := make(map[uuid.UUID]string, len(n.byID))
	for id, s := range n.byID {
		names[id] = s.Details().ScientificName.String()
	}
	return names
}

func (n *ruleNames) ruleView(r *rule.Rule, only []uuid.UUID) RuleView {
	d := r.Details()
	var treeIDs []uuid.UUID
	for _, t := range n.all {
		if t.IsActive() && (len(only) == 0 || slices.Contains(only, t.ID())) && r.Matches(t.Details().SpeciesID, n.scientific) {
			treeIDs = append(treeIDs, t.ID())
		}
	}
	v := RuleView{
		ID: r.ID(), Trigger: d.Trigger.String(), Title: d.Title.String(), AllSpecies: d.AllSpecies, Species: n.refs(d.SpeciesIDs, n.species),
		Months: d.Months.List(), Products: n.productViews(d.Products), Method: d.Method.String(), Notes: d.Notes.String(), Trees: n.refs(treeIDs, n.trees),
	}
	if d.ReplacesID != uuid.Nil {
		v.Replaces = NamedRef{ID: d.ReplacesID, Name: n.productViews([]care.ProductDose{{ProductID: d.ReplacesID}}).Names()}
	}
	if d.ProblemID != uuid.Nil {
		v.Problem = NamedRef{ID: d.ProblemID, Name: n.problems[d.ProblemID]}
	}
	return v
}
