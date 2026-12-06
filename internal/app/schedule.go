package app

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/google/uuid"
)

type ScheduleInput struct {
	Products []ProductDoseInput
	Method   string
	Dosing   DosingInput
	Notes    string
	NextOn   string
	Repeat   RepeatInput
}

type RepeatInput struct {
	Unit      string
	Every     int
	Weekdays  []int
	MonthBy   string
	EndsOn    string
	Count     int
	SeasonEnd string
}

type ScheduleView struct {
	ID          uuid.UUID
	Products    ProductDoses
	Method      string
	Recipe      *RecipeView
	Notes       string
	Species     []NamedRef
	Trees       []NamedRef
	TreeGroups  []TreeGroup
	Unit        string
	Every       int
	Weekdays    []int
	MonthBy     string
	EndsOn      string
	Count       int
	SeasonEnd   string
	StartOn     string
	NextOn      string
	DueOn       string
	PostponedTo string
	Paused      bool
	Upcoming    []string
	CaseID      uuid.UUID
	Plan        *PlanRef
}

type PlanRef struct {
	ID   uuid.UUID
	Name string
	Year int
	Week int
}

type TreeGroup struct {
	Species NamedRef
	Trees   []NamedRef
}

type schedulePlan struct {
	plan   care.Plan
	repeat care.Repeat
	nextOn care.Date
}

func (in *ScheduleInput) parse() (schedulePlan, error) {
	products, err := parseProducts(in.Products)
	if err != nil {
		return schedulePlan{}, err
	}
	method, err := care.ParseMethod(in.Method)
	if err != nil {
		return schedulePlan{}, err
	}
	dosing, err := in.Dosing.forMethod(method)
	if err != nil {
		return schedulePlan{}, err
	}
	notes, err := care.ParseNotes(in.Notes)
	if err != nil {
		return schedulePlan{}, err
	}
	repeat, err := in.Repeat.repeat()
	if err != nil {
		return schedulePlan{}, err
	}
	nextOn, err := care.ParseDate(in.NextOn)
	if err != nil {
		return schedulePlan{}, care.ErrInvalidNextOn
	}
	return schedulePlan{plan: care.Plan{Products: products, Method: method, Dosing: dosing, Notes: notes}, repeat: repeat, nextOn: nextOn}, nil
}

func (in *RepeatInput) repeat() (care.Repeat, error) {
	spec := care.RepeatSpec{Unit: in.Unit, Every: in.Every, MonthBy: in.MonthBy, Count: in.Count}
	for _, wd := range in.Weekdays {
		spec.Weekdays = append(spec.Weekdays, time.Weekday(wd))
	}
	if in.EndsOn != "" {
		endsOn, err := care.ParseDate(in.EndsOn)
		if err != nil {
			return care.Repeat{}, care.ErrInvalidRepeatEnd
		}
		spec.EndsOn = endsOn
	}
	if in.SeasonEnd != "" {
		seasonEnd, err := care.ParseDate(in.SeasonEnd)
		if err != nil {
			return care.Repeat{}, care.ErrInvalidRepeatEnd
		}
		spec.SeasonEnd = care.MonthDayOf(seasonEnd)
	}
	return care.NewRepeat(&spec)
}

type scheduleWriter struct {
	users     UserRepository
	products  ProductRepository
	trees     TreeRepository
	cases     CaseRepository
	schedules ScheduleRepository
}

