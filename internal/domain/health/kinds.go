package health

import "slices"

type Kind string

const (
	Fungus   Kind = "fungus"
	Pest     Kind = "pest"
	Bacteria Kind = "bacteria"
	Abiotic  Kind = "abiotic"
	Unknown  Kind = "unknown"
)

var Kinds = []Kind{Fungus, Pest, Bacteria, Abiotic, Unknown}

func ParseKind(value string) (Kind, error) {
	k := Kind(value)
	if !slices.Contains(Kinds, k) {
		return "", ErrInvalidKind
	}
	return k, nil
}

func (k Kind) String() string { return string(k) }

type Certainty string

const (
	Suspected Certainty = "suspected"
	Confirmed Certainty = "confirmed"
)

var Certainties = []Certainty{Suspected, Confirmed}

func ParseCertainty(value string) (Certainty, error) {
	c := Certainty(value)
	if !slices.Contains(Certainties, c) {
		return "", ErrInvalidCertainty
	}
	return c, nil
}

func (c Certainty) String() string { return string(c) }

type Trend string

const (
	NoTrend Trend = ""
	Worse   Trend = "worse"
	Same    Trend = "same"
	Better  Trend = "better"
)

var Trends = []Trend{Worse, Same, Better}

func ParseTrend(value string) (Trend, error) {
	t := Trend(value)
	if t != NoTrend && !slices.Contains(Trends, t) {
		return "", ErrInvalidTrend
	}
	return t, nil
}

func (t Trend) String() string { return string(t) }

type Result string

const (
	NoResult Result = ""
	Cured    Result = "cured"
	Improved Result = "improved"
	NoEffect Result = "no_effect"
	Worsened Result = "worse"
	Lost     Result = "lost"
)

var Results = []Result{Cured, Improved, NoEffect, Worsened, Lost}

func ParseResult(value string) (Result, error) {
	r := Result(value)
	if !slices.Contains(Results, r) {
		return "", ErrInvalidResult
	}
	return r, nil
}

func (r Result) String() string { return string(r) }

type Part string

const (
	Leaves   Part = "leaves"
	Needles  Part = "needles"
	Shoots   Part = "shoots"
	Buds     Part = "buds"
	Branches Part = "branches"
	Roots    Part = "roots"
)

var AllParts = []Part{Leaves, Needles, Shoots, Buds, Branches, Roots}

func (p Part) String() string { return string(p) }

type Parts struct{ mask int }

func ParseParts(values []string) (Parts, error) {
	var mask int
	for _, value := range values {
		i := slices.Index(AllParts, Part(value))
		if i < 0 {
			return Parts{}, ErrInvalidParts
		}
		mask |= 1 << i
	}
	return Parts{mask: mask}, nil
}

func PartsFromMask(mask int) (Parts, error) {
	if mask < 0 || mask >= 1<<len(AllParts) {
		return Parts{}, ErrInvalidParts
	}
	return Parts{mask: mask}, nil
}

func (p Parts) Mask() int { return p.mask }

func (p Parts) List() []Part {
	var out []Part
	for i, part := range AllParts {
		if p.mask&(1<<i) != 0 {
			out = append(out, part)
		}
	}
	return out
}
