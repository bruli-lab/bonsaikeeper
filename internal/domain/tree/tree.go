package tree

import (
	"time"

	"github.com/google/uuid"
)

type Details struct {
	Name       Name
	SpeciesID  uuid.UUID
	AcquiredOn Date
	Source     Source
	Status     Status
	Notes      Notes
}

type Tree struct {
	id        uuid.UUID
	ownerID   uuid.UUID
	details   Details
	cover     uuid.UUID
	createdAt time.Time
	updatedAt time.Time
	deletedAt time.Time
}

func New(id, ownerID uuid.UUID, details *Details, now time.Time) (*Tree, error) {
	if ownerID == uuid.Nil {
		return nil, ErrInvalidOwner
	}
	if err := details.validate(now); err != nil {
		return nil, err
	}
	return &Tree{id: id, ownerID: ownerID, details: *details, createdAt: now, updatedAt: now}, nil
}

func Restore(id, ownerID uuid.UUID, details *Details, cover uuid.UUID, createdAt, updatedAt, deletedAt time.Time) *Tree {
	return &Tree{id: id, ownerID: ownerID, details: *details, cover: cover, createdAt: createdAt, updatedAt: updatedAt, deletedAt: deletedAt}
}

func (t *Tree) Delete(now time.Time) {
	t.deletedAt = now
	t.updatedAt = now
}

func (t *Tree) Recover(now time.Time) {
	t.deletedAt = time.Time{}
	t.updatedAt = now
}

func (t *Tree) Deleted() bool {
	return !t.deletedAt.IsZero()
}

func (t *Tree) DeletedAt() time.Time {
	return t.deletedAt
}

func (t *Tree) IsActive() bool {
	return t.details.Status == Active && !t.Deleted()
}

func (t *Tree) Cover() uuid.UUID {
	return t.cover
}

func (t *Tree) SetCover(photoID uuid.UUID, now time.Time) {
	t.cover = photoID
	t.updatedAt = now
}

func (t *Tree) ID() uuid.UUID {
	return t.id
}

func (t *Tree) OwnerID() uuid.UUID {
	return t.ownerID
}

func (t *Tree) OwnedBy(userID uuid.UUID) bool {
	return t.ownerID == userID
}

func (t *Tree) Details() Details {
	return t.details
}

func (t *Tree) CreatedAt() time.Time {
	return t.createdAt
}

func (t *Tree) UpdatedAt() time.Time {
	return t.updatedAt
}

func (t *Tree) Update(details *Details, now time.Time) error {
	if err := details.validate(now); err != nil {
		return err
	}
	t.details = *details
	t.updatedAt = now
	return nil
}

func (d *Details) validate(now time.Time) error {
	switch {
	case d.Name.String() == "":
		return ErrInvalidName
	case d.SpeciesID == uuid.Nil:
		return ErrInvalidSpecies
	case d.AcquiredOn.After(DateOf(now)):
		return ErrInvalidAcquiredOn
	}
	if _, err := ParseSource(d.Source.String()); err != nil {
		return err
	}
	_, err := ParseStatus(d.Status.String())
	return err
}
