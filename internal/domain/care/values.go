package care

import (
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/google/uuid"
)

const (
	MaxDoseLength  = 80
	MaxNotesLength = 1000
	DateLayout     = time.DateOnly
)

type Date struct{ value time.Time }

type Dose struct{ value string }

type Notes struct{ value string }

func ParseDate(value string) (Date, error) {
	parsed, err := time.Parse(DateLayout, strings.TrimSpace(value))
	if err != nil {
		return Date{}, ErrInvalidAppliedOn
	}
	return Date{value: parsed}, nil
}

func DateOf(t time.Time) Date {
	return Date{value: time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)}
}

func (d Date) IsZero() bool { return d.value.IsZero() }

func (d Date) Time() time.Time { return d.value }

func (d Date) After(other Date) bool { return d.value.After(other.value) }

func (d Date) Before(other Date) bool { return d.value.Before(other.value) }

func (d Date) String() string {
	if d.IsZero() {
		return ""
	}
	return d.value.Format(DateLayout)
}

func ParseMethod(value string) (product.Method, error) {
	m := product.Method(value)
	if !slices.Contains(Methods, m) {
		return "", ErrInvalidMethod
	}
	return m, nil
}

func ParseDose(value string) (Dose, error) {
	value = strings.Join(strings.Fields(value), " ")
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > MaxDoseLength || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return Dose{}, ErrInvalidDose
	}
	return Dose{value: value}, nil
}

func (d Dose) String() string { return d.value }

func ParseNotes(value string) (Notes, error) {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\r\n", "\n"))
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > MaxNotesLength || strings.IndexFunc(value, isForbiddenInText) >= 0 {
		return Notes{}, ErrInvalidNotes
	}
	return Notes{value: value}, nil
}

func (n Notes) String() string { return n.value }

func isForbiddenInText(r rune) bool {
	return unicode.IsControl(r) && r != '\n' && r != '\t'
}

func uniqueIDs(ids []uuid.UUID) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if id != uuid.Nil && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	slices.SortFunc(out, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	return out
}

func (d Date) AddDays(days int) Date { return Date{value: d.value.AddDate(0, 0, days)} }

func (d Date) AddYears(years int) Date { return Date{value: d.value.AddDate(years, 0, 0)} }
