package fixtures

import (
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/memo"
	"github.com/google/uuid"
)

var (
	DefaultMemoID     = uuid.MustParse("9c4d5e6f-7a8b-4c9d-8e0f-2a3b4c5d6e7f")
	DefaultDoneMemoID = uuid.MustParse("0d5e6f7a-8b9c-4d0e-9f1a-3b4c5d6e7f80")
)

type MemoDetailsBuilder struct {
	Title *string
	Notes *string
}

func (b MemoDetailsBuilder) Build() memo.Details {
	return memo.Details{
		Title: must(memo.ParseTitle(setData("Look at the roots", b.Title))),
		Notes: must(care.ParseNotes(setData("", b.Notes))),
	}
}

type MemoBuilder struct {
	ID            *uuid.UUID
	OwnerID       *uuid.UUID
	Title         *string
	Notes         *string
	TreeIDs       *[]uuid.UUID
	CaseID        *uuid.UUID
	Repeat        *care.Repeat
	StartOn       *string
	NextOn        *string
	PostponedTo   *string
	Postponements *int
	RemindedAt    *time.Time
}

func (b MemoBuilder) Build() *memo.Memo {
	start := must(care.ParseDate(setData("2027-01-10", b.StartOn)))
	next := start
	if b.NextOn != nil {
		next = must(care.ParseDate(*b.NextOn))
	}
	var postponed care.Date
	if b.PostponedTo != nil {
		postponed = must(care.ParseDate(*b.PostponedTo))
	}
	return memo.Restore(&memo.Data{
		ID:            setData(DefaultMemoID, b.ID),
		OwnerID:       setData(DefaultOwnerID, b.OwnerID),
		Details:       MemoDetailsBuilder{Title: b.Title, Notes: b.Notes}.Build(),
		TreeIDs:       setData([]uuid.UUID(nil), b.TreeIDs),
		CaseID:        setData(uuid.Nil, b.CaseID),
		Repeat:        setData(MustRepeat("once", 0), b.Repeat),
		StartOn:       start,
		NextOn:        next,
		PostponedTo:   postponed,
		Postponements: setData(0, b.Postponements),
		RemindedAt:    setData(time.Time{}, b.RemindedAt),
		CreatedAt:     CreatedAt,
		UpdatedAt:     CreatedAt,
	})
}

type DoneMemoBuilder struct {
	ID      *uuid.UUID
	OwnerID *uuid.UUID
	MemoID  *uuid.UUID
	Title   *string
	Notes   *string
	TreeIDs *[]uuid.UUID
	CaseID  *uuid.UUID
	DueOn   *string
	DoneOn  *string
}

func (b DoneMemoBuilder) Build() *memo.Done {
	return memo.RestoreDone(&memo.DoneData{
		ID:        setData(DefaultDoneMemoID, b.ID),
		OwnerID:   setData(DefaultOwnerID, b.OwnerID),
		MemoID:    setData(DefaultMemoID, b.MemoID),
		Details:   MemoDetailsBuilder{Title: b.Title, Notes: b.Notes}.Build(),
		TreeIDs:   setData([]uuid.UUID(nil), b.TreeIDs),
		CaseID:    setData(uuid.Nil, b.CaseID),
		DueOn:     must(care.ParseDate(setData("2026-12-01", b.DueOn))),
		DoneOn:    must(care.ParseDate(setData("2026-12-02", b.DoneOn))),
		CreatedAt: CreatedAt,
	})
}
