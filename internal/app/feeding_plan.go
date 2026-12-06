package app

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/google/uuid"
)

const (
	UnitPlan         = "plan"
	planUpcomingDays = 400
	maxPlanYears     = 30
	daysPerWeek      = 7
)

type PlanInput struct {
	Name     string
	PrepDay  string
	BottleMl string
}

type BottleInput struct {
	Products []ProductDoseInput
	Weeks    string
	Notes    string
}

type FeedingBottleView struct {
	ID        uuid.UUID
	Products  ProductDoses
	Weeks     []int
	WeeksText string
	Notes     string
	Recipe    *RecipeView
}

type PlanWeekView struct {
	Year          int
	Week          int
	From          string
	To            string
	On            string
	BottleID      uuid.UUID
	Products      ProductDoses
	State         string
	ApplicationID uuid.UUID
	Current       bool
}

type FeedingPlanView struct {
	ID         uuid.UUID
	Name       string
	PrepDay    int
	BottleMl   float64
	Bottles    []FeedingBottleView
	Year       int
	PrevYear   int
	NextYear   int
	Weeks      []PlanWeekView
	Agenda     *ScheduleView
	Paused     bool
	DoneWeeks  int
	TotalWeeks int
}

type CalendarWeekView struct {
	Week  int
	From  string
	To    string
	Month int
}

func YearWeeks(year int) []CalendarWeekView {
	weeks := make([]CalendarWeekView, 0, care.MaxPlanWeeks)
	for w := 1; w <= care.WeeksInYear(year); w++ {
		from := care.WeekStart(year, w)
		to := from.AddDays(daysPerWeek - 1)
		weeks = append(weeks, CalendarWeekView{Week: w, From: from.String(), To: to.String(), Month: int(to.Time().Month())})
	}
	return weeks
}

func (in *PlanInput) parse() (care.PlanName, time.Weekday, care.Dosing, error) {
	name, err := care.ParsePlanName(in.Name)
	if err != nil {
		return care.PlanName{}, 0, care.Dosing{}, err
	}
	day, err := strconv.Atoi(strings.TrimSpace(in.PrepDay))
	if err != nil || day < int(time.Sunday) || day > int(time.Saturday) {
		return care.PlanName{}, 0, care.Dosing{}, care.ErrInvalidPrepDay
	}
	ml, err := parseQuantity(in.BottleMl)
	if err != nil {
		return care.PlanName{}, 0, care.Dosing{}, err
	}
	dosing, err := care.NewBottle(ml)
	if err != nil {
		return care.PlanName{}, 0, care.Dosing{}, err
	}
	return name, time.Weekday(day), dosing, nil
}

func defaultPlanYear(p *care.FeedingPlan, today care.Date) int {
	if current, ok := p.Current(); ok {
		return current.Year
	}
	return max(care.WeekOf(today).Year, care.WeekOf(p.StartOn()).Year)
}

func (in *BottleInput) bottle(id uuid.UUID) (care.FeedingBottle, error) {
	products, err := parseProducts(in.Products)
	if err != nil {
		return care.FeedingBottle{}, err
	}
	weeks, err := ParseWeeks(in.Weeks)
	if err != nil {
		return care.FeedingBottle{}, err
	}
	notes, err := care.ParseNotes(in.Notes)
	if err != nil {
		return care.FeedingBottle{}, err
	}
	return care.FeedingBottle{ID: id, Products: products, Weeks: weeks, Notes: notes}, nil
}

func ParseWeeks(value string) ([]int, error) {
	var weeks []int
	for _, part := range strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ';' || r == ' ' }) {
		first, last, isRange := strings.Cut(part, "-")
		from, err := parseWeek(first)
		if err != nil {
			return nil, err
		}
		to := from
		if isRange {
			if to, err = parseWeek(last); err != nil || to < from {
				return nil, care.ErrInvalidWeek
			}
		}
		for w := from; w <= to; w++ {
			weeks = append(weeks, w)
		}
	}
	if len(weeks) == 0 {
		return nil, care.ErrNoWeeks
	}
	slices.Sort(weeks)
	return slices.Compact(weeks), nil
}

func parseWeek(value string) (int, error) {
	w, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || w < 1 || w > care.MaxPlanWeeks {
		return 0, care.ErrInvalidWeek
	}
	return w, nil
}

func FormatWeeks(weeks []int) string {
	parts := make([]string, 0, len(weeks))
	for i := 0; i < len(weeks); {
		j := i
		for j+1 < len(weeks) && weeks[j+1] == weeks[j]+1 {
			j++
		}
		switch {
		case j-i >= 2:
			parts = append(parts, strconv.Itoa(weeks[i])+"-"+strconv.Itoa(weeks[j]))
		case j > i:
			parts = append(parts, strconv.Itoa(weeks[i]), strconv.Itoa(weeks[j]))
		default:
			parts = append(parts, strconv.Itoa(weeks[i]))
		}
		i = j + 1
	}
	return strings.Join(parts, ", ")
}

