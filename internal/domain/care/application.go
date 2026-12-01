package care

import (
	"slices"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/google/uuid"
)

type Details struct {
	Products  []ProductDose
	AppliedOn Date
	Method    product.Method
	Notes     Notes
}

func (d *Details) clone() Details {
	c := *d
	c.Products = slices.Clone(d.Products)
	return c
}

type Data struct {
	ID         uuid.UUID
	OwnerID    uuid.UUID
	Details    Details
	SpeciesIDs []uuid.UUID
	TreeIDs    []uuid.UUID
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type Application struct {
	id         uuid.UUID
	ownerID    uuid.UUID
	details    Details
	speciesIDs []uuid.UUID
	treeIDs    []uuid.UUID
	createdAt  time.Time
	updatedAt  time.Time
}

func New(id, ownerID uuid.UUID, details *Details, speciesIDs, treeIDs []uuid.UUID, now time.Time) (*Application, error) {
	if ownerID == uuid.Nil {
		return nil, ErrInvalidOwner
	}
	if err := details.validate(now); err != nil {
		return nil, err
	}
	species := uniqueIDs(speciesIDs)
	if len(species) == 0 {
		return nil, ErrInvalidSpecies
	}
	trees := uniqueIDs(treeIDs)
	if len(trees) == 0 {
		return nil, ErrNoTrees
	}
	return &Application{id: id, ownerID: ownerID, details: details.clone(), speciesIDs: species, treeIDs: trees, createdAt: now, updatedAt: now}, nil
}

func Restore(data *Data) *Application {
	return &Application{
		id: data.ID, ownerID: data.OwnerID, details: data.Details.clone(), speciesIDs: slices.Clone(data.SpeciesIDs), treeIDs: slices.Clone(data.TreeIDs),
		createdAt: data.CreatedAt, updatedAt: data.UpdatedAt,
	}
}

func (a *Application) ID() uuid.UUID { return a.id }

func (a *Application) OwnerID() uuid.UUID { return a.ownerID }

func (a *Application) OwnedBy(userID uuid.UUID) bool { return a.ownerID == userID }

func (a *Application) Details() Details { return a.details.clone() }

func (a *Application) SpeciesIDs() []uuid.UUID { return slices.Clone(a.speciesIDs) }

func (a *Application) TreeIDs() []uuid.UUID { return slices.Clone(a.treeIDs) }

func (a *Application) Includes(treeID uuid.UUID) bool { return slices.Contains(a.treeIDs, treeID) }

func (a *Application) CreatedAt() time.Time { return a.createdAt }

func (a *Application) UpdatedAt() time.Time { return a.updatedAt }

func (a *Application) Update(details *Details, now time.Time) error {
	if err := details.validate(now); err != nil {
		return err
	}
	a.details = details.clone()
	a.updatedAt = now
	return nil
}

func (d *Details) validate(now time.Time) error {
	if err := validateProducts(d.Products); err != nil {
		return err
	}
	if d.AppliedOn.IsZero() || d.AppliedOn.After(DateOf(now)) {
		return ErrInvalidAppliedOn
	}
	_, err := ParseMethod(d.Method.String())
	return err
}
