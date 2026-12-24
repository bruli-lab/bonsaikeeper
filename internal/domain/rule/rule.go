package rule

import (
	"slices"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/species"
	"github.com/google/uuid"
)

type Details struct {
	Trigger    Trigger
	Title      Title
	AllSpecies bool
	SpeciesIDs []uuid.UUID
	Months     Months
	Products   []care.ProductDose
	Method     product.Method
	Notes      care.Notes
	ReplacesID uuid.UUID
	ProblemID  uuid.UUID
}

func (d *Details) normalize() (Details, error) {
	out := *d
	if _, err := ParseTrigger(d.Trigger.String()); err != nil {
		return Details{}, err
	}
	if d.Trigger != Disease {
		out.ProblemID = uuid.Nil
	}
	if err := d.checkReplaced(); err != nil {
		return Details{}, err
	}
	out.SpeciesIDs = nil
	if !d.AllSpecies {
		for _, id := range d.SpeciesIDs {
			if id != uuid.Nil && !slices.Contains(out.SpeciesIDs, id) {
				out.SpeciesIDs = append(out.SpeciesIDs, id)
			}
		}
		if len(out.SpeciesIDs) == 0 {
			return Details{}, ErrNoSpecies
		}
	}
	out.Products = slices.Clone(d.Products)
	if len(d.Products) == 0 {
		out.Method = ""
		if d.Notes.String() == "" {
			return Details{}, ErrMissingNotes
		}
		return out, nil
	}
	if err := care.ValidateProducts(d.Products); err != nil {
		return Details{}, err
	}
	if _, err := care.ParseMethod(d.Method.String()); err != nil {
		return Details{}, err
	}
	return out, nil
}

func (d *Details) checkReplaced() error {
	if d.ReplacesID == uuid.Nil {
		return nil
	}
	if len(d.Products) == 0 || slices.ContainsFunc(d.Products, func(p care.ProductDose) bool { return p.ProductID == d.ReplacesID }) {
		return ErrInvalidReplaced
	}
	return nil
}

type Data struct {
	ID        uuid.UUID
	OwnerID   uuid.UUID
	Details   Details
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Rule struct{ data Data }

func New(id, ownerID uuid.UUID, details *Details, now time.Time) (*Rule, error) {
	if ownerID == uuid.Nil {
		return nil, ErrInvalidOwner
	}
	d, err := details.normalize()
	if err != nil {
		return nil, err
	}
	return &Rule{data: Data{ID: id, OwnerID: ownerID, Details: d, CreatedAt: now, UpdatedAt: now}}, nil
}

func Restore(data *Data) *Rule { return &Rule{data: *data} }

func (r *Rule) ID() uuid.UUID { return r.data.ID }

func (r *Rule) OwnerID() uuid.UUID { return r.data.OwnerID }

func (r *Rule) OwnedBy(userID uuid.UUID) bool { return r.data.OwnerID == userID }

func (r *Rule) CreatedAt() time.Time { return r.data.CreatedAt }

func (r *Rule) UpdatedAt() time.Time { return r.data.UpdatedAt }

func (r *Rule) Details() Details {
	d := r.data.Details
	d.SpeciesIDs, d.Products = slices.Clone(d.SpeciesIDs), slices.Clone(d.Products)
	return d
}

func (r *Rule) Update(details *Details, now time.Time) error {
	d, err := details.normalize()
	if err != nil {
		return err
	}
	r.data.Details, r.data.UpdatedAt = d, now
	return nil
}

func (r *Rule) Matches(speciesID uuid.UUID, scientificNames map[uuid.UUID]string) bool {
	d := &r.data.Details
	return d.AllSpecies || slices.ContainsFunc(d.SpeciesIDs, func(id uuid.UUID) bool {
		return id == speciesID || species.Covers(scientificNames[id], scientificNames[speciesID])
	})
}
