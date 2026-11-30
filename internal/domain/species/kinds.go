package species

type Group string

const (
	Conifer   Group = "conifer"
	Broadleaf Group = "broadleaf"
	Tropical  Group = "tropical"
)

var Groups = []Group{Conifer, Broadleaf, Tropical}

func ParseGroup(value string) (Group, error) {
	switch g := Group(value); g {
	case Conifer, Broadleaf, Tropical:
		return g, nil
	default:
		return "", ErrInvalidGroup
	}
}

func (g Group) String() string {
	return string(g)
}

type Foliage string

const (
	Deciduous     Foliage = "deciduous"
	Evergreen     Foliage = "evergreen"
	SemiEvergreen Foliage = "semi_evergreen"
)

var Foliages = []Foliage{Deciduous, Evergreen, SemiEvergreen}

func ParseFoliage(value string) (Foliage, error) {
	switch f := Foliage(value); f {
	case Deciduous, Evergreen, SemiEvergreen:
		return f, nil
	default:
		return "", ErrInvalidFoliage
	}
}

func (f Foliage) String() string {
	return string(f)
}
