package tree

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	MaxNameLength  = 80
	MaxNotesLength = 2000
	DateLayout     = time.DateOnly
)

type Name struct{ value string }

type Notes struct{ value string }

type Date struct{ value time.Time }

func ParseName(value string) (Name, error) {
	value = strings.Join(strings.Fields(value), " ")
	if value == "" || !utf8.ValidString(value) || utf8.RuneCountInString(value) > MaxNameLength || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return Name{}, ErrInvalidName
	}
	return Name{value: value}, nil
}

func ParseNotes(value string) (Notes, error) {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\r\n", "\n"))
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > MaxNotesLength || strings.IndexFunc(value, isForbiddenInText) >= 0 {
		return Notes{}, ErrInvalidNotes
	}
	return Notes{value: value}, nil
}

func ParseDate(value string) (Date, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return Date{}, nil
	}
	parsed, err := time.Parse(DateLayout, value)
	if err != nil {
		return Date{}, ErrInvalidAcquiredOn
	}
	return Date{value: parsed}, nil
}

func DateOf(t time.Time) Date {
	return Date{value: time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)}
}

func (n Name) String() string { return n.value }

func (n Notes) String() string { return n.value }

func (d Date) IsZero() bool { return d.value.IsZero() }

func (d Date) Time() time.Time { return d.value }

func (d Date) After(other Date) bool { return d.value.After(other.value) }

func (d Date) String() string {
	if d.IsZero() {
		return ""
	}
	return d.value.Format(DateLayout)
}

func isForbiddenInText(r rune) bool {
	return unicode.IsControl(r) && r != '\n' && r != '\t'
}
