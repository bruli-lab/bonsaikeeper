package work

import (
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/google/uuid"
)

type PlannedData struct {
	ID        uuid.UUID
	OwnerID   uuid.UUID
	TreeID    uuid.UUID
	CaseID    uuid.UUID
	Details   Details
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Planned struct {
	data PlannedData
}

func NewPlanned(id, ownerID, treeID uuid.UUID, details *Details, today care.Date, now time.Time) (*Planned, error) {
	if ownerID == uuid.Nil {
		return nil, ErrInvalidOwner
	}
	if treeID == uuid.Nil {
		return nil, ErrInvalidTree
	}
	if err := details.validate(); err != nil {
		return nil, err
	}
	if details.On.IsZero() || details.On.Before(today) {
		return nil, ErrInvalidDueOn
	}
	return &Planned{data: PlannedData{ID: id, OwnerID: ownerID, TreeID: treeID, Details: *details, CreatedAt: now, UpdatedAt: now}}, nil
}

func RestorePlanned(data *PlannedData) *Planned {
	return &Planned{data: *data}
}

func (p *Planned) ID() uuid.UUID { return p.data.ID }

func (p *Planned) OwnerID() uuid.UUID { return p.data.OwnerID }

func (p *Planned) OwnedBy(userID uuid.UUID) bool { return p.data.OwnerID == userID }

func (p *Planned) TreeID() uuid.UUID { return p.data.TreeID }

func (p *Planned) CaseID() uuid.UUID { return p.data.CaseID }

func (p *Planned) LinkCase(caseID uuid.UUID) { p.data.CaseID = caseID }

func (p *Planned) Details() Details { return p.data.Details }

func (p *Planned) DueOn() care.Date { return p.data.Details.On }

func (p *Planned) CreatedAt() time.Time { return p.data.CreatedAt }

func (p *Planned) UpdatedAt() time.Time { return p.data.UpdatedAt }

func (p *Planned) Update(details *Details, today care.Date, now time.Time) error {
	if err := details.validate(); err != nil {
		return err
	}
	if details.On.IsZero() || (details.On.Before(today) && details.On != p.data.Details.On) {
		return ErrInvalidDueOn
	}
	p.data.Details, p.data.UpdatedAt = *details, now
	return nil
}

func (p *Planned) Postpone(to, today care.Date, now time.Time) error {
	if to.IsZero() || to.Before(today) {
		return ErrInvalidDueOn
	}
	p.data.Details.On, p.data.UpdatedAt = to, now
	return nil
}

func (p *Planned) Do(workID uuid.UUID, doneOn, today care.Date, now time.Time) (*Work, error) {
	details := p.data.Details
	details.On = doneOn
	w, err := NewWork(workID, p.data.OwnerID, p.data.TreeID, &details, today, now)
	if err != nil {
		return nil, err
	}
	w.LinkCase(p.data.CaseID)
	return w, nil
}
