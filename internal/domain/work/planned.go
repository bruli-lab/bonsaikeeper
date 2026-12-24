package work

import (
	"slices"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/google/uuid"
)

type PlannedData struct {
	ID            uuid.UUID
	OwnerID       uuid.UUID
	TreeIDs       []uuid.UUID
	DoneTreeIDs   []uuid.UUID
	Yearly        care.Date
	TemplateID    uuid.UUID
	Postponements int
	CaseID        uuid.UUID
	Details       Details
	RemindedAt    time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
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
	d.DoneTreeIDs = slices.Clone(data.DoneTreeIDs)
	return &Planned{data: d}
}

func (p *Planned) ID() uuid.UUID { return p.data.ID }

func (p *Planned) OwnerID() uuid.UUID { return p.data.OwnerID }

func (p *Planned) OwnedBy(userID uuid.UUID) bool { return p.data.OwnerID == userID }

func (p *Planned) TreeIDs() []uuid.UUID { return slices.Clone(p.data.TreeIDs) }

func (p *Planned) Includes(treeID uuid.UUID) bool { return slices.Contains(p.data.TreeIDs, treeID) }

func (p *Planned) DoneTreeIDs() []uuid.UUID { return slices.Clone(p.data.DoneTreeIDs) }

func (p *Planned) PendingTreeIDs() []uuid.UUID {
	return slices.DeleteFunc(slices.Clone(p.data.TreeIDs), func(id uuid.UUID) bool { return slices.Contains(p.data.DoneTreeIDs, id) })
}

func (p *Planned) IsPending(treeID uuid.UUID) bool {
	return p.Includes(treeID) && !slices.Contains(p.data.DoneTreeIDs, treeID)
}

func (p *Planned) Yearly() care.Date { return p.data.Yearly }

func (p *Planned) IsYearly() bool { return !p.data.Yearly.IsZero() }

func (p *Planned) SetYearly(yearly bool) {
	switch {
	case yearly && !p.IsYearly():
		p.data.Yearly = p.data.Details.On
	case !yearly && p.IsYearly():
		p.data.TreeIDs, p.data.DoneTreeIDs, p.data.Yearly = p.PendingTreeIDs(), nil, care.Date{}
	}
}

func (p *Planned) TemplateID() uuid.UUID { return p.data.TemplateID }

func (p *Planned) FromTemplate(templateID uuid.UUID) { p.data.TemplateID = templateID }

func (p *Planned) AddTrees(treeIDs []uuid.UUID, now time.Time) error {
	trees, err := plannedTrees(append(p.TreeIDs(), treeIDs...))
	if err != nil {
		return err
	}
	p.data.TreeIDs, p.data.UpdatedAt = trees, now
	return nil
}

func (p *Planned) Finished() bool { return len(p.data.TreeIDs) == 0 }

func (p *Planned) CaseID() uuid.UUID { return p.data.CaseID }

func (p *Planned) LinkCase(caseID uuid.UUID) { p.data.CaseID = caseID }

func (p *Planned) Details() Details { return p.data.Details }

func (p *Planned) DueOn() care.Date { return p.data.Details.On }

func (p *Planned) Postponements() int { return p.data.Postponements }

func (p *Planned) RemindedAt() time.Time { return p.data.RemindedAt }

func (p *Planned) ReminderSlot(now time.Time, at time.Duration) (slot time.Time, due bool) {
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
	if details.On != p.data.Details.On {
		p.data.Postponements = 0
	}
	p.data.TreeIDs, p.data.Details, p.data.UpdatedAt = trees, *details, now
	p.data.DoneTreeIDs = slices.DeleteFunc(p.data.DoneTreeIDs, func(id uuid.UUID) bool { return !slices.Contains(trees, id) })
	if p.IsYearly() {
		p.data.Yearly = details.On
		if len(p.PendingTreeIDs()) == 0 {
			p.nextYear(today)
		}
	}
	return nil
}

func (p *Planned) Postpone(to, today care.Date, now time.Time) error {
	if to.IsZero() || to.Before(today) {
		return ErrInvalidDueOn
	}
	if to.After(p.data.Details.On) {
		p.data.Postponements++
	}
	p.data.Details.On, p.data.UpdatedAt = to, now
	return nil
}

func (p *Planned) Do(treeIDs []uuid.UUID, newID func() uuid.UUID, doneOn, today care.Date, now time.Time) ([]*Work, error) {
	done := p.PendingTreeIDs()
	if treeIDs != nil {
		trees, err := plannedTrees(treeIDs)
		if err != nil {
			return nil, err
		}
		for _, id := range trees {
			if !p.IsPending(id) {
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
	p.data.UpdatedAt = now
	if !p.IsYearly() {
		p.data.TreeIDs = slices.DeleteFunc(slices.Clone(p.data.TreeIDs), func(id uuid.UUID) bool { return slices.Contains(done, id) })
		return works, nil
	}
	p.data.DoneTreeIDs = append(p.data.DoneTreeIDs, done...)
	slices.SortFunc(p.data.DoneTreeIDs, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	if len(p.PendingTreeIDs()) == 0 {
		p.nextYear(doneOn)
	}
	return works, nil
}

func (p *Planned) nextYear(doneOn care.Date) {
	next := p.data.Yearly.AddYears(1)
	for !next.After(doneOn) || !next.After(p.data.Details.On) {
		next = next.AddYears(1)
	}
	p.data.Yearly, p.data.Details.On, p.data.DoneTreeIDs, p.data.Postponements = next, next, nil, 0
}
