package health

import (
	"slices"
	"time"

	"github.com/google/uuid"
)

type Diagnosis struct {
	Kind        Kind
	ProblemID   uuid.UUID
	ProblemName string
	Certainty   Certainty
}

func NewDiagnosis(kind Kind, problemID uuid.UUID, problemName string, certainty Certainty) (Diagnosis, error) {
	if _, err := ParseKind(kind.String()); err != nil {
		return Diagnosis{}, err
	}
	if _, err := ParseCertainty(certainty.String()); err != nil {
		return Diagnosis{}, err
	}
	name, ok := parseLine(problemName, MaxNameLength)
	if !ok {
		return Diagnosis{}, ErrInvalidProblemName
	}
	if problemID != uuid.Nil && name != "" {
		return Diagnosis{}, ErrInvalidDiagnosis
	}
	return Diagnosis{Kind: kind, ProblemID: problemID, ProblemName: name, Certainty: certainty}, nil
}

func (d Diagnosis) IsZero() bool { return d.Kind == "" }

type CaseDetails struct {
	NoticedOn Date
	Symptoms  Text
	Parts     Parts
}

type CaseTree struct {
	TreeID uuid.UUID
	Result Result
}

type CaseData struct {
	ID        uuid.UUID
	OwnerID   uuid.UUID
	Trees     []CaseTree
	Details   CaseDetails
	Diagnosis Diagnosis
	ClosedOn  Date
	Lessons   Text
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Case struct {
	data CaseData
}

func NewCase(id, ownerID uuid.UUID, treeIDs []uuid.UUID, details *CaseDetails, diagnosis Diagnosis, today Date, now time.Time) (*Case, error) {
	if ownerID == uuid.Nil {
		return nil, ErrInvalidOwner
	}
	if diagnosis.IsZero() {
		return nil, ErrInvalidKind
	}
	c := &Case{data: CaseData{ID: id, OwnerID: ownerID, Diagnosis: diagnosis, CreatedAt: now}}
	if err := c.set(treeIDs, details, today, now); err != nil {
		return nil, err
	}
	return c, nil
}

func RestoreCase(data *CaseData) *Case {
	d := *data
	d.Trees = slices.Clone(data.Trees)
	return &Case{data: d}
}

func (c *Case) set(treeIDs []uuid.UUID, details *CaseDetails, today Date, now time.Time) error {
	trees := uniqueIDs(treeIDs)
	if len(trees) == 0 {
		return ErrInvalidTrees
	}
	if details.NoticedOn.IsZero() || details.NoticedOn.After(today) {
		return ErrInvalidNoticedOn
	}
	c.data.Trees = make([]CaseTree, 0, len(trees))
	for _, id := range trees {
		c.data.Trees = append(c.data.Trees, CaseTree{TreeID: id})
	}
	c.data.Details = *details
	c.data.UpdatedAt = now
	return nil
}

func (c *Case) ID() uuid.UUID { return c.data.ID }

func (c *Case) OwnerID() uuid.UUID { return c.data.OwnerID }

func (c *Case) OwnedBy(userID uuid.UUID) bool { return c.data.OwnerID == userID }

func (c *Case) Data() CaseData {
	d := c.data
	d.Trees = slices.Clone(c.data.Trees)
	return d
}

func (c *Case) TreeIDs() []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(c.data.Trees))
	for _, t := range c.data.Trees {
		ids = append(ids, t.TreeID)
	}
	return ids
}

func (c *Case) Includes(treeID uuid.UUID) bool {
	return slices.ContainsFunc(c.data.Trees, func(t CaseTree) bool { return t.TreeID == treeID })
}

func (c *Case) IsOpen() bool { return c.data.ClosedOn.IsZero() }

func (c *Case) NoticedOn() Date { return c.data.Details.NoticedOn }

func (c *Case) Diagnosis() Diagnosis { return c.data.Diagnosis }

func (c *Case) Update(treeIDs []uuid.UUID, details *CaseDetails, today Date, now time.Time) error {
	if !c.IsOpen() {
		return ErrCaseClosed
	}
	return c.set(treeIDs, details, today, now)
}

func (c *Case) Diagnose(d Diagnosis, now time.Time) (bool, error) {
	if !c.IsOpen() {
		return false, ErrCaseClosed
	}
	if d.IsZero() {
		return false, ErrInvalidKind
	}
	if d == c.data.Diagnosis {
		return false, nil
	}
	c.data.Diagnosis = d
	c.data.UpdatedAt = now
	return true, nil
}

func (c *Case) Close(closedOn Date, results map[uuid.UUID]Result, lessons Text, today Date, now time.Time) error {
	if !c.IsOpen() {
		return ErrCaseClosed
	}
	if closedOn.IsZero() || closedOn.After(today) || closedOn.Before(c.data.Details.NoticedOn) {
		return ErrInvalidClosedOn
	}
	trees := slices.Clone(c.data.Trees)
	for i := range trees {
		r, ok := results[trees[i].TreeID]
		if !ok || r == NoResult {
			return ErrMissingResult
		}
		if _, err := ParseResult(r.String()); err != nil {
			return err
		}
		trees[i].Result = r
	}
	c.data.Trees, c.data.ClosedOn, c.data.Lessons, c.data.UpdatedAt = trees, closedOn, lessons, now
	return nil
}

func (c *Case) Reopen(now time.Time) error {
	if c.IsOpen() {
		return ErrCaseOpen
	}
	for i := range c.data.Trees {
		c.data.Trees[i].Result = NoResult
	}
	c.data.ClosedOn, c.data.UpdatedAt = Date{}, now
	return nil
}

func uniqueIDs(ids []uuid.UUID) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if id != uuid.Nil && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}
