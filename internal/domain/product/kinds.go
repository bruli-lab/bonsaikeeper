package product

import "slices"

type Type string

const (
	Fungicide    Type = "fungicide"
	Insecticide  Type = "insecticide"
	Acaricide    Type = "acaricide"
	Fertilizer   Type = "fertilizer"
	Biostimulant Type = "biostimulant"
	OtherType    Type = "other"
)

var Types = []Type{Fungicide, Insecticide, Acaricide, Fertilizer, Biostimulant, OtherType}

func ParseType(value string) (Type, error) {
	t := Type(value)
	if !slices.Contains(Types, t) {
		return "", ErrInvalidType
	}
	return t, nil
}

func (t Type) String() string {
	return string(t)
}

type Method string

const (
	Spray       Method = "spray"
	Watering    Method = "watering"
	Granules    Method = "granules"
	OtherMethod Method = "other"
)

var Methods = []Method{Spray, Watering, Granules, OtherMethod}

func (m Method) String() string {
	return string(m)
}

func ParseMethods(values []string) ([]Method, error) {
	methods := make([]Method, 0, len(values))
	for _, value := range values {
		m := Method(value)
		if !slices.Contains(Methods, m) {
			return nil, ErrInvalidMethods
		}
		if !slices.Contains(methods, m) {
			methods = append(methods, m)
		}
	}
	if len(methods) == 0 {
		return nil, ErrInvalidMethods
	}
	slices.SortFunc(methods, func(a, b Method) int { return slices.Index(Methods, a) - slices.Index(Methods, b) })
	return methods, nil
}
