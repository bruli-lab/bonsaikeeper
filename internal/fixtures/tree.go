package fixtures

import (
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/tree"
	"github.com/google/uuid"
)

type TreeBuilder struct {
	ID         *uuid.UUID
	OwnerID    *uuid.UUID
	Name       *string
	SpeciesID  *uuid.UUID
	AcquiredOn *string
	Source     *tree.Source
	Status     *tree.Status
	Notes      *string
	Cover      *uuid.UUID
	DeletedAt  *time.Time
}

func (b TreeBuilder) Details() tree.Details {
	return tree.Details{
		Name:       must(tree.ParseName(setData("Magraner del balcó", b.Name))),
		SpeciesID:  setData(uuid.MustParse("3a7b9c1d-2e4f-4a6b-8c0d-1e2f3a4b5c6d"), b.SpeciesID),
		AcquiredOn: must(tree.ParseDate(setData("2024-03-15", b.AcquiredOn))),
		Source:     setData(tree.Nursery, b.Source),
		Status:     setData(tree.Active, b.Status),
		Notes:      must(tree.ParseNotes(setData("Bought as prebonsai.", b.Notes))),
	}
}

func (b TreeBuilder) Build() *tree.Tree {
	details := b.Details()
	return tree.Restore(
		setData(uuid.MustParse("5d1e3f5a-7b9c-4d1e-8f2a-4b6c8d0e2f4a"), b.ID),
		setData(uuid.MustParse("6f1c2d3e-4b5a-4c7d-8e9f-0a1b2c3d4e5f"), b.OwnerID),
		&details,
		setData(uuid.Nil, b.Cover),
		CreatedAt,
		CreatedAt,
		setData(time.Time{}, b.DeletedAt),
	)
}
