package health

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	MaxNameLength     = 80
	MaxSymptomsLength = 2000
	MaxNotesLength    = 2000
	MaxLessonsLength  = 2000
	MaxSignsLength    = 2000
	MaxAdviceLength   = 2000
	DateLayout        = time.DateOnly
)

type Date struct{ value time.Time }

func ParseDate(value string) (Date, error) {
	parsed, err := time.Parse(DateLayout, strings.TrimSpace(value))
	if err != nil {
		return Date{}, ErrInvalidNoticedOn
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

func (d Date) DaysUntil(other Date) int { return int(other.value.Sub(d.value).Hours() / 24) }

func (d Date) String() string {
	if d.IsZero() {
		return ""
	}
	return d.value.Format(DateLayout)
}

type Name struct{ value string }

func ParseName(value string) (Name, error) {
	parsed, ok := parseLine(value, MaxNameLength)
	if !ok || parsed == "" {
		return Name{}, ErrInvalidProblemName
	}
	return Name{value: parsed}, nil
}

func (n Name) String() string { return n.value }

type Text struct{ value string }

func ParseText(value string, maxLength int, invalid error) (Text, error) {
	parsed, ok := parseText(value, maxLength)
	if !ok {
		return Text{}, invalid
	}
	return Text{value: parsed}, nil
}

func (t Text) String() string { return t.value }

func (t Text) IsEmpty() bool { return t.value == "" }

func parseLine(value string, maxLength int) (string, bool) {
	value = strings.Join(strings.Fields(value), " ")
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > maxLength || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return "", false
	}
	return value, true
}

func parseText(value string, maxLength int) (string, bool) {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\r\n", "\n"))
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > maxLength || strings.IndexFunc(value, isForbiddenInText) >= 0 {
		return "", false
	}
	return value, true
}

func isForbiddenInText(r rune) bool {
	return unicode.IsControl(r) && r != '\n' && r != '\t'
}
