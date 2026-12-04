package care

import (
	"slices"
	"time"
)

type Unit string

const (
	Once   Unit = "once"
	Days   Unit = "day"
	Weeks  Unit = "week"
	Months Unit = "month"
	Years  Unit = "year"

	MaxEvery = 99
	MaxCount = 999
)

var Units = []Unit{Days, Weeks, Months, Years}

func (u Unit) String() string { return string(u) }

type MonthBy string

const (
	ByDay         MonthBy = "day"
	ByWeekday     MonthBy = "weekday"
	ByLastWeekday MonthBy = "last_weekday"
)

var MonthModes = []MonthBy{ByDay, ByWeekday, ByLastWeekday}

func (m MonthBy) String() string { return string(m) }

type RepeatSpec struct {
	Unit      string
	Every     int
	Weekdays  []time.Weekday
	MonthBy   string
	EndsOn    Date
	Count     int
	SeasonEnd MonthDay
}

type Repeat struct {
	unit      Unit
	monthBy   MonthBy
	endsOn    Date
	every     int16
	count     int16
	weekdays  uint8
	seasonEnd MonthDay
}

func NewRepeat(spec *RepeatSpec) (Repeat, error) {
	unit := Unit(spec.Unit)
	if unit == Once {
		return Repeat{unit: Once}, nil
	}
	if !slices.Contains(Units, unit) || spec.Every < 1 || spec.Every > MaxEvery {
		return Repeat{}, ErrInvalidRepeat
	}
	if spec.Count < 0 || spec.Count > MaxCount || (spec.Count > 0 && !spec.EndsOn.IsZero()) {
		return Repeat{}, ErrInvalidRepeatEnd
	}
	weekdays, err := weekdayMask(unit, spec.Weekdays)
	if err != nil {
		return Repeat{}, err
	}
	monthBy, err := monthMode(unit, MonthBy(spec.MonthBy))
	if err != nil {
		return Repeat{}, err
	}
	if err := checkSeason(unit, weekdays, spec); err != nil {
		return Repeat{}, err
	}
	return Repeat{
		unit: unit, monthBy: monthBy, endsOn: spec.EndsOn, every: int16(spec.Every), count: int16(spec.Count), weekdays: weekdays, seasonEnd: spec.SeasonEnd,
	}, nil
}

func checkSeason(unit Unit, weekdays uint8, spec *RepeatSpec) error {
	if !spec.SeasonEnd.IsZero() && (unit == Years || weekdays != 0 || spec.Count > 0 || !spec.EndsOn.IsZero()) {
		return ErrInvalidRepeatEnd
	}
	return nil
}

func weekdayMask(unit Unit, weekdays []time.Weekday) (uint8, error) {
	if len(weekdays) > 0 && unit != Weeks {
		return 0, ErrInvalidRepeat
	}
	var mask uint8
	for _, wd := range weekdays {
		if wd < time.Sunday || wd > time.Saturday {
			return 0, ErrInvalidRepeat
		}
		mask |= 1 << wd
	}
	return mask, nil
}

func monthMode(unit Unit, monthBy MonthBy) (MonthBy, error) {
	switch {
	case unit == Months && monthBy == "":
		return ByDay, nil
	case unit == Months && slices.Contains(MonthModes, monthBy):
		return monthBy, nil
	case monthBy != "":
		return "", ErrInvalidRepeat
	}
	return "", nil
}

func (r Repeat) Unit() Unit { return r.unit }

func (r Repeat) Every() int { return int(r.every) }

func (r Repeat) MonthBy() MonthBy { return r.monthBy }

func (r Repeat) EndsOn() Date { return r.endsOn }

func (r Repeat) Count() int { return int(r.count) }

func (r Repeat) IsOnce() bool { return r.unit == Once }

func (r Repeat) SeasonEnd() MonthDay { return r.seasonEnd }

func (r Repeat) IsSeasonal() bool { return !r.seasonEnd.IsZero() }

