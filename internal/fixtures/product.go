package fixtures

import (
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/google/uuid"
)

type ProductBuilder struct {
	ID          *uuid.UUID
	OwnerID     *uuid.UUID
	Name        *string
	Brand       *string
	Type        *product.Type
	Composition *string
	Description *string
	Dose        *string
	Methods     *[]string
	Rotation    *product.Rotation
	YearlyLimit *int
}

func (b ProductBuilder) Details() product.Details {
	return product.Details{
		Name:        must(product.ParseName(setData("Duaxo", b.Name))),
		Brand:       must(product.ParseBrand(setData("Compo", b.Brand))),
		Type:        setData(product.Fungicide, b.Type),
		Composition: must(product.ParseComposition(setData("Difenoconazole", b.Composition))),
		Description: must(product.ParseDescription(setData("Systemic fungicide.", b.Description))),
		Dose:        must(product.ParseDose(setData("5 ml/L", b.Dose))),
		Methods:     must(product.ParseMethods(setData([]string{"spray"}, b.Methods))),
		Rotation:    setData(product.NoRotation, b.Rotation),
		YearlyLimit: must(product.NewYearlyLimit(setData(0, b.YearlyLimit))),
	}
}

func (b ProductBuilder) Build() *product.Product {
	details := b.Details()
	return product.Restore(
		setData(uuid.MustParse("8c2d4e6f-1a3b-4c5d-9e7f-2b4c6d8e0f1a"), b.ID),
		setData(uuid.Nil, b.OwnerID),
		&details,
		CreatedAt,
		CreatedAt,
	)
}
