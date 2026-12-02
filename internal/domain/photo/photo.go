package photo

import (
	"time"

	"github.com/google/uuid"
)

type Data struct {
	ID        uuid.UUID
	OwnerID   uuid.UUID
	TreeID    uuid.UUID
	ProductID uuid.UUID
	CaseID    uuid.UUID
	File      File
	TakenOn   Date
	Caption   Caption
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Photo struct {
	data Data
}

func NewTreePhoto(id, ownerID, treeID uuid.UUID, file File, takenOn Date, now time.Time) (*Photo, error) {
	if treeID == uuid.Nil {
		return nil, ErrInvalidSubject
	}
	if takenOn.IsZero() || takenOn.After(DateOf(now)) {
		return nil, ErrInvalidTakenOn
	}
	return newPhoto(&Data{ID: id, OwnerID: ownerID, TreeID: treeID, File: file, TakenOn: takenOn, CreatedAt: now, UpdatedAt: now})
}

func NewLabel(id, ownerID, productID uuid.UUID, file File, now time.Time) (*Photo, error) {
	if productID == uuid.Nil {
		return nil, ErrInvalidSubject
	}
	return newPhoto(&Data{ID: id, OwnerID: ownerID, ProductID: productID, File: file, TakenOn: DateOf(now), CreatedAt: now, UpdatedAt: now})
}

func newPhoto(d *Data) (*Photo, error) {
	if d.OwnerID == uuid.Nil {
		return nil, ErrInvalidOwner
	}
	if err := d.File.validate(); err != nil {
		return nil, err
	}
	return &Photo{data: *d}, nil
}

func Restore(d *Data) *Photo {
	return &Photo{data: *d}
}

func (p *Photo) ID() uuid.UUID { return p.data.ID }

func (p *Photo) OwnerID() uuid.UUID { return p.data.OwnerID }

func (p *Photo) TreeID() uuid.UUID { return p.data.TreeID }

func (p *Photo) ProductID() uuid.UUID { return p.data.ProductID }

func (p *Photo) CaseID() uuid.UUID { return p.data.CaseID }

func (p *Photo) LinkCase(caseID uuid.UUID) error {
	if p.IsLabel() {
		return ErrInvalidSubject
	}
	p.data.CaseID = caseID
	return nil
}

func (p *Photo) IsLabel() bool { return p.data.ProductID != uuid.Nil }

func (p *Photo) OwnedBy(userID uuid.UUID) bool { return p.data.OwnerID == userID }

func (p *Photo) File() File { return p.data.File }

func (p *Photo) TakenOn() Date { return p.data.TakenOn }

func (p *Photo) Caption() Caption { return p.data.Caption }

func (p *Photo) CreatedAt() time.Time { return p.data.CreatedAt }

func (p *Photo) UpdatedAt() time.Time { return p.data.UpdatedAt }

func (p *Photo) ContentType(size Size) string {
	if size == Original {
		return p.data.File.Format.ContentType()
	}
	return JPEG.ContentType()
}

func (p *Photo) Describe(takenOn Date, caption Caption, now time.Time) error {
	if p.IsLabel() {
		return ErrInvalidSubject
	}
	if takenOn.IsZero() || takenOn.After(DateOf(now)) {
		return ErrInvalidTakenOn
	}
	p.data.TakenOn = takenOn
	p.data.Caption = caption
	p.data.UpdatedAt = now
	return nil
}
