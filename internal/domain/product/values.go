package product

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxNameLength        = 80
	MaxBrandLength       = 80
	MaxDoseLength        = 80
	MaxCompositionLength = 500
	MaxDescriptionLength = 2000
)

type Name struct{ value string }

type Brand struct{ value string }

type Dose struct{ value string }

type Composition struct{ value string }

type Description struct{ value string }

func ParseName(value string) (Name, error) {
	parsed, ok := parseLine(value, MaxNameLength)
	if !ok || parsed == "" {
		return Name{}, ErrInvalidName
	}
	return Name{value: parsed}, nil
}

func ParseBrand(value string) (Brand, error) {
	parsed, ok := parseLine(value, MaxBrandLength)
	if !ok {
		return Brand{}, ErrInvalidBrand
	}
	return Brand{value: parsed}, nil
}

func ParseDose(value string) (Dose, error) {
	parsed, ok := parseLine(value, MaxDoseLength)
	if !ok {
		return Dose{}, ErrInvalidDose
	}
	return Dose{value: parsed}, nil
}

func ParseComposition(value string) (Composition, error) {
	parsed, ok := parseText(value, MaxCompositionLength)
	if !ok {
		return Composition{}, ErrInvalidComposition
	}
	return Composition{value: parsed}, nil
}

func ParseDescription(value string) (Description, error) {
	parsed, ok := parseText(value, MaxDescriptionLength)
	if !ok {
		return Description{}, ErrInvalidDescription
	}
	return Description{value: parsed}, nil
}

func (n Name) String() string { return n.value }

func (b Brand) String() string { return b.value }

func (d Dose) String() string { return d.value }

func (c Composition) String() string { return c.value }

func (d Description) String() string { return d.value }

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
