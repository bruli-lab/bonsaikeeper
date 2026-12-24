package rule_test

import (
	"strings"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/rule"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	olive     = uuid.MustParse("c0c0c0c0-0000-4000-8000-000000000001")
	wildOlive = uuid.MustParse("c0c0c0c0-0000-4000-8000-000000000002")
	juniper   = uuid.MustParse("c0c0c0c0-0000-4000-8000-000000000003")
	names     = map[uuid.UUID]string{olive: "Olea europaea", wildOlive: "Olea europaea var. sylvestris", juniper: "Juniperus sabina"}
)

func TestNew(t *testing.T) {
	t.Parallel()
	owner := uuid.New()
	twice := []care.ProductDose{fixtures.ProductDose(olive, ""), fixtures.ProductDose(olive, "")}
	tests := []struct {
		name        string
		owner       uuid.UUID
		details     fixtures.RuleDetailsBuilder
		expectedErr error
		method      product.Method
	}{
		{name: "no owner", expectedErr: rule.ErrInvalidOwner},
		{name: "an unknown trigger", owner: owner, details: fixtures.RuleDetailsBuilder{Trigger: new(rule.Trigger("snow"))}, expectedErr: rule.ErrInvalidTrigger},
		{name: "no species", owner: owner, details: fixtures.RuleDetailsBuilder{SpeciesIDs: &[]uuid.UUID{uuid.Nil}}, expectedErr: rule.ErrNoSpecies},
		{name: "a product twice", owner: owner, details: fixtures.RuleDetailsBuilder{Products: &twice}, expectedErr: care.ErrDuplicateProduct},
		{name: "products without a method", owner: owner, details: fixtures.RuleDetailsBuilder{Method: new(product.Method(""))}, expectedErr: care.ErrInvalidMethod},
		{
			name: "neither products nor notes", owner: owner,
			details: fixtures.RuleDetailsBuilder{Products: &[]care.ProductDose{}, Notes: new("")}, expectedErr: rule.ErrMissingNotes,
		},
		{name: "only notes", owner: owner, details: fixtures.RuleDetailsBuilder{Products: &[]care.ProductDose{}}},
		{name: "every species", owner: owner, details: fixtures.RuleDetailsBuilder{AllSpecies: new(true), SpeciesIDs: &[]uuid.UUID{}}, method: product.Spray},
		{name: "a complete rule", owner: owner, method: product.Spray},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when a rule is created and when an existing one is updated,
		then both accept it or return the error`, func(t *testing.T) {
			t.Parallel()
			details := tt.details.Build()

			r, err := rule.New(uuid.New(), tt.owner, &details, fixtures.CreatedAt)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				if tt.owner != uuid.Nil {
					require.ErrorIs(t, fixtures.RuleBuilder{}.Build().Update(&details, fixtures.CreatedAt), tt.expectedErr)
				}
				return
			}
			require.NoError(t, err)
			require.True(t, r.OwnedBy(tt.owner))
			require.Equal(t, tt.method, r.Details().Method)
			existing := fixtures.RuleBuilder{}.Build()
			later := fixtures.CreatedAt.Add(time.Hour)
			require.NoError(t, existing.Update(&details, later))
			require.Equal(t, r.Details(), existing.Details())
			require.Equal(t, later, existing.UpdatedAt())
		})
	}
}

func TestRule_Matches(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		details  fixtures.RuleDetailsBuilder
		species  uuid.UUID
		expected bool
	}{
		{name: "its species", details: fixtures.RuleDetailsBuilder{SpeciesIDs: &[]uuid.UUID{olive}}, species: olive, expected: true},
		{name: "a variety of its species", details: fixtures.RuleDetailsBuilder{SpeciesIDs: &[]uuid.UUID{olive}}, species: wildOlive, expected: true},
		{name: "the species of its variety", details: fixtures.RuleDetailsBuilder{SpeciesIDs: &[]uuid.UUID{wildOlive}}, species: olive},
		{name: "another species", details: fixtures.RuleDetailsBuilder{SpeciesIDs: &[]uuid.UUID{olive}}, species: juniper},
		{name: "any species when it is for all", details: fixtures.RuleDetailsBuilder{AllSpecies: new(true)}, species: juniper, expected: true},
	}
	for _, tt := range tests {
		t.Run(`Given a rule and `+tt.name+`,
		when Matches method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tt.expected, fixtures.RuleBuilder{Details: tt.details}.Build().Matches(tt.species, names))
		})
	}
}

