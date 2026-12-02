package fixtures

import (
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/google/uuid"
)

type ApplicationBuilder struct {
	ID         *uuid.UUID
	OwnerID    *uuid.UUID
	ProductID  *uuid.UUID
	Products   *[]care.ProductDose
	AppliedOn  *string
	Method     *product.Method
	Notes      *string
	SpeciesIDs *[]uuid.UUID
	TreeIDs    *[]uuid.UUID
	CaseID     *uuid.UUID
}

func (b ApplicationBuilder) Details() care.Details {
	d := care.Details{
		Products:  setData([]care.ProductDose{ProductDose(setData(DefaultProductID, b.ProductID), "3 ml/L")}, b.Products),
		AppliedOn: must(care.ParseDate(setData("2026-11-28", b.AppliedOn))),
		Method:    setData(product.Spray, b.Method),
		Notes:     must(care.ParseNotes(setData("In the evening, without wind.", b.Notes))),
	}
	if d.Method == care.Fertigation {
		d.Dosing = care.DefaultDosing()
	}
	return d
}

func (b ApplicationBuilder) Build() *care.Application {
	return care.Restore(&care.Data{
		ID:         setData(uuid.MustParse("1b3d5f7a-9c2e-4f6a-8b1d-3e5f7a9c2b4d"), b.ID),
		OwnerID:    setData(uuid.MustParse("6f1c2d3e-4b5a-4c7d-8e9f-0a1b2c3d4e5f"), b.OwnerID),
		Details:    b.Details(),
		SpeciesIDs: setData([]uuid.UUID{uuid.MustParse("3a7b9c1d-2e4f-4a6b-8c0d-1e2f3a4b5c6d")}, b.SpeciesIDs),
		TreeIDs:    setData([]uuid.UUID{uuid.MustParse("5d1e3f5a-7b9c-4d1e-8f2a-4b6c8d0e2f4a")}, b.TreeIDs),
		CaseID:     setData(uuid.Nil, b.CaseID),
		CreatedAt:  CreatedAt,
		UpdatedAt:  CreatedAt,
	})
}

var DefaultProductID = uuid.MustParse("8c2d4e6f-1a3b-4c5d-9e7f-2b4c6d8e0f1a")

func ProductDose(id uuid.UUID, dose string) care.ProductDose {
	return care.ProductDose{ProductID: id, Dose: must(care.ParseDose(dose))}
}
