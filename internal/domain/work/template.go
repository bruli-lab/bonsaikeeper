package work

import (
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/google/uuid"
)

type MonthDay struct {
	Month time.Month
	Day   int
}

type TemplateData struct {
	ID            uuid.UUID
	Scope         string
	NameCa        string
	NameEn        string
	Kind          Kind
	From          MonthDay
	To            MonthDay
	DescriptionCa string
	DescriptionEn string
	Position      int
}

type Template struct{ data TemplateData }

func RestoreTemplate(d *TemplateData) *Template { return &Template{data: *d} }

func (t *Template) ID() uuid.UUID { return t.data.ID }

func (t *Template) Data() TemplateData { return t.data }

func (t *Template) Kind() Kind { return t.data.Kind }

func (t *Template) Matches(scientificName string) bool {
	scope := strings.Fields(strings.ToLower(t.data.Scope))
	name := strings.Fields(strings.ToLower(scientificName))
	if len(scope) == 0 || len(name) < len(scope) {
		return false
	}
	for i, word := range scope {
		if name[i] != word {
			return false
		}
	}
	return true
}

func (t *Template) CrossesYear() bool {
	return t.data.From.Month > t.data.To.Month || (t.data.From.Month == t.data.To.Month && t.data.From.Day > t.data.To.Day)
}

func (t *Template) SuggestedDate(today care.Date) care.Date {
	year := today.Time().Year()
	if t.CrossesYear() {
		year--
	}
	for {
		from, to := t.rangeOf(year)
		if !to.Before(today.Time()) {
			middle := from.Add(to.Sub(from) / 2)
			middle = time.Date(middle.Year(), middle.Month(), middle.Day(), 0, 0, 0, 0, time.UTC)
			if middle.Before(today.Time()) {
				return today
			}
			return care.DateOf(middle)
		}
		year++
	}
}

func (t *Template) rangeOf(year int) (from, to time.Time) {
	from = dayOf(year, t.data.From)
	toYear := year
	if t.CrossesYear() {
		toYear++
	}
	return from, dayOf(toYear, t.data.To)
}

func dayOf(year int, md MonthDay) time.Time {
	last := time.Date(year, md.Month+1, 0, 0, 0, 0, 0, time.UTC).Day()
	return time.Date(year, md.Month, min(md.Day, last), 0, 0, 0, 0, time.UTC)
}