func (r Repeat) SeasonEndAfter(on Date) Date {
	if !r.IsSeasonal() || on.IsZero() {
		return Date{}
	}
	return Date{value: r.seasonEnd.onOrAfter(on.Time())}
}

func (r Repeat) Weekdays(start Date) []time.Weekday {
	if r.unit != Weeks || r.IsSeasonal() {
		return nil
	}
	if r.weekdays == 0 {
		return []time.Weekday{start.Time().Weekday()}
	}
	var out []time.Weekday
	for _, wd := range []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday, time.Saturday, time.Sunday} {
		if r.weekdays&(1<<wd) != 0 {
			out = append(out, wd)
		}
	}
	return out
}

func (r Repeat) Validate(start Date) error {
	if r.unit == "" {
		return ErrInvalidRepeat
	}
	if !r.endsOn.IsZero() && r.endsOn.Before(start) {
		return ErrInvalidRepeatEnd
	}
	t := start.Time()
	switch {
	case r.monthBy == ByWeekday && t.Day() > 28:
		return ErrInvalidRepeat
	case r.monthBy == ByLastWeekday && t.AddDate(0, 0, 7).Month() == t.Month():
		return ErrInvalidRepeat
	}
	return nil
}

const maxPeriods = 100000

func (r Repeat) after(start, limit Date) (Date, bool) {
	if r.IsOnce() {
		return Date{}, false
	}
	if r.IsSeasonal() {
		return r.seasonalAfter(start, limit)
	}
	index := 0
	for p := range maxPeriods {
		for _, candidate := range r.period(start.Time(), p) {
			c := Date{value: candidate}
			if !c.After(start) {
				continue
			}
			index++
			if (r.count > 0 && index >= int(r.count)) || (!r.endsOn.IsZero() && c.After(r.endsOn)) {
				return Date{}, false
			}
			if c.After(limit) {
				return c, true
			}
		}
	}
	return Date{}, false
}

const maxSeasons = 1000

func (r Repeat) seasonalAfter(start, limit Date) (Date, bool) {
	opening := MonthDayOf(start)
	for year := start.Time().Year(); year < start.Time().Year()+maxSeasons; year++ {
		anchor := opening.in(year)
		closing := r.seasonEnd.onOrAfter(anchor)
		for p := range maxPeriods {
			c := Date{value: r.period(anchor, p)[0]}
			if c.value.After(closing) {
				break
			}
			if c.After(start) && c.After(limit) {
				return c, true
			}
		}
	}
	return Date{}, false
}

func (r Repeat) period(start time.Time, p int) []time.Time {
	switch r.unit {
	case Days:
		return []time.Time{start.AddDate(0, 0, p*int(r.every))}
	case Weeks:
		if r.IsSeasonal() {
			return []time.Time{start.AddDate(0, 0, 7*p*int(r.every))}
		}
		monday := start.AddDate(0, 0, -((int(start.Weekday())+6)%7)+7*p*int(r.every))
		days := r.Weekdays(Date{value: start})
		out := make([]time.Time, 0, len(days))
		for _, wd := range days {
			out = append(out, monday.AddDate(0, 0, (int(wd)+6)%7))
		}
		return out
	case Months:
		return []time.Time{r.monthly(start, p*int(r.every))}
	case Years:
		return []time.Time{addMonths(start, 12*p*int(r.every))}
	}
	return nil
}

func (r Repeat) monthly(start time.Time, months int) time.Time {
	first := time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, months, 0)
	switch r.monthBy {
	case ByWeekday:
		offset := (int(start.Weekday()) - int(first.Weekday()) + 7) % 7
		return first.AddDate(0, 0, offset+7*((start.Day()-1)/7))
	case ByLastWeekday:
		last := first.AddDate(0, 1, -1)
		return last.AddDate(0, 0, -((int(last.Weekday()) - int(start.Weekday()) + 7) % 7))
	}
	return addMonths(start, months)
}

func addMonths(t time.Time, months int) time.Time {
	first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, months, 0)
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(t.Day(), last)-1)
}

func (r Repeat) After(start, limit Date) (Date, bool) { return r.after(start, limit) }
