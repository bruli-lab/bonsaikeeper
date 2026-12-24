package product

import (
	"slices"
	"time"

	"github.com/google/uuid"
)

type Details struct {
	Name        Name
	Brand       Brand
	Type        Type
	Composition Composition
	Description Description
	Dose        Dose
	Methods     []Method
	Rotation    Rotation
	YearlyLimit YearlyLimit
}

type Product struct {
	id        uuid.UUID
	ownerID   uuid.UUID
	details   Details
	createdAt time.Time
	updatedAt time.Time
}

func NewCatalog(id uuid.UUID, details *Details, now time.Time) (*Product, error) {
	return newProduct(id, uuid.Nil, details, now)
}

func NewPrivate(id, ownerID uuid.UUID, details *Details, now time.Time) (*Product, error) {
	if ownerID == uuid.Nil {
		return nil, ErrInvalidOwner
	}
	return newProduct(id, ownerID, details, now)
}

func newProduct(id, ownerID uuid.UUID, details *Details, now time.Time) (*Product, error) {
	if err := details.validate(); err != nil {
		return nil, err
	}
	return &Product{id: id, ownerID: ownerID, details: details.clone(), createdAt: now, updatedAt: now}, nil
}

func Restore(id, ownerID uuid.UUID, details *Details, createdAt, updatedAt time.Time) *Product {
	return &Product{id: id, ownerID: ownerID, details: details.clone(), createdAt: createdAt, updatedAt: updatedAt}
}

func (p *Product) ID() uuid.UUID {
	return p.id
}

func (p *Product) OwnerID() uuid.UUID {
	return p.ownerID
}

func (p *Product) IsCatalog() bool {
	return p.ownerID == uuid.Nil
}

func (p *Product) VisibleTo(userID uuid.UUID) bool {
	return p.IsCatalog() || p.ownerID == userID
}

func (p *Product) EditableBy(userID uuid.UUID, isAdmin bool) bool {
	if p.IsCatalog() {
		return isAdmin
	}
	return p.ownerID == userID
}

func (p *Product) Details() Details {
	return p.details.clone()
}

func (p *Product) CreatedAt() time.Time {
	return p.createdAt
}

func (p *Product) UpdatedAt() time.Time {
	return p.updatedAt
}

func (p *Product) Update(details *Details, now time.Time) error {
	if err := details.validate(); err != nil {
		return err
	}
	p.details = details.clone()
	p.updatedAt = now
	return nil
}

func (d *Details) validate() error {
	switch {
	case d.Name.String() == "":
		return ErrInvalidName
	case len(d.Methods) == 0:
		return ErrInvalidMethods
	}
	if _, err := ParseType(d.Type.String()); err != nil {
		return err
	}
	if _, err := ParseRotation(d.Rotation.String()); err != nil {
		return err
	}
	for _, m := range d.Methods {
		if !slices.Contains(Methods, m) {
			return ErrInvalidMethods
		}
	}
	return nil
}

func (d *Details) clone() Details {
	c := *d
	c.Methods = slices.Clone(d.Methods)
	return c
}
