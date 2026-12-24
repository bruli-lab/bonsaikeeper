package app

import (
	"context"
	"slices"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/google/uuid"
)

type ProductInput struct {
	Name        string
	Brand       string
	Type        string
	Composition string
	Description string
	Dose        string
	Methods     []string
	Rotation    string
	YearlyLimit string
}

type ProductView struct {
	ID          uuid.UUID
	Name        string
	Brand       string
	Type        string
	Composition string
	Description string
	Dose        string
	Methods     []string
	Rotation    string
	YearlyLimit string
	Catalog     bool
	Mine        bool
	Editable    bool
	LabelID     uuid.UUID
}

func (in *ProductInput) details() (product.Details, error) {
	name, err := product.ParseName(in.Name)
	if err != nil {
		return product.Details{}, err
	}
	brand, err := product.ParseBrand(in.Brand)
	if err != nil {
		return product.Details{}, err
	}
	productType, err := product.ParseType(in.Type)
	if err != nil {
		return product.Details{}, err
	}
	composition, err := product.ParseComposition(in.Composition)
	if err != nil {
		return product.Details{}, err
	}
	description, err := product.ParseDescription(in.Description)
	if err != nil {
		return product.Details{}, err
	}
	dose, err := product.ParseDose(in.Dose)
	if err != nil {
		return product.Details{}, err
	}
	methods, err := product.ParseMethods(in.Methods)
	if err != nil {
		return product.Details{}, err
	}
	rotation, err := product.ParseRotation(in.Rotation)
	if err != nil {
		return product.Details{}, err
	}
	limit, err := product.ParseYearlyLimit(in.YearlyLimit)
	if err != nil {
		return product.Details{}, err
	}
	return product.Details{
		Name: name, Brand: brand, Type: productType, Composition: composition, Description: description, Dose: dose, Methods: methods,
		Rotation: rotation, YearlyLimit: limit,
	}, nil
}

func newProductView(p *product.Product, userID uuid.UUID, admin bool, selected []uuid.UUID) ProductView {
	d := p.Details()
	methods := make([]string, 0, len(d.Methods))
	for _, m := range d.Methods {
		methods = append(methods, m.String())
	}
	return ProductView{
		ID:          p.ID(),
		Name:        d.Name.String(),
		Brand:       d.Brand.String(),
		Type:        d.Type.String(),
		Composition: d.Composition.String(),
		Description: d.Description.String(),
		Dose:        d.Dose.String(),
		Methods:     methods,
		Rotation:    d.Rotation.String(),
		YearlyLimit: d.YearlyLimit.String(),
		Catalog:     p.IsCatalog(),
		Mine:        !p.IsCatalog() || slices.Contains(selected, p.ID()),
		Editable:    p.EditableBy(userID, admin),
	}
}

func findEditableProduct(ctx context.Context, users UserRepository, products ProductRepository, id, actorID uuid.UUID) (*product.Product, error) {
	p, err := products.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !p.VisibleTo(actorID) {
		return nil, product.ErrNotFound
	}
	admin, err := isAdmin(ctx, users, actorID)
	if err != nil {
		return nil, err
	}
	if !p.EditableBy(actorID, admin) {
		return nil, user.ErrForbidden
	}
	return p, nil
}