func findOwnPlan(ctx context.Context, plans FeedingPlanRepository, id, ownerID uuid.UUID) (*care.FeedingPlan, error) {
	p, err := plans.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !p.OwnedBy(ownerID) {
		return nil, care.ErrPlanNotFound
	}
	return p, nil
}

type planChanger struct {
	users UserRepository
	plans FeedingPlanRepository
}

func (c *planChanger) change(ctx context.Context, id, ownerID uuid.UUID, at time.Time, apply func(p *care.FeedingPlan, now time.Time) error) error {
	p, err := findOwnPlan(ctx, c.plans, id, ownerID)
	if err != nil {
		return err
	}
	now, err := ownerNow(ctx, c.users, ownerID, at)
	if err != nil {
		return err
	}
	if err := apply(p, now); err != nil {
		return err
	}
	return c.plans.Update(ctx, p)
}

type planReader struct {
	names applicationReader
	plans FeedingPlanRepository
}

func (n *applicationNames) planView(p *care.FeedingPlan, year int) FeedingPlanView {
	first := care.WeekOf(p.StartOn()).Year
	if year == 0 {
		year = first
		if current, ok := p.Current(); ok {
			year = current.Year
		}
	}
	v := FeedingPlanView{
		ID: p.ID(), Name: p.Name().String(), PrepDay: int(p.PrepDay()), BottleMl: p.Dosing().BottleMl(),
		Year: year, Paused: p.Paused(), Agenda: n.planAgenda(p),
	}
	if year > first {
		v.PrevYear = year - 1
	}
	if year < first+maxPlanYears {
		v.NextYear = year + 1
	}
	bottles := map[uuid.UUID]ProductDoses{}
	for _, b := range p.Bottles() {
		bv := FeedingBottleView{ID: b.ID, Products: n.productViews(b.Products), Weeks: b.Weeks, WeeksText: FormatWeeks(b.Weeks), Notes: b.Notes.String()}
		recipe, err := p.Dosing().Recipe(b.Products)
		bv.Recipe = n.recipeView(&recipe, err == nil)
		bottles[b.ID] = bv.Products
		v.Bottles = append(v.Bottles, bv)
	}
	current, hasCurrent := p.Current()
	for _, w := range p.Weeks(year) {
		v.Weeks = append(v.Weeks, PlanWeekView{
			Year: w.Year, Week: w.Week, From: w.From.String(), To: w.From.AddDays(daysPerWeek - 1).String(), On: w.On.String(), BottleID: w.BottleID,
			Products: bottles[w.BottleID], State: string(w.State), ApplicationID: w.ApplicationID, Current: hasCurrent && w.YearWeek == current.YearWeek,
		})
		if w.State != care.WeekPending {
			v.DoneWeeks++
		}
	}
	v.TotalWeeks = len(v.Weeks)
	return v
}

func (n *applicationNames) planAgenda(p *care.FeedingPlan) *ScheduleView {
	current, ok := p.Current()
	if !ok {
		return nil
	}
	b, _ := p.Bottle(current.BottleID)
	details := care.Details{Products: b.Products, Method: care.Bottle, Dosing: p.Dosing()}
	v := ScheduleView{
		ID: p.ID(), Products: n.productViews(b.Products), Method: care.Bottle.String(), Notes: b.Notes.String(), Species: n.refs(n.activeSpecies(), n.species),
		Unit: UnitPlan, NextOn: current.On.String(), DueOn: p.DueOn().String(), PostponedTo: p.PostponedTo().String(),
		Plan: &PlanRef{ID: p.ID(), Name: p.Name().String(), Year: current.Year, Week: current.Week},
	}
	n.setTargets(&v, n.activeSpecies(), func(speciesID uuid.UUID) []uuid.UUID { return n.active[speciesID] })
	recipe, ok := details.Recipe()
	v.Recipe = n.recipeView(&recipe, ok)
	for _, w := range p.Occurrences(p.DueOn().AddDays(planUpcomingDays), UpcomingDates) {
		v.Upcoming = append(v.Upcoming, w.On.String())
	}
	return &v
}

func (n *applicationNames) activeSpecies() []uuid.UUID {
	var ids []uuid.UUID
	for _, t := range n.all {
		if id := t.Details().SpeciesID; t.IsActive() && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

func allActiveTrees(trees []*tree.Tree) (treeIDs, speciesIDs []uuid.UUID) {
	for _, t := range trees {
		if !t.IsActive() {
			continue
		}
		treeIDs = append(treeIDs, t.ID())
		if id := t.Details().SpeciesID; !slices.Contains(speciesIDs, id) {
			speciesIDs = append(speciesIDs, id)
		}
	}
	return treeIDs, speciesIDs
}
