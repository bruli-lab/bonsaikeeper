package work

import (
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/google/uuid"
)

type Details struct {
	Kind  Kind
	On    care.Date
	Notes care.Notes
}

func ParseNotes(value string) (care.Notes, error) {
	notes, err := care.ParseNotes(value)
	if err != nil {
		return care.Notes{}, ErrInvalidNotes
	}
	return notes, nil
}

func (d *Details) validate() error {
	if _, err := ParseKind(d.Kind.String()); err != nil {
		return err
	}
	if d.Kind == Other && d.Notes.String() == "" {
		return ErrMissingNotes
	}
	return nil
}

type WorkData struct {
	ID        uuid.UUID
	OwnerID   uuid.UUID
	TreeID    uuid.UUID
	CaseID    uuid.UUID
	Details   Details
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Work struct {
	data WorkData
}

func NewWork(id, ownerID, treeID uuid.UUID, details *Details, today care.Date, now time.Time) (*Work, error) {
	if ownerID == uuid.Nil {
		return nil, ErrInvalidOwner
	}
	if treeID == uuid.Nil {
		return nil, ErrInvalidTree
	}
	w := &Work{data: WorkData{ID: id, OwnerID: ownerID, TreeID: treeID, CreatedAt: now}}
	if err := w.Update(details, today, now); err != nil {
		return nil, err
	}
	return w, nil
}

func RestoreWork(data *WorkData) *Work {
	return &Work{data: *data}
}

func (w *Work) ID() uuid.UUID { return w.data.ID }

func (w *Work) OwnerID() uuid.UUID { return w.data.OwnerID }

func (w *Work) OwnedBy(userID uuid.UUID) bool { return w.data.OwnerID == userID }

func (w *Work) TreeID() uuid.UUID { return w.data.TreeID }

func (w *Work) CaseID() uuid.UUID { return w.data.CaseID }

func (w *Work) LinkCase(caseID uuid.UUID) { w.data.CaseID = caseID }

func (w *Work) Details() Details { return w.data.Details }

func (w *Work) CreatedAt() time.Time { return w.data.CreatedAt }

func (w *Work) UpdatedAt() time.Time { return w.data.UpdatedAt }

func (w *Work) Update(details *Details, today care.Date, now time.Time) error {
	if err := details.validate(); err != nil {
		return err
	}
	if details.On.IsZero() || details.On.After(today) {
		return ErrInvalidDoneOn
	}
	w.data.Details, w.data.UpdatedAt = *details, now
	return nil
}