func TestTrigger_FollowsWork(t *testing.T) {
	t.Parallel()
	t.Run(`Given every trigger,
	when it is asked which works it follows,
	then both prunings belong to pruning, wiring to none and the weather follows no work`, func(t *testing.T) {
		t.Parallel()
		require.True(t, rule.Pruning.FollowsWork(work.StructuralPruning))
		require.True(t, rule.Pruning.FollowsWork(work.MaintenancePruning))
		require.True(t, rule.Transplant.FollowsWork(work.Transplant))
		require.False(t, rule.Transplant.FollowsWork(work.StructuralPruning))
		for _, trigger := range rule.Triggers {
			require.False(t, trigger.FollowsWork(work.WiringOn))
			require.False(t, trigger.FollowsWork(work.Other))
		}
		require.False(t, rule.Hail.FollowsWork(work.StructuralPruning))
	})
}

func TestValues(t *testing.T) {
	t.Parallel()
	t.Run(`Given titles and months,
	when they are parsed,
	then the valid ones are kept and the rest are rejected`, func(t *testing.T) {
		t.Parallel()
		title, err := rule.ParseTitle("  After   pruning ")
		require.NoError(t, err)
		require.Equal(t, "After pruning", title.String())
		_, err = rule.ParseTitle(strings.Repeat("a", rule.MaxTitleLength+1))
		require.ErrorIs(t, err, rule.ErrInvalidTitle)
		months, err := rule.NewMonths(12, 1, 6, 6)
		require.NoError(t, err)
		require.Equal(t, []int{1, 6, 12}, months.List())
		require.True(t, months.Includes(time.June))
		require.False(t, months.Includes(time.July))
		for _, bad := range []int{0, 13} {
			_, err = rule.NewMonths(bad)
			require.ErrorIs(t, err, rule.ErrInvalidMonths)
		}
	})
}

func TestRule_References(t *testing.T) {
	t.Parallel()
	applied, replaced, problem := uuid.New(), uuid.New(), uuid.New()
	doses := []care.ProductDose{fixtures.ProductDose(applied, "")}
	tests := []struct {
		name            string
		details         fixtures.RuleDetailsBuilder
		expectedProblem uuid.UUID
		expectedErr     error
	}{
		{name: "a disease", details: fixtures.RuleDetailsBuilder{Trigger: new(rule.Disease), Products: &doses, ReplacesID: &replaced}, expectedProblem: problem},
		{name: "the heat, which has no problem", details: fixtures.RuleDetailsBuilder{Trigger: new(rule.Heat), Products: &doses, ReplacesID: &replaced}},
		{name: "a product replacing itself", details: fixtures.RuleDetailsBuilder{Products: &doses, ReplacesID: &applied}, expectedErr: rule.ErrInvalidReplaced},
		{
			name: "nothing to apply instead", details: fixtures.RuleDetailsBuilder{Products: &[]care.ProductDose{}, ReplacesID: &replaced},
			expectedErr: rule.ErrInvalidReplaced,
		},
	}
	for _, tt := range tests {
		t.Run(`Given a rule for `+tt.name+`,
		when it is created,
		then it keeps the references that make sense or returns the error`, func(t *testing.T) {
			t.Parallel()
			tt.details.ProblemID = &problem
			d := tt.details.Build()

			r, err := rule.New(uuid.New(), uuid.New(), &d, fixtures.CreatedAt)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, replaced, r.Details().ReplacesID)
			require.Equal(t, tt.expectedProblem, r.Details().ProblemID)
		})
	}
}
