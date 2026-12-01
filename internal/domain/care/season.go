package care

import (
	"fmt"
	"time"
)

type MonthDay struct {
	month uint8
	day   uint8
}

func ParseMonthDay(value string) (MonthDay, error) {
	var month, day int
	if _, err := fmt.Sscanf(value, "%02d-%02d", &month, &day); err != nil || len(value) != 5 {
		return MonthDay{}, ErrInvalidRepeatEnd
	}
	return newMonthDay(time.Month(month), day)
}

func MonthDayOf(d Date) MonthDay {
	t := d.Time()
	return MonthDay{month: uint8(t.Month()), day: uint8(t.Day())}
}

func newMonthDay(month time.Month, day int) (MonthDay, error) {
	if month < time.January || month > time.December || day < 1 || day > time.Date(2000, month+1, 0, 0, 0, 0, 0, time.UTC).Day() {
		return MonthDay{}, ErrInvalidRepeatEnd
	}
	return MonthDay{month: uint8(month), day: uint8(day)}, nil
}

func (m MonthDay) IsZero() bool { return m.month == 0 }

func (m MonthDay) Month() time.Month { return time.Month(m.month) }

func (m MonthDay) Day() int { return int(m.day) }

func (m MonthDay) String() string {
	if m.IsZero() {
		return ""
	}
	return fmt.Sprintf("%02d-%02d", int(m.month), m.day)
}

func (m MonthDay) in(year int) time.Time {
	first := time.Date(year, m.Month(), 1, 0, 0, 0, 0, time.UTC)
	return first.AddDate(0, 0, min(m.Day(), first.AddDate(0, 1, -1).Day())-1)
}

func (m MonthDay) onOrAfter(t time.Time) time.Time {
	if c := m.in(t.Year()); !c.Before(t) {
		return c
	}
	return m.in(t.Year() + 1)
}
