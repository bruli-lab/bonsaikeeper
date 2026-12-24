package rule

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const MaxTitleLength = 80

type Title struct{ value string }

func ParseTitle(value string) (Title, error) {
	value = strings.Join(strings.Fields(value), " ")
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > MaxTitleLength || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return Title{}, ErrInvalidTitle
	}
	return Title{value: value}, nil
}

func (t Title) String() string { return t.value }

type Months uint16

func NewMonths(months ...int) (Months, error) {
	var out Months
	for _, m := range months {
		if m < int(time.January) || m > int(time.December) {
			return 0, ErrInvalidMonths
		}
		out |= 1 << m
	}
	return out, nil
}

func (m Months) Includes(month time.Month) bool { return m&(1<<month) != 0 }

func (m Months) List() []int {
	var out []int
	for month := time.January; month <= time.December; month++ {
		if m.Includes(month) {
			out = append(out, int(month))
		}
	}
	return out
}
