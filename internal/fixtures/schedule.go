package fixtures

import (
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/google/uuid"
)

type ScheduleBuilder struct {
	ID            *uuid.UUID
	OwnerID       *uuid.UUID
	ProductID     *uuid.UUID
	SpeciesIDs    *[]uuid.UUID
	Repeat        *care.Repeat
	StartOn       *string
	NextOn        *string
	PostponedTo   *string
	Postponements *int
	Paused        *bool
	CaseID        *uuid.UUID
	TreeIDs       *[]uuid.UUID
}

func (b ScheduleBuilder) Build() *care.Schedule {
	nextOn := must(care.ParseDate(setData("2026-12-05", b.NextOn)))
	var postponed care.Date
	if b.PostponedTo != nil {
		postponed = must(care.ParseDate(*b.PostponedTo))
	}
	startOn := nextOn
	if b.StartOn != nil {
		startOn = must(care.ParseDate(*b.StartOn))
	}
	return care.RestoreSchedule(&care.ScheduleData{
		ID:      setData(uuid.MustParse("7e9a1c3b-5d2f-4e6a-9b8c-0d1e2f3a4b5c"), b.ID),
		OwnerID: setData(uuid.MustParse("6f1c2d3e-4b5a-4c7d-8e9f-0a1b2c3d4e5f"), b.OwnerID),
		Plan: care.Plan{
			Products: []care.ProductDose{ProductDose(setData(DefaultProductID, b.ProductID), "3 ml/L")},
			Method:   product.Spray,
			Notes:    must(care.ParseNotes("In the evening, without wind.")),
		},
		SpeciesIDs:    setData([]uuid.UUID{uuid.MustParse("3a7b9c1d-2e4f-4a6b-8c0d-1e2f3a4b5c6d")}, b.SpeciesIDs),
		Repeat:        setData(MustRepeat("week", 2), b.Repeat),
		StartOn:       startOn,
		NextOn:        nextOn,
		PostponedTo:   postponed,
		Postponements: setData(0, b.Postponements),
		Paused:        setData(false, b.Paused),
		CaseID:        setData(uuid.Nil, b.CaseID),
		TreeIDs:       setData([]uuid.UUID(nil), b.TreeIDs),
		CreatedAt:     CreatedAt,
		UpdatedAt:     CreatedAt,
	})
}

func MustRepeat(unit string, every int) care.Repeat {
	return must(care.NewRepeat(&care.RepeatSpec{Unit: unit, Every: every}))
}

func MustSeasonRepeat(unit string, every int, seasonEnd string) care.Repeat {
	return must(care.NewRepeat(&care.RepeatSpec{Unit: unit, Every: every, SeasonEnd: must(care.ParseMonthDay(seasonEnd))}))
}
