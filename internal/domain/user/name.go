package user

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxNameLength = 80

type Name struct {
	value string
}

func ParseName(value string) (Name, error) {
	value = strings.TrimSpace(value)
	length := utf8.RuneCountInString(value)
	if length == 0 || length > maxNameLength || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return Name{}, ErrInvalidName
	}
	return Name{value: value}, nil
}

func (n Name) String() string {
	return n.value
}
