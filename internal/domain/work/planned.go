package work

import (
	"slices"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/google/uuid"
)

type PlannedData struct {
	ID         uuid.UUID
	OwnerID    uuid.UUID
	TreeIDs    []uuid.UUID
	CaseID     uuid.UUID
	Details    Details
	RemindedAt time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type Planned struct {
	data PlannedData
}

func plannedTrees(treeIDs []uuid.UUID) ([]uuid.UUID, error) {
	if len(treeIDs) == 0 {
		return nil, ErrNoTrees
	}
	out := slices.Clone(treeIDs)
	if slices.Contains(out, uuid.Nil) {
		return nil, ErrInvalidTree
	}
	slices.SortFunc(out, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	return slices.Compact(out), nil
}

func NewPlanned(id, ownerID uuid.UUID, treeIDs []uuid.UUID, details *Details, today care.Date, now time.Time) (*Planned, error) {
	if ownerID == uuid.Nil {
		return nil, ErrInvalidOwner
	}
	trees, err := plannedTrees(treeIDs)
	if err != nil {
		return nil, err
	}
	if verr := details.validate(); verr != nil {
		return nil, verr
	}
	if details.On.IsZero() || details.On.Before(today) {
		return nil, ErrInvalidDueOn
	}
	return &Planned{data: PlannedData{ID: id, OwnerID: ownerID, TreeIDs: trees, Details: *details, CreatedAt: now, UpdatedAt: now}}, nil
}

func RestorePlanned(data *PlannedData) *Planned {
	d := *data
	d.TreeIDs = slices.Clone(data.TreeIDs)
	return &Planned{data: d}
}

func (p *Planned) ID() uuid.UUID { return p.data.ID }

func (p *Planned) OwnerID() uuid.UUID { return p.data.OwnerID }

func (p *Planned) OwnedBy(userID uuid.UUID) bool { return p.data.OwnerID == userID }

func (p *Planned) TreeIDs() []uuid.UUID { return slices.Clone(p.data.TreeIDs) }

func (p *Planned) Includes(treeID uuid.UUID) bool { return slices.Contains(p.data.TreeIDs, treeID) }

func (p *Planned) Finished() bool { return len(p.data.TreeIDs) == 0 }

func (p *Planned) CaseID() uuid.UUID { return p.data.CaseID }

func (p *Planned) LinkCase(caseID uuid.UUID) { p.data.CaseID = caseID }

func (p *Planned) Details() Details { return p.data.Details }

func (p *Planned) DueOn() care.Date { return p.data.Details.On }

func (p *Planned) RemindedAt() time.Time { return p.data.RemindedAt }

func (p *Planned) ReminderSlot(now time.Time, at time.Duration) (slot time.Time, repeated, due bool) {
	return care.ReminderSlot(p.DueOn(), p.data.RemindedAt, now, at)
}

func (p *Planned) MarkReminded(at time.Time) {
	p.data.RemindedAt = at
}

func (p *Planned) CreatedAt() time.Time { return p.data.CreatedAt }

func (p *Planned) UpdatedAt() time.Time { return p.data.UpdatedAt }

func (p *Planned) Update(details *Details, treeIDs []uuid.UUID, today care.Date, now time.Time) error {
	trees, err := plannedTrees(treeIDs)
	if err != nil {
		return err
	}
	if verr := details.validate(); verr != nil {
		return verr
	}
	if details.On.IsZero() || (details.On.Before(today) && details.On != p.data.Details.On) {
		return ErrInvalidDueOn
	}
	p.data.TreeIDs, p.data.Details, p.data.UpdatedAt = trees, *details, now
	return nil
}

func (p *Planned) Postpone(to, today care.Date, now time.Time) error {
	if to.IsZero() || to.Before(today) {
		return ErrInvalidDueOn
	}
	p.data.Details.On, p.data.UpdatedAt = to, now
	return nil
}

func (p *Planned) Do(treeIDs []uuid.UUID, newID func() uuid.UUID, doneOn, today care.Date, now time.Time) ([]*Work, error) {
	done := p.data.TreeIDs
	if treeIDs != nil {
		trees, err := plannedTrees(treeIDs)
		if err != nil {
			return nil, err
		}
		for _, id := range trees {
			if !p.Includes(id) {
				return nil, ErrTreeNotPlanned
			}
		}
		done = trees
	}
	details := p.data.Details
	details.On = doneOn
	works := make([]*Work, 0, len(done))
	for _, treeID := range done {
		w, err := NewWork(newID(), p.data.OwnerID, treeID, &details, today, now)
		if err != nil {
			return nil, err
		}
		w.LinkCase(p.data.CaseID)
		works = append(works, w)
	}
	p.data.TreeIDs = slices.DeleteFunc(slices.Clone(p.data.TreeIDs), func(id uuid.UUID) bool { return slices.Contains(done, id) })
	p.data.UpdatedAt = now
	return works, nil
}
