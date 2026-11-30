package species

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxScientificNameLength = 120
	MaxNameLength           = 80
	MaxFamilyLength         = 80
)

type ScientificName struct{ value string }

type Name struct{ value string }

type Family struct{ value string }

func ParseScientificName(value string) (ScientificName, error) {
	parsed, ok := parseLine(value, MaxScientificNameLength)
	if !ok {
		return ScientificName{}, ErrInvalidScientificName
	}
	return ScientificName{value: parsed}, nil
}

func ParseName(value string) (Name, error) {
	parsed, ok := parseLine(value, MaxNameLength)
	if !ok {
		return Name{}, ErrInvalidName
	}
	return Name{value: parsed}, nil
}

func ParseFamily(value string) (Family, error) {
	parsed, ok := parseLine(value, MaxFamilyLength)
	if !ok {
		return Family{}, ErrInvalidFamily
	}
	return Family{value: parsed}, nil
}

func (n ScientificName) String() string { return n.value }

func (n Name) String() string { return n.value }

func (f Family) String() string { return f.value }

func parseLine(value string, maxLength int) (string, bool) {
	value = strings.Join(strings.Fields(value), " ")
	length := utf8.RuneCountInString(value)
	if !utf8.ValidString(value) || length == 0 || length > maxLength || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return "", false
	}
	return value, true
}
