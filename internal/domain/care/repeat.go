package care

import "time"

type Unit string

const (
	Once   Unit = "once"
	Weeks  Unit = "week"
	Months Unit = "month"
	Years  Unit = "year"

	MaxEvery = 99
)

var Units = []Unit{Once, Weeks, Months, Years}

func (u Unit) String() string { return string(u) }

type Repeat struct {
	unit  Unit
	every int
}

func NewRepeat(unit string, every int) (Repeat, error) {
	switch u := Unit(unit); u {
	case Once:
		return Repeat{unit: Once}, nil
	case Weeks, Months, Years:
		if every < 1 || every > MaxEvery {
			return Repeat{}, ErrInvalidRepeat
		}
		return Repeat{unit: u, every: every}, nil
	}
	return Repeat{}, ErrInvalidRepeat
}

func (r Repeat) Unit() Unit { return r.unit }

func (r Repeat) Every() int { return r.every }

func (r Repeat) IsOnce() bool { return r.unit == Once }

func (r Repeat) occurrence(start Date, k int) Date {
	t := start.Time()
	switch r.unit {
	case Weeks:
		return Date{value: t.AddDate(0, 0, 7*r.every*k)}
	case Months:
		return Date{value: addMonths(t, r.every*k)}
	case Years:
		return Date{value: addMonths(t, 12*r.every*k)}
	}
	return start
}

func (r Repeat) after(start, limit Date) Date {
	if r.IsOnce() {
		return start
	}
	k := 1
	if r.unit == Weeks {
		k = max(1, int(limit.Time().Sub(start.Time()).Hours()/24)/(7*r.every))
	} else if months := monthsBetween(start.Time(), limit.Time()) / r.monthsPerStep(); months > 1 {
		k = months - 1
	}
	next := r.occurrence(start, k)
	for !next.After(limit) {
		k++
		next = r.occurrence(start, k)
	}
	return next
}

func (r Repeat) monthsPerStep() int {
	if r.unit == Years {
		return 12 * r.every
	}
	return r.every
}

func addMonths(t time.Time, months int) time.Time {
	first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, months, 0)
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(t.Day(), last)-1)
}

func monthsBetween(from, to time.Time) int {
	return (to.Year()-from.Year())*12 + int(to.Month()) - int(from.Month())
}
