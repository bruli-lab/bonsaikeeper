package memo

import (
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/google/uuid"
)

const MaxTitleLength = 120

type Title struct{ value string }

func ParseTitle(value string) (Title, error) {
	value = strings.Join(strings.Fields(value), " ")
	if value == "" || !utf8.ValidString(value) || utf8.RuneCountInString(value) > MaxTitleLength || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return Title{}, ErrInvalidTitle
	}
	return Title{value: value}, nil
}

func (t Title) String() string { return t.value }

type Details struct {
	Title Title
	Notes care.Notes
}

type Data struct {
	ID            uuid.UUID
	OwnerID       uuid.UUID
	Details       Details
	TreeIDs       []uuid.UUID
	CaseID        uuid.UUID
	Repeat        care.Repeat
	StartOn       care.Date
	NextOn        care.Date
	PostponedTo   care.Date
	Postponements int
	RemindedAt    time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type Memo struct{ data Data }

func New(id, ownerID uuid.UUID, details *Details, treeIDs []uuid.UUID, repeat care.Repeat, on, today care.Date, now time.Time) (*Memo, error) {
	if ownerID == uuid.Nil {
		return nil, ErrInvalidOwner
	}
	m := &Memo{data: Data{ID: id, OwnerID: ownerID, CreatedAt: now}}
	if on.Before(today) {
		return nil, ErrInvalidDueOn
	}
	if err := m.set(details, treeIDs, repeat, on, now); err != nil {
		return nil, err
	}
	return m, nil
}

func Restore(data *Data) *Memo {
	d := *data
	d.TreeIDs = slices.Clone(data.TreeIDs)
	return &Memo{data: d}
}

func (m *Memo) ID() uuid.UUID { return m.data.ID }

func (m *Memo) OwnerID() uuid.UUID { return m.data.OwnerID }

func (m *Memo) OwnedBy(userID uuid.UUID) bool { return m.data.OwnerID == userID }

func (m *Memo) Details() Details { return m.data.Details }

func (m *Memo) TreeIDs() []uuid.UUID { return slices.Clone(m.data.TreeIDs) }

func (m *Memo) Includes(treeID uuid.UUID) bool { return slices.Contains(m.data.TreeIDs, treeID) }

func (m *Memo) CaseID() uuid.UUID { return m.data.CaseID }

func (m *Memo) LinkCase(caseID uuid.UUID) { m.data.CaseID = caseID }

func (m *Memo) Repeat() care.Repeat { return m.data.Repeat }

func (m *Memo) StartOn() care.Date { return m.data.StartOn }

func (m *Memo) NextOn() care.Date { return m.data.NextOn }

func (m *Memo) PostponedTo() care.Date { return m.data.PostponedTo }

func (m *Memo) Postponements() int { return m.data.Postponements }

func (m *Memo) RemindedAt() time.Time { return m.data.RemindedAt }

func (m *Memo) CreatedAt() time.Time { return m.data.CreatedAt }

func (m *Memo) UpdatedAt() time.Time { return m.data.UpdatedAt }

func (m *Memo) DueOn() care.Date {
	if !m.data.PostponedTo.IsZero() {
		return m.data.PostponedTo
	}
	return m.data.NextOn
}

func (m *Memo) Update(details *Details, treeIDs []uuid.UUID, repeat care.Repeat, on, today care.Date, now time.Time) error {
	previous := m.data
	keep := repeat == previous.Repeat && on == m.DueOn()
	if !keep && on.Before(today) {
		return ErrInvalidDueOn
	}
	start := on
	if keep {
		start = previous.StartOn
	}
	if err := m.set(details, treeIDs, repeat, start, now); err != nil {
		m.data = previous
		return err
	}
	if keep {
		m.data.NextOn, m.data.PostponedTo, m.data.Postponements = previous.NextOn, previous.PostponedTo, previous.Postponements
	}
	return nil
}

func (m *Memo) Postpone(to, today care.Date, now time.Time) error {
	if to.IsZero() || to.Before(today) {
		return ErrInvalidDueOn
	}
	if to.After(m.DueOn()) {
		m.data.Postponements++
	}
	m.data.PostponedTo = to
	if to == m.data.NextOn {
		m.data.PostponedTo = care.Date{}
	}
	m.data.UpdatedAt = now
	return nil
}

func (m *Memo) Do(doneID uuid.UUID, doneOn, today care.Date, now time.Time) (*Done, bool, error) {
	if doneOn.IsZero() || doneOn.After(today) {
		return nil, false, ErrInvalidDoneOn
	}
	done := &Done{data: DoneData{
		ID: doneID, OwnerID: m.data.OwnerID, MemoID: m.data.ID, Details: m.data.Details, TreeIDs: slices.Clone(m.data.TreeIDs),
		CaseID: m.data.CaseID, DueOn: m.DueOn(), DoneOn: doneOn, CreatedAt: now,
	}}
	m.data.UpdatedAt = now
	limit := m.data.NextOn
	if doneOn.After(limit) {
		limit = doneOn
	}
	next, ok := m.data.Repeat.After(m.data.StartOn, limit)
	if !ok {
		return done, true, nil
	}
	m.data.NextOn, m.data.PostponedTo, m.data.Postponements = next, care.Date{}, 0
	return done, false, nil
}

func (m *Memo) Occurrences(until care.Date, limit int) []care.Date {
	due := m.DueOn()
	if limit < 1 || due.After(until) {
		return nil
	}
	out := []care.Date{due}
	last := m.data.NextOn
	if due.After(last) {
		last = due
	}
	for len(out) < limit {
		next, ok := m.data.Repeat.After(m.data.StartOn, last)
		if !ok || next.After(until) {
			break
		}
		out = append(out, next)
		last = next
	}
	return out
}

func (m *Memo) ReminderSlot(now time.Time, at time.Duration) (slot time.Time, due bool) {
	return care.ReminderSlot(m.DueOn(), m.data.RemindedAt, now, at)
}

func (m *Memo) MarkReminded(at time.Time) { m.data.RemindedAt = at }

func (m *Memo) set(details *Details, treeIDs []uuid.UUID, repeat care.Repeat, on care.Date, now time.Time) error {
	if details.Title.String() == "" {
		return ErrInvalidTitle
	}
	if on.IsZero() {
		return ErrInvalidDueOn
	}
	if err := repeat.Validate(on); err != nil {
		return err
	}
	trees := make([]uuid.UUID, 0, len(treeIDs))
	for _, id := range treeIDs {
		if id == uuid.Nil {
			return ErrInvalidTree
		}
		if !slices.Contains(trees, id) {
			trees = append(trees, id)
		}
	}
	slices.SortFunc(trees, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	if len(trees) == 0 {
		trees = nil
	}
	m.data.Details, m.data.TreeIDs, m.data.Repeat = *details, trees, repeat
	m.data.StartOn, m.data.NextOn, m.data.PostponedTo, m.data.Postponements = on, on, care.Date{}, 0
	m.data.UpdatedAt = now
	return nil
}

type DoneData struct {
	ID        uuid.UUID
	OwnerID   uuid.UUID
	MemoID    uuid.UUID
	Details   Details
	TreeIDs   []uuid.UUID
	CaseID    uuid.UUID
	DueOn     care.Date
	DoneOn    care.Date
	CreatedAt time.Time
}

type Done struct{ data DoneData }

func RestoreDone(data *DoneData) *Done {
	d := *data
	d.TreeIDs = slices.Clone(data.TreeIDs)
	return &Done{data: d}
}

func (d *Done) ID() uuid.UUID { return d.data.ID }

func (d *Done) OwnerID() uuid.UUID { return d.data.OwnerID }

func (d *Done) OwnedBy(userID uuid.UUID) bool { return d.data.OwnerID == userID }

func (d *Done) MemoID() uuid.UUID { return d.data.MemoID }

func (d *Done) Details() Details { return d.data.Details }

func (d *Done) TreeIDs() []uuid.UUID { return slices.Clone(d.data.TreeIDs) }

func (d *Done) CaseID() uuid.UUID { return d.data.CaseID }

func (d *Done) DueOn() care.Date { return d.data.DueOn }

func (d *Done) DoneOn() care.Date { return d.data.DoneOn }

func (d *Done) CreatedAt() time.Time { return d.data.CreatedAt }
