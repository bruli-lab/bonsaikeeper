package care

import (
	"slices"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/google/uuid"
)

type Plan struct {
	Products []ProductDose
	Method   product.Method
	Dosing   Dosing
	Notes    Notes
}

func (p *Plan) Recipe() (Recipe, bool) {
	d := Details{Products: p.Products, Method: p.Method, Dosing: p.Dosing}
	return d.Recipe()
}

type ScheduleData struct {
	ID            uuid.UUID
	OwnerID       uuid.UUID
	Plan          Plan
	SpeciesIDs    []uuid.UUID
	CaseID        uuid.UUID
	TreeIDs       []uuid.UUID
	Repeat        Repeat
	StartOn       Date
	NextOn        Date
	PostponedTo   Date
	Postponements int
	Paused        bool
	RemindedAt    time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type Schedule struct {
	data ScheduleData
}

func NewSchedule(id, ownerID uuid.UUID, plan *Plan, speciesIDs []uuid.UUID, repeat Repeat, nextOn Date, now time.Time) (*Schedule, error) {
	if ownerID == uuid.Nil {
		return nil, ErrInvalidOwner
	}
	s := &Schedule{data: ScheduleData{ID: id, OwnerID: ownerID, CreatedAt: now}}
	if err := s.set(plan, speciesIDs, repeat, nextOn, now); err != nil {
		return nil, err
	}
	return s, nil
}

func NewStep(
	id, ownerID, caseID uuid.UUID, plan *Plan, speciesIDs, treeIDs []uuid.UUID, repeat Repeat, nextOn Date, now time.Time,
) (*Schedule, error) {
	if caseID == uuid.Nil {
		return nil, ErrInvalidCase
	}
	trees := uniqueIDs(treeIDs)
	if len(trees) == 0 {
		return nil, ErrNoTrees
	}
	s, err := NewSchedule(id, ownerID, plan, speciesIDs, repeat, nextOn, now)
	if err != nil {
		return nil, err
	}
	s.data.CaseID, s.data.TreeIDs = caseID, trees
	return s, nil
}

func RestoreSchedule(data *ScheduleData) *Schedule {
	d := *data
	d.SpeciesIDs = slices.Clone(data.SpeciesIDs)
	d.TreeIDs = slices.Clone(data.TreeIDs)
	d.Plan.Products = slices.Clone(data.Plan.Products)
	return &Schedule{data: d}
}

func (s *Schedule) ID() uuid.UUID { return s.data.ID }

func (s *Schedule) OwnerID() uuid.UUID { return s.data.OwnerID }

func (s *Schedule) OwnedBy(userID uuid.UUID) bool { return s.data.OwnerID == userID }

func (s *Schedule) Plan() Plan {
	p := s.data.Plan
	p.Products = slices.Clone(p.Products)
	return p
}

func (s *Schedule) SpeciesIDs() []uuid.UUID { return slices.Clone(s.data.SpeciesIDs) }

func (s *Schedule) CaseID() uuid.UUID { return s.data.CaseID }

func (s *Schedule) IsStep() bool { return s.data.CaseID != uuid.Nil }

func (s *Schedule) TreeIDs() []uuid.UUID { return slices.Clone(s.data.TreeIDs) }

func (s *Schedule) Repeat() Repeat { return s.data.Repeat }

func (s *Schedule) StartOn() Date { return s.data.StartOn }

func (s *Schedule) NextOn() Date { return s.data.NextOn }

func (s *Schedule) PostponedTo() Date { return s.data.PostponedTo }

func (s *Schedule) Postponements() int { return s.data.Postponements }

func (s *Schedule) Paused() bool { return s.data.Paused }

func (s *Schedule) RemindedAt() time.Time { return s.data.RemindedAt }

func (s *Schedule) CreatedAt() time.Time { return s.data.CreatedAt }

func (s *Schedule) UpdatedAt() time.Time { return s.data.UpdatedAt }

func (s *Schedule) DueOn() Date {
	if !s.data.PostponedTo.IsZero() {
		return s.data.PostponedTo
	}
	return s.data.NextOn
}

func (s *Schedule) Update(plan *Plan, speciesIDs []uuid.UUID, repeat Repeat, nextOn Date, now time.Time) error {
	previous := s.data
	keep := repeat == previous.Repeat && nextOn == s.DueOn()
	start := nextOn
	if keep {
		start = previous.StartOn
	}
	if err := s.set(plan, speciesIDs, repeat, start, now); err != nil {
		s.data = previous
		return err
	}
	if keep {
		s.data.NextOn, s.data.PostponedTo, s.data.Postponements = previous.NextOn, previous.PostponedTo, previous.Postponements
	}
	return nil
}

func (s *Schedule) UpdateStep(plan *Plan, speciesIDs, treeIDs []uuid.UUID, repeat Repeat, nextOn Date, now time.Time) error {
	if !s.IsStep() {
		return ErrInvalidCase
	}
	trees := uniqueIDs(treeIDs)
	if len(trees) == 0 {
		return ErrNoTrees
	}
	if err := s.Update(plan, speciesIDs, repeat, nextOn, now); err != nil {
		return err
	}
	s.data.TreeIDs = trees
	return nil
}

func (s *Schedule) Do(doneOn Date, now time.Time) (bool, error) {
	if doneOn.IsZero() {
		return false, ErrInvalidAppliedOn
	}
	s.data.UpdatedAt = now
	limit := s.data.NextOn
	if doneOn.After(limit) {
		limit = doneOn
	}
	next, ok := s.data.Repeat.after(s.data.StartOn, limit)
	if !ok {
		return true, nil
	}
	s.data.NextOn, s.data.PostponedTo, s.data.Postponements = next, Date{}, 0
	return false, nil
}

func (s *Schedule) Skip(on Date, now time.Time) (bool, error) {
	if due := s.DueOn(); due.After(on) {
		on = due
	}
	return s.Do(on, now)
}

const ReplaceDays = 7

func (s *Schedule) ReplaceableOn(productID uuid.UUID, on Date) bool {
	due := s.DueOn()
	return !s.data.Paused && !due.After(on.AddDays(ReplaceDays)) && !on.After(due.AddDays(ReplaceDays)) &&
		slices.ContainsFunc(s.data.Plan.Products, func(p ProductDose) bool { return p.ProductID == productID })
}

func (s *Schedule) Occurrences(until Date, limit int) []Date {
	due := s.DueOn()
	if s.data.Paused || limit < 1 || due.After(until) {
		return nil
	}
	out := []Date{due}
	last := s.data.NextOn
	if due.After(last) {
		last = due
	}
	for len(out) < limit {
		next, ok := s.data.Repeat.after(s.data.StartOn, last)
		if !ok || next.After(until) {
			break
		}
		out = append(out, next)
		last = next
	}
	return out
}

func (s *Schedule) Postpone(to Date, now time.Time) error {
	if to.IsZero() || to.Before(DateOf(now)) {
		return ErrInvalidNextOn
	}
	if to.After(s.DueOn()) {
		s.data.Postponements++
	}
	s.data.PostponedTo = to
	if to == s.data.NextOn {
		s.data.PostponedTo = Date{}
	}
	s.data.UpdatedAt = now
	return nil
}

func (s *Schedule) SetPaused(paused bool, now time.Time) {
	s.data.Paused, s.data.UpdatedAt = paused, now
}

func (s *Schedule) Details(appliedOn Date) Details {
	p := s.data.Plan
	return Details{Products: slices.Clone(p.Products), AppliedOn: appliedOn, Method: p.Method, Dosing: p.Dosing, Notes: p.Notes}
}

func (s *Schedule) set(plan *Plan, speciesIDs []uuid.UUID, repeat Repeat, nextOn Date, now time.Time) error {
	if err := validateProducts(plan.Products); err != nil {
		return err
	}
	if _, err := ParseMethod(plan.Method.String()); err != nil {
		return err
	}
	if err := validateDosing(plan.Method, plan.Dosing, plan.Products); err != nil {
		return err
	}
	if nextOn.IsZero() {
		return ErrInvalidNextOn
	}
	if err := repeat.Validate(nextOn); err != nil {
		return err
	}
	species := uniqueIDs(speciesIDs)
	if len(species) == 0 {
		return ErrInvalidSpecies
	}
	s.data.Plan, s.data.SpeciesIDs, s.data.Repeat = *plan, species, repeat
	s.data.Plan.Products = slices.Clone(plan.Products)
	if !UsesDosing(plan.Method) {
		s.data.Plan.Dosing = Dosing{}
	}
	s.data.StartOn, s.data.NextOn, s.data.PostponedTo, s.data.Postponements = nextOn, nextOn, Date{}, 0
	s.data.UpdatedAt = now
	return nil
}

func (s *Schedule) ReminderSlot(now time.Time, at time.Duration) (slot time.Time, due bool) {
	if s.data.Paused {
		return time.Time{}, false
	}
	return ReminderSlot(s.DueOn(), s.data.RemindedAt, now, at)
}

func ReminderSlot(dueOn Date, remindedAt, now time.Time, at time.Duration) (slot time.Time, due bool) {
	slot = atTime(DateOf(now), at, now.Location())
	if slot.After(now) {
		slot = atTime(DateOf(now).AddDays(-1), at, now.Location())
	}
	first := atTime(dueOn, at, now.Location())
	if slot.Before(first) || !remindedAt.Before(first) {
		return time.Time{}, false
	}
	return slot, true
}

func (s *Schedule) MarkReminded(at time.Time) {
	s.data.RemindedAt = at
}

func atTime(d Date, offset time.Duration, loc *time.Location) time.Time {
	t := d.Time()
	return time.Date(t.Year(), t.Month(), t.Day(), int(offset/time.Hour), int(offset%time.Hour/time.Minute), int(offset%time.Minute/time.Second), 0, loc)
}
