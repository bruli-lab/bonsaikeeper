package app

import (
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/species"
	"github.com/google/uuid"
)

type SpeciesInput struct {
	ScientificName string
	Catalan        string
	English        string
	Family         string
	Group          string
	Foliage        string
}

type SpeciesView struct {
	ID             uuid.UUID
	Name           string
	Catalan        string
	English        string
	ScientificName string
	Family         string
	Group          string
	Foliage        string
	Mine           bool
	ActiveTrees    int
}

func (in *SpeciesInput) details() (species.Details, error) {
	scientificName, err := species.ParseScientificName(in.ScientificName)
	if err != nil {
		return species.Details{}, err
	}
	catalan, err := species.ParseName(in.Catalan)
	if err != nil {
		return species.Details{}, err
	}
	english, err := species.ParseName(in.English)
	if err != nil {
		return species.Details{}, err
	}
	family, err := species.ParseFamily(in.Family)
	if err != nil {
		return species.Details{}, err
	}
	group, err := species.ParseGroup(in.Group)
	if err != nil {
		return species.Details{}, err
	}
	foliage, err := species.ParseFoliage(in.Foliage)
	if err != nil {
		return species.Details{}, err
	}
	return species.Details{
		ScientificName: scientificName,
		Names:          species.Names{Catalan: catalan, English: english},
		Family:         family,
		Group:          group,
		Foliage:        foliage,
	}, nil
}

func newSpeciesView(s *species.Species, locale string) SpeciesView {
	d := s.Details()
	return SpeciesView{
		ID:             s.ID(),
		Name:           d.Names.For(locale),
		Catalan:        d.Names.Catalan.String(),
		English:        d.Names.English.String(),
		ScientificName: d.ScientificName.String(),
		Family:         d.Family.String(),
		Group:          d.Group.String(),
		Foliage:        d.Foliage.String(),
	}
}
