package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/google/uuid"
)

type WorkInput struct {
	TreeIDs []uuid.UUID
	Kind    string
	On      string
	Notes   string
	Yearly  bool
}

type WorkView struct {
	ID         uuid.UUID
	Trees      []NamedRef
	DoneTrees  []NamedRef
	CaseID     uuid.UUID
	Kind       string
	On         string
	Notes      string
	Planned    bool
	Yearly     bool
	YearlyOn   string
	TemplateID uuid.UUID
}

func (in *WorkInput) details() (work.Details, error) {
	kind, err := work.ParseKind(in.Kind)
	if err != nil {
		return work.Details{}, err
	}
	notes, err := work.ParseNotes(in.Notes)
	if err != nil {
		return work.Details{}, err
	}
	on, err := care.ParseDate(in.On)
	if err != nil {
		return work.Details{}, err
	}
	return work.Details{Kind: kind, On: on, Notes: notes}, nil
}

type workWriter struct {
	users   UserRepository
	trees   TreeRepository
	cases   CaseRepository
	works   WorkRepository
	planned PlannedWorkRepository
}

func (w *workWriter) checkCase(ctx context.Context, caseID, ownerID uuid.UUID, treeIDs []uuid.UUID) error {
	if caseID == uuid.Nil {
		return nil
	}
	c, err := findOwnCase(ctx, w.cases, caseID, ownerID)
	if err != nil {
		return err
	}
	if !c.IsOpen() {
		return health.ErrCaseClosed
	}
	for _, treeID := range treeIDs {
		if !c.Includes(treeID) {
			return health.ErrTreeNotInCase
		}
	}
	return nil
}

func (w *workWriter) ownTrees(ctx context.Context, treeIDs []uuid.UUID, ownerID uuid.UUID, active bool) error {
	if len(treeIDs) == 0 {
		return work.ErrNoTrees
	}
	for _, treeID := range treeIDs {
		t, err := w.ownTree(ctx, treeID, ownerID)
		if err != nil {
			return err
		}
		if active && !t.IsActive() {
			return work.ErrInactiveTree
		}
	}
	return nil
}

func uniqueTrees(treeIDs []uuid.UUID) []uuid.UUID {
	unique := make([]uuid.UUID, 0, len(treeIDs))
	for _, id := range treeIDs {
		if !slices.Contains(unique, id) {
			unique = append(unique, id)
		}
	}
	return unique
}

func (w *workWriter) today(ctx context.Context, ownerID uuid.UUID, at time.Time) (care.Date, time.Time, error) {
	now, err := ownerNow(ctx, w.users, ownerID, at)
	if err != nil {
		return care.Date{}, time.Time{}, err
	}
	return care.DateOf(now), now, nil
}

func (w *workWriter) ownTree(ctx context.Context, treeID, ownerID uuid.UUID) (*tree.Tree, error) {
	t, err := findOwnTree(ctx, w.trees, treeID, ownerID)
	if errors.Is(err, tree.ErrNotFound) {
		return nil, work.ErrInvalidTree
	}
	return t, err
}

func (in *WorkInput) parse(onErr error) (work.Details, error) {
	details, err := in.details()
	if errors.Is(err, care.ErrInvalidAppliedOn) {
		return work.Details{}, onErr
	}
	return details, err
}

func findOwnWork(ctx context.Context, works WorkRepository, id, ownerID uuid.UUID) (*work.Work, error) {
	w, err := works.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !w.OwnedBy(ownerID) {
		return nil, work.ErrNotFound
	}
	return w, nil
}

func findOwnPlanned(ctx context.Context, planned PlannedWorkRepository, id, ownerID uuid.UUID) (*work.Planned, error) {
	p, err := planned.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !p.OwnedBy(ownerID) {
		return nil, work.ErrPlannedNotFound
	}
	return p, nil
}

func treeNames(ctx context.Context, trees TreeRepository, ownerID uuid.UUID) (map[uuid.UUID]string, error) {
	all, err := trees.FindByOwner(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	names := make(map[uuid.UUID]string, len(all))
	for _, t := range all {
		names[t.ID()] = t.Details().Name.String()
	}
	return names, nil
}

func newWorkView(id uuid.UUID, treeIDs []uuid.UUID, caseID uuid.UUID, d *work.Details, names map[uuid.UUID]string, planned bool) WorkView {
	return WorkView{
		ID: id, Trees: namedTrees(treeIDs, names), CaseID: caseID, Kind: d.Kind.String(), On: d.On.String(), Notes: d.Notes.String(),
		Planned: planned,
	}
}

func namedTrees(treeIDs []uuid.UUID, names map[uuid.UUID]string) []NamedRef {
	trees := make([]NamedRef, 0, len(treeIDs))
	for _, treeID := range treeIDs {
		trees = append(trees, NamedRef{ID: treeID, Name: names[treeID]})
	}
	slices.SortStableFunc(trees, func(a, b NamedRef) int { return strings.Compare(a.Name, b.Name) })
	return trees
}

func (v *WorkView) Includes(treeID uuid.UUID) bool {
	return slices.ContainsFunc(v.Trees, func(t NamedRef) bool { return t.ID == treeID })
}

func (v *WorkView) TreeNames() string {
	names := make([]string, 0, len(v.Trees))
	for _, t := range v.Trees {
		names = append(names, t.Name)
	}
	return strings.Join(names, ", ")
}

func workViewOf(w *work.Work, names map[uuid.UUID]string) WorkView {
	d := w.Details()
	return newWorkView(w.ID(), []uuid.UUID{w.TreeID()}, w.CaseID(), &d, names, false)
}

func plannedViewOf(p *work.Planned, names map[uuid.UUID]string) WorkView {
	d := p.Details()
	v := newWorkView(p.ID(), p.PendingTreeIDs(), p.CaseID(), &d, names, true)
	if done := p.DoneTreeIDs(); len(done) > 0 {
		v.DoneTrees = namedTrees(done, names)
	}
	v.Yearly, v.TemplateID = p.IsYearly(), p.TemplateID()
	if v.Yearly {
		v.YearlyOn = p.Yearly().String()
	}
	return v
}
