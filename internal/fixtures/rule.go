package fixtures

import (
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/rule"
	"github.com/google/uuid"
)

var DefaultRuleID = uuid.MustParse("1e6f7a8b-9c0d-4e1f-8a2b-4c5d6e7f8091")

type RuleDetailsBuilder struct {
	Trigger    *rule.Trigger
	Title      *string
	AllSpecies *bool
	SpeciesIDs *[]uuid.UUID
	Months     *[]int
	Products   *[]care.ProductDose
	Method     *product.Method
	Notes      *string
	ReplacesID *uuid.UUID
	ProblemID  *uuid.UUID
}

func (b RuleDetailsBuilder) Build() rule.Details {
	return rule.Details{
		Trigger:    setData(rule.Pruning, b.Trigger),
		Title:      must(rule.ParseTitle(setData("After the pruning", b.Title))),
		AllSpecies: setData(false, b.AllSpecies),
		SpeciesIDs: setData([]uuid.UUID{uuid.MustParse("3a7b9c1d-2e4f-4a6b-8c0d-1e2f3a4b5c6d")}, b.SpeciesIDs),
		Months:     must(rule.NewMonths(setData([]int{3}, b.Months)...)),
		Products:   setData([]care.ProductDose{ProductDose(uuid.MustParse("9b2c4d6e-8f0a-4b1c-9d2e-3f4a5b6c7d8e"), "3 ml/L")}, b.Products),
		Method:     setData(product.Spray, b.Method),
		Notes:      must(care.ParseNotes(setData("On the cuts.", b.Notes))),
		ReplacesID: setData(uuid.Nil, b.ReplacesID),
		ProblemID:  setData(uuid.Nil, b.ProblemID),
	}
}

type RuleBuilder struct {
	ID      *uuid.UUID
	OwnerID *uuid.UUID
	Details RuleDetailsBuilder
}

func (b RuleBuilder) Build() *rule.Rule {
	return rule.Restore(&rule.Data{
		ID: setData(DefaultRuleID, b.ID), OwnerID: setData(DefaultOwnerID, b.OwnerID), Details: b.Details.Build(), CreatedAt: CreatedAt, UpdatedAt: CreatedAt,
	})
}