func (w *scheduleWriter) stepSpecies(ctx context.Context, ownerID, caseID uuid.UUID, treeIDs []uuid.UUID) ([]uuid.UUID, error) {
	c, err := findOwnCase(ctx, w.cases, caseID, ownerID)
	if err != nil {
		return nil, err
	}
	if !c.IsOpen() {
		return nil, health.ErrCaseClosed
	}
	trees, err := w.trees.FindByOwner(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	var speciesIDs []uuid.UUID
	for _, id := range treeIDs {
		at := slices.IndexFunc(trees, func(t *tree.Tree) bool { return t.ID() == id })
		if at < 0 || !c.Includes(id) {
			return nil, health.ErrTreeNotInCase
		}
		if sp := trees[at].Details().SpeciesID; !slices.Contains(speciesIDs, sp) {
			speciesIDs = append(speciesIDs, sp)
		}
	}
	return speciesIDs, nil
}

func (w *scheduleWriter) prepare(ctx context.Context, ownerID uuid.UUID, input *ScheduleInput, at time.Time) (schedulePlan, time.Time, error) {
	parsed, err := input.parse()
	if err != nil {
		return schedulePlan{}, time.Time{}, err
	}
	now, err := ownerNow(ctx, w.users, ownerID, at)
	if err != nil {
		return schedulePlan{}, time.Time{}, err
	}
	if err := checkVisibleProducts(ctx, w.products, ownerID, parsed.plan.Products); err != nil {
		return schedulePlan{}, time.Time{}, err
	}
	return parsed, now, nil
}

func findOwnSchedule(ctx context.Context, schedules ScheduleRepository, id, ownerID uuid.UUID) (*care.Schedule, error) {
	s, err := schedules.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !s.OwnedBy(ownerID) {
		return nil, care.ErrScheduleNotFound
	}
	return s, nil
}

type scheduleReader struct {
	names     applicationReader
	schedules ScheduleRepository
}

func (r *scheduleReader) load(ctx context.Context, ownerID uuid.UUID, locale string) (*applicationNames, error) {
	return r.names.names(ctx, ownerID, locale)
}

func (n *applicationNames) scheduleView(s *care.Schedule) ScheduleView {
	p := s.Plan()
	r := s.Repeat()
	v := ScheduleView{
		ID: s.ID(), Products: n.productViews(p.Products), Method: p.Method.String(), Notes: p.Notes.String(),
		Species: n.refs(s.SpeciesIDs(), n.species), Unit: r.Unit().String(), Every: r.Every(), MonthBy: r.MonthBy().String(),
		EndsOn: r.EndsOn().String(), Count: r.Count(), SeasonEnd: r.SeasonEndAfter(s.NextOn()).String(), StartOn: s.StartOn().String(),
		NextOn: s.NextOn().String(), DueOn: s.DueOn().String(), PostponedTo: s.PostponedTo().String(), Paused: s.Paused(),
	}
	for _, wd := range r.Weekdays(s.StartOn()) {
		v.Weekdays = append(v.Weekdays, int(wd))
	}
	v.CaseID = s.CaseID()
	targets := func(speciesID uuid.UUID) []uuid.UUID {
		active := n.active[speciesID]
		if !s.IsStep() {
			return active
		}
		return slices.DeleteFunc(slices.Clone(active), func(id uuid.UUID) bool { return !slices.Contains(s.TreeIDs(), id) })
	}
	n.setTargets(&v, s.SpeciesIDs(), targets)
	recipe, ok := p.Recipe()
	v.Recipe = n.recipeView(&recipe, ok)
	return v
}

func (n *applicationNames) setTargets(v *ScheduleView, speciesIDs []uuid.UUID, targets func(speciesID uuid.UUID) []uuid.UUID) {
	treeIDs := make([]uuid.UUID, 0, len(speciesIDs))
	for _, id := range speciesIDs {
		treeIDs = append(treeIDs, targets(id)...)
	}
	v.Trees = n.refs(treeIDs, n.trees)
	for _, sp := range v.Species {
		if trees := n.refs(targets(sp.ID), n.trees); len(trees) > 0 {
			v.TreeGroups = append(v.TreeGroups, TreeGroup{Species: sp, Trees: trees})
		}
	}
}

func (n *applicationNames) sortSchedules(views []ScheduleView) {
	slices.SortFunc(views, func(a, b ScheduleView) int {
		switch {
		case a.Paused != b.Paused:
			if a.Paused {
				return 1
			}
			return -1
		case a.DueOn != b.DueOn:
			return strings.Compare(a.DueOn, b.DueOn)
		}
		return n.collator.CompareString(a.Products.Names(), b.Products.Names())
	})
}
