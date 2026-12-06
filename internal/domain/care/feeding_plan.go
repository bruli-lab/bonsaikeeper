package care

import (
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	MaxPlanWeeks      = 53
	MaxPlanNameLength = 80
	daysPerWeek       = 7
	planYearsAhead    = 7
)

type WeekTakenError struct {
	Week int
}

func (e WeekTakenError) Error() string { return "the week already has another bottle" }

func (e WeekTakenError) Is(target error) bool { return target == ErrWeekTaken }

type PlanName struct{ value string }

func ParsePlanName(value string) (PlanName, error) {
	value = strings.Join(strings.Fields(value), " ")
	if value == "" || !utf8.ValidString(value) || utf8.RuneCountInString(value) > MaxPlanNameLength || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return PlanName{}, ErrInvalidPlanName
	}
	return PlanName{value: value}, nil
}

func (n PlanName) String() string { return n.value }

type FeedingBottle struct {
	ID       uuid.UUID
	Products []ProductDose
	Weeks    []int
	Notes    Notes
}

func (b *FeedingBottle) clone() FeedingBottle {
	c := *b
	c.Products = slices.Clone(b.Products)
	c.Weeks = slices.Clone(b.Weeks)
	return c
}

type WeekState string

const (
	WeekPending WeekState = "pending"
	WeekDone    WeekState = "done"
	WeekSkipped WeekState = "skipped"
)

type YearWeek struct {
	Year int
	Week int
}

func (w YearWeek) Compare(other YearWeek) int {
	if w.Year != other.Year {
		return w.Year - other.Year
	}
	return w.Week - other.Week
}

func firstMonday(year int) Date {
	jan1 := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
	return DateOf(jan1).AddDays(-weekdayOffset(jan1.Weekday()))
}

func weekdayOffset(day time.Weekday) int { return (int(day) + daysPerWeek - 1) % daysPerWeek }

func WeekStart(year, week int) Date { return firstMonday(year).AddDays(daysPerWeek * (week - 1)) }

func WeeksInYear(year int) int {
	return int(firstMonday(year+1).Time().Sub(firstMonday(year).Time()).Hours()) / 24 / daysPerWeek
}

func WeekOf(d Date) YearWeek {
	year := d.Time().Year()
	if next := firstMonday(year + 1); !d.Before(next) {
		return YearWeek{Year: year + 1, Week: 1}
	}
	return YearWeek{Year: year, Week: int(d.Time().Sub(firstMonday(year).Time()).Hours())/24/daysPerWeek + 1}
}

type WeekMark struct {
	YearWeek
	State         WeekState
	ApplicationID uuid.UUID
}

type PlanWeek struct {
	YearWeek
	From          Date
	On            Date
	BottleID      uuid.UUID
	State         WeekState
	ApplicationID uuid.UUID
}

