package fixtures

import (
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/google/uuid"
)

var (
	DefaultPlanID      = uuid.MustParse("4c6e8a0b-2d4f-4a6c-8e0a-2b4d6f8a0c2e")
	CalciumBottleID    = uuid.MustParse("9a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d")
	FertiliserBottleID = uuid.MustParse("2f4a6c8e-0b2d-4f6a-8c0e-2a4c6e8a0b2d")
	CalciumID          = uuid.MustParse("5e7f9a1b-3c5d-4e7f-9a1b-3c5d7e9f1a3b")
)

type FeedingPlanBuilder struct {
	ID          *uuid.UUID
	OwnerID     *uuid.UUID
	Name        *string
	PrepDay     *time.Weekday
	StartOn     *string
	BottleMl    *float64
	Bottles     *[]care.FeedingBottle
	Marks       *[]care.WeekMark
	PostponedTo *string
	Paused      *bool
	RemindedAt  *time.Time
}

func (b FeedingPlanBuilder) Build() *care.FeedingPlan {
	var postponed care.Date
	if b.PostponedTo != nil {
		postponed = must(care.ParseDate(*b.PostponedTo))
	}
	return care.RestoreFeedingPlan(&care.FeedingPlanData{
		ID:          setData(DefaultPlanID, b.ID),
		OwnerID:     setData(uuid.MustParse("6f1c2d3e-4b5a-4c7d-8e9f-0a1b2c3d4e5f"), b.OwnerID),
		Name:        must(care.ParsePlanName(setData("Adob", b.Name))),
		PrepDay:     setData(time.Monday, b.PrepDay),
		StartOn:     must(care.ParseDate(setData("2026-12-28", b.StartOn))),
		Dosing:      must(care.NewBottle(setData(care.DefaultBottleMl, b.BottleMl))),
		Bottles:     setData(DefaultBottles(), b.Bottles),
		Marks:       setData([]care.WeekMark(nil), b.Marks),
		PostponedTo: postponed,
		Paused:      setData(false, b.Paused),
		RemindedAt:  setData(time.Time{}, b.RemindedAt),
		CreatedAt:   CreatedAt,
		UpdatedAt:   CreatedAt,
	})
}

func DefaultBottles() []care.FeedingBottle {
	return []care.FeedingBottle{
		{ID: FertiliserBottleID, Products: []care.ProductDose{ProductDose(DefaultProductID, "8 ml")}, Weeks: []int{1, 3}},
		{ID: CalciumBottleID, Products: []care.ProductDose{ProductDose(CalciumID, "43 ml")}, Weeks: []int{2, 5}},
	}
}
