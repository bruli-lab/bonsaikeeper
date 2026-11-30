package user

import (
	"strings"
	"time"
)

type Timezone struct {
	loc *time.Location
}

func ParseTimezone(value string) (Timezone, error) {
	value = strings.TrimSpace(value)
	if value == "" || value == "Local" {
		return Timezone{}, ErrInvalidTimezone
	}
	loc, err := time.LoadLocation(value)
	if err != nil {
		return Timezone{}, ErrInvalidTimezone
	}
	return Timezone{loc: loc}, nil
}

func (t Timezone) Location() *time.Location {
	return t.loc
}

func (t Timezone) String() string {
	if t.loc == nil {
		return ""
	}
	return t.loc.String()
}
