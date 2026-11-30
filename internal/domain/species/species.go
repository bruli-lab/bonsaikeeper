package species

import (
	"time"

	"github.com/google/uuid"
)

type Names struct {
	Catalan Name
	English Name
}

func (n Names) For(locale string) string {
	if locale == "ca" {
		return n.Catalan.String()
	}
	return n.English.String()
}

type Details struct {
	ScientificName ScientificName
	Names          Names
	Family         Family
	Group          Group
	Foliage        Foliage
}

type Species struct {
	id        uuid.UUID
	details   Details
	createdAt time.Time
	updatedAt time.Time
}

func New(id uuid.UUID, details *Details, now time.Time) (*Species, error) {
	if err := details.validate(); err != nil {
		return nil, err
	}
	return &Species{id: id, details: *details, createdAt: now, updatedAt: now}, nil
}

func Restore(id uuid.UUID, details *Details, createdAt, updatedAt time.Time) *Species {
	return &Species{id: id, details: *details, createdAt: createdAt, updatedAt: updatedAt}
}

func (s *Species) ID() uuid.UUID {
	return s.id
}

func (s *Species) Details() Details {
	return s.details
}

func (s *Species) CreatedAt() time.Time {
	return s.createdAt
}

func (s *Species) UpdatedAt() time.Time {
	return s.updatedAt
}

func (s *Species) Update(details *Details, now time.Time) error {
	if err := details.validate(); err != nil {
		return err
	}
	s.details = *details
	s.updatedAt = now
	return nil
}

func (d *Details) validate() error {
	switch {
	case d.ScientificName.String() == "":
		return ErrInvalidScientificName
	case d.Names.Catalan.String() == "", d.Names.English.String() == "":
		return ErrInvalidName
	case d.Family.String() == "":
		return ErrInvalidFamily
	}
	if _, err := ParseGroup(d.Group.String()); err != nil {
		return err
	}
	if _, err := ParseFoliage(d.Foliage.String()); err != nil {
		return err
	}
	return nil
}
