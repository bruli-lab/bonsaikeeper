package product

import (
	"slices"
	"strconv"
	"strings"
)

const MaxYearlyLimit = 52

type Rotation string

const (
	NoRotation Rotation = ""
	Copper     Rotation = "copper"
	Sulphur    Rotation = "sulphur"
	Oil        Rotation = "oil"
)

var Rotations = []Rotation{Copper, Sulphur, Oil}

func ParseRotation(value string) (Rotation, error) {
	r := Rotation(value)
	if r != NoRotation && !slices.Contains(Rotations, r) {
		return NoRotation, ErrInvalidRotation
	}
	return r, nil
}

func (r Rotation) String() string {
	return string(r)
}

type YearlyLimit struct{ value int }

func NewYearlyLimit(value int) (YearlyLimit, error) {
	if value < 0 || value > MaxYearlyLimit {
		return YearlyLimit{}, ErrInvalidYearlyLimit
	}
	return YearlyLimit{value: value}, nil
}

func ParseYearlyLimit(value string) (YearlyLimit, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return YearlyLimit{}, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 {
		return YearlyLimit{}, ErrInvalidYearlyLimit
	}
	return NewYearlyLimit(n)
}

func (l YearlyLimit) Int() int { return l.value }

func (l YearlyLimit) String() string {
	if l.value == 0 {
		return ""
	}
	return strconv.Itoa(l.value)
}
