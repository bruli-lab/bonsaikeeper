package fixtures

import (
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/species"
	"github.com/google/uuid"
)

type SpeciesBuilder struct {
	ID             *uuid.UUID
	ScientificName *string
	Catalan        *string
	English        *string
	Family         *string
	Group          *species.Group
	Foliage        *species.Foliage
	CreatedAt      *time.Time
}

func (b SpeciesBuilder) Details() species.Details {
	return species.Details{
		ScientificName: must(species.ParseScientificName(setData("Punica granatum 'Nejikan'", b.ScientificName))),
		Names: species.Names{
			Catalan: must(species.ParseName(setData("Magraner 'Nejikan'", b.Catalan))),
			English: must(species.ParseName(setData("Pomegranate 'Nejikan'", b.English))),
		},
		Family:  must(species.ParseFamily(setData("Lythraceae", b.Family))),
		Group:   setData(species.Broadleaf, b.Group),
		Foliage: setData(species.Deciduous, b.Foliage),
	}
}

func (b SpeciesBuilder) Build() *species.Species {
	createdAt := setData(CreatedAt, b.CreatedAt)
	return species.Restore(setData(uuid.MustParse("3a7b9c1d-2e4f-4a6b-8c0d-1e2f3a4b5c6d"), b.ID), new(b.Details()), createdAt, createdAt)
}
