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
}

func (in *RuleInput) details() (rule.Details, error) {
	var (
		d   = rule.Details{AllSpecies: in.AllSpecies, SpeciesIDs: in.SpeciesIDs}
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

func (n *applicationNames) ruleView(r *rule.Rule, scientific map[uuid.UUID]string, only []uuid.UUID) RuleView {
	d := r.Details()
	var treeIDs []uuid.UUID
	for _, t := range n.all {
		if t.IsActive() && (len(only) == 0 || slices.Contains(only, t.ID())) && r.Matches(t.Details().SpeciesID, scientific) {
			treeIDs = append(treeIDs, t.ID())
		}
	}
	return RuleView{
		ID: r.ID(), Trigger: d.Trigger.String(), Title: d.Title.String(), AllSpecies: d.AllSpecies, Species: n.refs(d.SpeciesIDs, n.species),
		Months: d.Months.List(), Products: n.productViews(d.Products), Method: d.Method.String(), Notes: d.Notes.String(), Trees: n.refs(treeIDs, n.trees),
	}
}
