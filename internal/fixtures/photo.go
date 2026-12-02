package fixtures

import (
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/google/uuid"
)

type PhotoBuilder struct {
	ID        *uuid.UUID
	OwnerID   *uuid.UUID
	TreeID    *uuid.UUID
	ProductID *uuid.UUID
	CaseID    *uuid.UUID
	File      *photo.File
	TakenOn   *string
	Caption   *string
}

func (b PhotoBuilder) Build() *photo.Photo {
	productID := setData(uuid.Nil, b.ProductID)
	treeID := uuid.Nil
	if productID == uuid.Nil {
		treeID = setData(uuid.MustParse("5d1e3f5a-7b9c-4d1e-8f2a-4b6c8d0e2f4a"), b.TreeID)
	}
	return photo.Restore(&photo.Data{
		ID:        setData(uuid.MustParse("9e4f6a8b-2c3d-4e5f-8a7b-3c5d7e9f1a2b"), b.ID),
		OwnerID:   setData(uuid.MustParse("6f1c2d3e-4b5a-4c7d-8e9f-0a1b2c3d4e5f"), b.OwnerID),
		TreeID:    treeID,
		ProductID: productID,
		CaseID:    setData(uuid.Nil, b.CaseID),
		File:      setData(photo.File{Format: photo.JPEG, Width: 4000, Height: 3000, Bytes: 3 << 20}, b.File),
		TakenOn:   must(photo.ParseDate(setData("2025-05-10", b.TakenOn))),
		Caption:   must(photo.ParseCaption(setData("After the spring pruning.", b.Caption))),
		CreatedAt: CreatedAt,
		UpdatedAt: CreatedAt,
	})
}
