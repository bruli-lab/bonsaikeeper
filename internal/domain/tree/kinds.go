package tree

import "slices"

type Source string

const (
	UnknownSource Source = ""
	Nursery       Source = "nursery"
	Hobbyist      Source = "hobbyist"
	Online        Source = "online"
	Yamadori      Source = "yamadori"
	Cutting       Source = "cutting"
	Seed          Source = "seed"
	Gift          Source = "gift"
	OtherSource   Source = "other"
)

var Sources = []Source{Nursery, Hobbyist, Online, Yamadori, Cutting, Seed, Gift, OtherSource}

func ParseSource(value string) (Source, error) {
	s := Source(value)
	if s != UnknownSource && !slices.Contains(Sources, s) {
		return "", ErrInvalidSource
	}
	return s, nil
}

func (s Source) String() string {
	return string(s)
}

type Status string

const (
	Active    Status = "active"
	Sold      Status = "sold"
	GivenAway Status = "given_away"
	Dead      Status = "dead"
)

var Statuses = []Status{Active, Sold, GivenAway, Dead}

func ParseStatus(value string) (Status, error) {
	s := Status(value)
	if !slices.Contains(Statuses, s) {
		return "", ErrInvalidStatus
	}
	return s, nil
}

func (s Status) String() string {
	return string(s)
}
