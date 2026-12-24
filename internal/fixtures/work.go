package fixtures

import (
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/google/uuid"
)

var (
	DefaultTreeID        = uuid.MustParse("5d1e3f5a-7b9c-4d1e-8f2a-4b6c8d0e2f4a")
	DefaultOwnerID       = uuid.MustParse("6f1c2d3e-4b5a-4c7d-8e9f-0a1b2c3d4e5f")
	DefaultWorkID        = uuid.MustParse("7a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d")
	DefaultPlannedWorkID = uuid.MustParse("8b3c4d5e-6f7a-4b8c-9d0e-1f2a3b4c5d6e")
)

type WorkDetailsBuilder struct {
	Kind  *work.Kind
	On    *string
	Notes *string
}

func (b WorkDetailsBuilder) Build() work.Details {
	return work.Details{
		Kind:  setData(work.MaintenancePruning, b.Kind),
		On:    must(care.ParseDate(setData("2026-11-30", b.On))),
		Notes: must(care.ParseNotes(setData("Shortened the long shoots.", b.Notes))),
	}
}

type WorkBuilder struct {
	ID      *uuid.UUID
	OwnerID *uuid.UUID
	TreeID  *uuid.UUID
	CaseID  *uuid.UUID
	Kind    *work.Kind
	DoneOn  *string
	Notes   *string
}

func (b WorkBuilder) Build() *work.Work {
	return work.RestoreWork(&work.WorkData{
		ID:        setData(DefaultWorkID, b.ID),
		OwnerID:   setData(DefaultOwnerID, b.OwnerID),
		TreeID:    setData(DefaultTreeID, b.TreeID),
		CaseID:    setData(uuid.Nil, b.CaseID),
		Details:   WorkDetailsBuilder{Kind: b.Kind, On: b.DoneOn, Notes: b.Notes}.Build(),
		CreatedAt: CreatedAt,
		UpdatedAt: CreatedAt,
	})
}

type PlannedWorkBuilder struct {
	ID            *uuid.UUID
	OwnerID       *uuid.UUID
	TreeID        *uuid.UUID
	TreeIDs       *[]uuid.UUID
	CaseID        *uuid.UUID
	Kind          *work.Kind
	DueOn         *string
	Postponements *int
	Notes         *string
	Yearly        *string
	DoneTrees     *[]uuid.UUID
	TemplateID    *uuid.UUID
}

func (b PlannedWorkBuilder) Build() *work.Planned {
	var yearly care.Date
	if b.Yearly != nil {
		yearly = must(care.ParseDate(*b.Yearly))
	}
	return work.RestorePlanned(&work.PlannedData{
		Yearly:        yearly,
		DoneTreeIDs:   setData(nil, b.DoneTrees),
		TemplateID:    setData(uuid.Nil, b.TemplateID),
		Postponements: setData(0, b.Postponements),
		ID:            setData(DefaultPlannedWorkID, b.ID),
		OwnerID:       setData(DefaultOwnerID, b.OwnerID),
		TreeIDs:       setData([]uuid.UUID{setData(DefaultTreeID, b.TreeID)}, b.TreeIDs),
		CaseID:        setData(uuid.Nil, b.CaseID),
		Details:       WorkDetailsBuilder{Kind: new(setData(work.Transplant, b.Kind)), On: new(setData("2027-03-10", b.DueOn)), Notes: b.Notes}.Build(),
		CreatedAt:     CreatedAt,
		UpdatedAt:     CreatedAt,
	})
}