type FeedingPlanData struct {
	ID          uuid.UUID
	OwnerID     uuid.UUID
	Name        PlanName
	PrepDay     time.Weekday
	StartOn     Date
	Dosing      Dosing
	Bottles     []FeedingBottle
	Marks       []WeekMark
	PostponedTo Date
	Paused      bool
	RemindedAt  time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type FeedingPlan struct {
	data FeedingPlanData
}

func NewFeedingPlan(id, ownerID uuid.UUID, name PlanName, prepDay time.Weekday, dosing Dosing, now time.Time) (*FeedingPlan, error) {
	if ownerID == uuid.Nil {
		return nil, ErrInvalidOwner
	}
	week := WeekOf(DateOf(now))
	p := &FeedingPlan{data: FeedingPlanData{ID: id, OwnerID: ownerID, StartOn: WeekStart(week.Year, week.Week), PrepDay: prepDay, CreatedAt: now}}
	if err := p.Update(name, prepDay, dosing, now); err != nil {
		return nil, err
	}
	return p, nil
}

func RestoreFeedingPlan(data *FeedingPlanData) *FeedingPlan {
	d := *data
	d.Bottles = make([]FeedingBottle, 0, len(data.Bottles))
	for i := range data.Bottles {
		d.Bottles = append(d.Bottles, data.Bottles[i].clone())
	}
	d.Marks = slices.Clone(data.Marks)
	return &FeedingPlan{data: d}
}

func (p *FeedingPlan) ID() uuid.UUID { return p.data.ID }

func (p *FeedingPlan) OwnerID() uuid.UUID { return p.data.OwnerID }

func (p *FeedingPlan) OwnedBy(userID uuid.UUID) bool { return p.data.OwnerID == userID }

func (p *FeedingPlan) Name() PlanName { return p.data.Name }

func (p *FeedingPlan) PrepDay() time.Weekday { return p.data.PrepDay }

func (p *FeedingPlan) StartOn() Date { return p.data.StartOn }

func (p *FeedingPlan) Dosing() Dosing { return p.data.Dosing }

func (p *FeedingPlan) Marks() []WeekMark { return slices.Clone(p.data.Marks) }

func (p *FeedingPlan) PostponedTo() Date { return p.data.PostponedTo }

func (p *FeedingPlan) Paused() bool { return p.data.Paused }

func (p *FeedingPlan) RemindedAt() time.Time { return p.data.RemindedAt }

func (p *FeedingPlan) CreatedAt() time.Time { return p.data.CreatedAt }

func (p *FeedingPlan) UpdatedAt() time.Time { return p.data.UpdatedAt }

func (p *FeedingPlan) Bottles() []FeedingBottle {
	out := make([]FeedingBottle, 0, len(p.data.Bottles))
	for i := range p.data.Bottles {
		out = append(out, p.data.Bottles[i].clone())
	}
	return out
}

func (p *FeedingPlan) Bottle(id uuid.UUID) (FeedingBottle, bool) {
	at := slices.IndexFunc(p.data.Bottles, func(b FeedingBottle) bool { return b.ID == id })
	if at < 0 {
		return FeedingBottle{}, false
	}
	return p.data.Bottles[at].clone(), true
}

func (p *FeedingPlan) Update(name PlanName, prepDay time.Weekday, dosing Dosing, now time.Time) error {
	if name.String() == "" {
		return ErrInvalidPlanName
	}
	if prepDay < time.Sunday || prepDay > time.Saturday {
		return ErrInvalidPrepDay
	}
	if !dosing.IsBottle() {
		return ErrInvalidDosing
	}
	for i := range p.data.Bottles {
		if _, err := dosing.Recipe(p.data.Bottles[i].Products); err != nil {
			return err
		}
	}
	if prepDay != p.data.PrepDay {
		p.data.PostponedTo = Date{}
	}
	p.data.Name, p.data.PrepDay, p.data.Dosing, p.data.UpdatedAt = name, prepDay, dosing, now
	return nil
}

func (p *FeedingPlan) SetPaused(paused bool, now time.Time) {
	p.data.Paused, p.data.PostponedTo, p.data.UpdatedAt = paused, Date{}, now
}

func (p *FeedingPlan) SaveBottle(bottle *FeedingBottle, now time.Time) error {
	if bottle.ID == uuid.Nil {
		return ErrBottleNotFound
	}
	if err := validateProducts(bottle.Products); err != nil {
		return err
	}
	if _, err := p.data.Dosing.Recipe(bottle.Products); err != nil {
		return err
	}
	weeks, err := p.freeWeeks(bottle)
	if err != nil {
		return err
	}
	saved := bottle.clone()
	saved.Weeks = weeks
	before, _ := p.Current()
	at := slices.IndexFunc(p.data.Bottles, func(b FeedingBottle) bool { return b.ID == bottle.ID })
	if at < 0 {
		p.data.Bottles = append(p.data.Bottles, saved)
	} else {
		p.data.Bottles[at] = saved
	}
	p.keepPostponed(before.YearWeek, now)
	return nil
}

func (p *FeedingPlan) freeWeeks(bottle *FeedingBottle) ([]int, error) {
	weeks := slices.Clone(bottle.Weeks)
	slices.Sort(weeks)
	weeks = slices.Compact(weeks)
	if len(weeks) == 0 {
		return nil, ErrNoWeeks
	}
	for _, w := range weeks {
		if w < 1 || w > MaxPlanWeeks {
			return nil, ErrInvalidWeek
		}
		for i := range p.data.Bottles {
			if p.data.Bottles[i].ID != bottle.ID && slices.Contains(p.data.Bottles[i].Weeks, w) {
				return nil, WeekTakenError{Week: w}
			}
		}
	}
	return weeks, nil
}

func (p *FeedingPlan) DeleteBottle(id uuid.UUID, now time.Time) error {
	at := slices.IndexFunc(p.data.Bottles, func(b FeedingBottle) bool { return b.ID == id })
	if at < 0 {
		return ErrBottleNotFound
	}
	before, _ := p.Current()
	p.data.Bottles = slices.Delete(p.data.Bottles, at, at+1)
	p.keepPostponed(before.YearWeek, now)
	return nil
}

func (p *FeedingPlan) keepPostponed(before YearWeek, now time.Time) {
	if after, ok := p.Current(); !ok || after.YearWeek != before {
		p.data.PostponedTo = Date{}
	}
	p.data.UpdatedAt = now
}

func (p *FeedingPlan) WeekOn(w YearWeek) Date {
	return WeekStart(w.Year, w.Week).AddDays(weekdayOffset(p.data.PrepDay))
}

func (p *FeedingPlan) mark(w YearWeek) (WeekMark, bool) {
	at := slices.IndexFunc(p.data.Marks, func(m WeekMark) bool { return m.YearWeek == w })
	if at < 0 {
		return WeekMark{YearWeek: w, State: WeekPending}, false
	}
	return p.data.Marks[at], true
}

func (p *FeedingPlan) Weeks(year int) []PlanWeek {
	var weeks []PlanWeek
	last := WeeksInYear(year)
	for i := range p.data.Bottles {
		for _, w := range p.data.Bottles[i].Weeks {
			yw := YearWeek{Year: year, Week: w}
			from := WeekStart(year, w)
			if w > last || from.Before(p.data.StartOn) {
				continue
			}
			m, _ := p.mark(yw)
			weeks = append(weeks, PlanWeek{
				YearWeek: yw, From: from, On: p.WeekOn(yw), BottleID: p.data.Bottles[i].ID, State: m.State, ApplicationID: m.ApplicationID,
			})
		}
	}
	slices.SortFunc(weeks, func(a, b PlanWeek) int { return a.Week - b.Week })
	return weeks
}

func (p *FeedingPlan) lastYear() int {
	last := p.data.StartOn.Time().Year()
	for _, m := range p.data.Marks {
		last = max(last, m.Year)
	}
	return last + planYearsAhead
}

func (p *FeedingPlan) pendingWeeks(yield func(PlanWeek) bool) {
	if p.data.Paused || len(p.data.Bottles) == 0 {
		return
	}
	for year := WeekOf(p.data.StartOn).Year; year <= p.lastYear(); year++ {
		for _, w := range p.Weeks(year) {
			if w.State == WeekPending && !yield(w) {
				return
			}
		}
	}
}

func (p *FeedingPlan) Current() (PlanWeek, bool) {
	for w := range p.pendingWeeks {
		return w, true
	}
	return PlanWeek{}, false
}

func (p *FeedingPlan) DueOn() Date {
	current, ok := p.Current()
	if !ok {
		return Date{}
	}
	if !p.data.PostponedTo.IsZero() {
		return p.data.PostponedTo
	}
	return current.On
}

func (p *FeedingPlan) ReminderSlot(now time.Time, at time.Duration) (slot time.Time, due bool) {
	dueOn := p.DueOn()
	if dueOn.IsZero() {
		return time.Time{}, false
	}
	return ReminderSlot(dueOn, p.data.RemindedAt, now, at)
}

func (p *FeedingPlan) MarkReminded(at time.Time) { p.data.RemindedAt = at }

func (p *FeedingPlan) Occurrences(until Date, limit int) []PlanWeek {
	var out []PlanWeek
	if limit < 1 {
		return nil
	}
	for w := range p.pendingWeeks {
		if len(out) == 0 {
			w.On = p.DueOn()
		}
		if len(out) >= limit || w.On.After(until) {
			break
		}
		out = append(out, w)
	}
	return out
}

func (p *FeedingPlan) pending(w YearWeek) (PlanWeek, error) {
	for _, pw := range p.Weeks(w.Year) {
		if pw.YearWeek == w {
			if pw.State != WeekPending {
				return PlanWeek{}, ErrWeekNotPending
			}
			return pw, nil
		}
	}
	return PlanWeek{}, ErrWeekNotPending
}

func (p *FeedingPlan) Details(w YearWeek, appliedOn Date) (Details, error) {
	pw, err := p.pending(w)
	if err != nil {
		return Details{}, err
	}
	if appliedOn.IsZero() {
		return Details{}, ErrInvalidAppliedOn
	}
	b, _ := p.Bottle(pw.BottleID)
	return Details{Products: b.Products, AppliedOn: appliedOn, Method: Bottle, Dosing: p.data.Dosing, Notes: b.Notes}, nil
}

func (p *FeedingPlan) Do(w YearWeek, applicationID uuid.UUID, now time.Time) error {
	if _, err := p.pending(w); err != nil {
		return err
	}
	p.setMark(WeekMark{YearWeek: w, State: WeekDone, ApplicationID: applicationID}, now)
	return nil
}

func (p *FeedingPlan) Skip(w YearWeek, now time.Time) error {
	if _, err := p.pending(w); err != nil {
		return err
	}
	p.setMark(WeekMark{YearWeek: w, State: WeekSkipped}, now)
	return nil
}

func (p *FeedingPlan) Unskip(w YearWeek, now time.Time) error {
	m, found := p.mark(w)
	if !found || m.State != WeekSkipped {
		return ErrWeekNotPending
	}
	p.data.Marks = slices.DeleteFunc(p.data.Marks, func(m WeekMark) bool { return m.YearWeek == w })
	if current, ok := p.Current(); ok && current.YearWeek == w {
		p.data.PostponedTo = Date{}
	}
	p.data.UpdatedAt = now
	return nil
}

func (p *FeedingPlan) setMark(m WeekMark, now time.Time) {
	if current, ok := p.Current(); ok && current.YearWeek == m.YearWeek {
		p.data.PostponedTo = Date{}
	}
	p.data.Marks = slices.DeleteFunc(p.data.Marks, func(other WeekMark) bool { return other.YearWeek == m.YearWeek })
	p.data.Marks = append(p.data.Marks, m)
	slices.SortFunc(p.data.Marks, func(a, b WeekMark) int { return a.Compare(b.YearWeek) })
	p.data.UpdatedAt = now
}

func (p *FeedingPlan) Postpone(to Date, now time.Time) error {
	current, ok := p.Current()
	if !ok {
		return ErrWeekNotPending
	}
	if to.IsZero() || to.Before(DateOf(now)) {
		return ErrInvalidNextOn
	}
	p.data.PostponedTo = to
	if to == current.On {
		p.data.PostponedTo = Date{}
	}
	p.data.UpdatedAt = now
	return nil
}
