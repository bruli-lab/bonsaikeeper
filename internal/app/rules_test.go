package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/rule"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	pruningRule = uuid.MustParse("a1a1a1a1-0000-4000-8000-000000000001")
	hailRule    = uuid.MustParse("a1a1a1a1-0000-4000-8000-000000000002")
	pineRule    = uuid.MustParse("a1a1a1a1-0000-4000-8000-000000000003")
	alienRule   = uuid.MustParse("a1a1a1a1-0000-4000-8000-000000000004")
	ruleMildew  = uuid.MustParse("a1a1a1a1-0000-4000-8000-000000000005")
	validRule   = app.RuleInput{
		Trigger: "pruning", Title: " After  pruning ", SpeciesIDs: []uuid.UUID{juniperID}, Months: []int{3},
		Products: []app.ProductDoseInput{{ProductID: calciumID, Dose: "3 ml/L"}}, Method: "spray",
	}
)

func withRule(change func(in *app.RuleInput)) app.RuleInput {
	in := validRule
	change(&in)
	return in
}

func newRules(find, write error) *RuleRepositoryMock {
	products := []care.ProductDose{fixtures.ProductDose(calciumID, "3 ml/L")}
	stranger := uuid.New()
	all := []*rule.Rule{
		fixtures.RuleBuilder{ID: &hailRule, OwnerID: &careOwnerID, Details: fixtures.RuleDetailsBuilder{
			Trigger: new(rule.Hail), Title: new("Hail"), AllSpecies: new(true), SpeciesIDs: &[]uuid.UUID{}, Months: &[]int{}, Products: &products,
		}}.Build(),
		fixtures.RuleBuilder{ID: &pruningRule, OwnerID: &careOwnerID, Details: fixtures.RuleDetailsBuilder{
			SpeciesIDs: &[]uuid.UUID{juniperID}, Products: &products,
		}}.Build(),
		fixtures.RuleBuilder{ID: &pineRule, OwnerID: &careOwnerID, Details: fixtures.RuleDetailsBuilder{
			Title: new("Pine"), SpeciesIDs: &[]uuid.UUID{pineID}, Products: &[]care.ProductDose{},
		}}.Build(),
	}
	return &RuleRepositoryMock{
		FindByOwnerFunc: func(context.Context, uuid.UUID) ([]*rule.Rule, error) { return all, find },
		FindByIDFunc: func(_ context.Context, id uuid.UUID) (*rule.Rule, error) {
			if find != nil {
				return nil, find
			}
			for _, r := range append(all, fixtures.RuleBuilder{ID: &alienRule, OwnerID: &stranger}.Build()) {
				if r.ID() == id {
					return r, nil
				}
			}
			return nil, rule.ErrNotFound
		},
		AddFunc:    func(context.Context, *rule.Rule) error { return write },
		UpdateFunc: func(context.Context, *rule.Rule) error { return write },
		DeleteFunc: func(context.Context, uuid.UUID) error { return write },
	}
}

func ruleProblems(err error) *ProblemRepositoryMock {
	mildew := fixtures.ProblemBuilder{ID: &ruleMildew}.Build()
	return &ProblemRepositoryMock{
		FindVisibleFunc: func(context.Context, uuid.UUID) ([]*health.Problem, error) { return []*health.Problem{mildew}, err },
		FindByIDFunc: func(_ context.Context, id uuid.UUID) (*health.Problem, error) {
			if err == nil && id != ruleMildew {
				return nil, health.ErrProblemNotFound
			}
			return mildew, err
		},
	}
}

func ruleIDs(t *testing.T, result any) []uuid.UUID {
	t.Helper()
	views, ok := result.([]app.RuleView)
	require.True(t, ok)
	ids := make([]uuid.UUID, 0, len(views))
	for i := range views {
		ids = append(ids, views[i].ID)
	}
	return ids
}

func TestSaveRule_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		input       app.RuleInput
		product     error
		write       error
		expectedErr error
	}{
		{name: "an unknown trigger", input: withRule(func(in *app.RuleInput) { in.Trigger = "snow" }), expectedErr: rule.ErrInvalidTrigger},
		{name: "a month that does not exist", input: withRule(func(in *app.RuleInput) { in.Months = []int{13} }), expectedErr: rule.ErrInvalidMonths},
		{name: "no species", input: withRule(func(in *app.RuleInput) { in.SpeciesIDs = nil }), expectedErr: rule.ErrNoSpecies},
		{name: "an invalid method", input: withRule(func(in *app.RuleInput) { in.Method = "" }), expectedErr: care.ErrInvalidMethod},
		{name: "no products and no notes", input: withRule(func(in *app.RuleInput) { in.Products = nil }), expectedErr: rule.ErrMissingNotes},
		{
			name:  "a product of someone else",
			input: withRule(func(in *app.RuleInput) { in.Products = []app.ProductDoseInput{{ProductID: strangerProd}} }), expectedErr: care.ErrInvalidProduct,
		},
		{
			name:  "someone else's product to replace",
			input: withRule(func(in *app.RuleInput) { in.ReplacesID = strangerProd }), expectedErr: care.ErrInvalidProduct,
		},
		{name: "its own product to replace", input: withRule(func(in *app.RuleInput) { in.ReplacesID = calciumID }), expectedErr: rule.ErrInvalidReplaced},
		{
			name:  "an unknown disease",
			input: withRule(func(in *app.RuleInput) { in.Trigger, in.ProblemID = "disease", uuid.New() }), expectedErr: health.ErrProblemNotFound,
		},
		{name: "a disease and a replaced product", input: withRule(func(in *app.RuleInput) {
			in.Trigger, in.ProblemID, in.ReplacesID = "disease", ruleMildew, soapID
		})},
		{name: "a failing product search", input: validRule, product: errTest, expectedErr: errTest},
		{name: "a failing write", input: validRule, write: errTest, expectedErr: errTest},
		{name: "a valid rule", input: validRule},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when a rule is created and another one updated,
		then both are saved for the owner or return the error`, func(t *testing.T) {
			t.Parallel()
			deps, rules := newCareDeps(&careErrs{product: tt.product}), newRules(nil, tt.write)

			_, err := app.NewCreateRule(deps.products, ruleProblems(nil), rules, tracer()).Handle(t.Context(), app.CreateRuleCmd{
				ID: uuid.New(), OwnerID: careOwnerID, Input: tt.input, At: now,
			})
			_, updateErr := app.NewUpdateRule(deps.products, ruleProblems(nil), rules, tracer()).Handle(t.Context(), app.UpdateRuleCmd{
				ID: pruningRule, OwnerID: careOwnerID, Input: tt.input, At: now,
			})

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				requireError(t, tt.expectedErr, updateErr)
				return
			}
			require.NoError(t, err)
			require.NoError(t, updateErr)
			added, updated := rules.AddCalls()[0].R, rules.UpdateCalls()[0].R
			require.True(t, added.OwnedBy(careOwnerID))
			require.Equal(t, "After pruning", added.Details().Title.String())
			require.Equal(t, pruningRule, updated.ID())
			require.Equal(t, added.Details(), updated.Details())
		})
	}
}

func TestOwnRule_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		id          uuid.UUID
		find        error
		write       error
		expectedErr error
	}{
		{name: "an unknown rule", id: uuid.New(), expectedErr: rule.ErrNotFound},
		{name: "a rule of someone else", id: alienRule, expectedErr: rule.ErrNotFound},
		{name: "a failing search", id: pruningRule, find: errTest, expectedErr: errTest},
		{name: "a failing write", id: pruningRule, write: errTest, expectedErr: errTest},
		{name: "an own rule", id: pruningRule},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when it is updated and deleted,
		then only the own one is changed`, func(t *testing.T) {
			t.Parallel()
			deps, rules := newCareDeps(&careErrs{}), newRules(tt.find, tt.write)

			_, updateErr := app.NewUpdateRule(deps.products, ruleProblems(nil), rules, tracer()).Handle(t.Context(), app.UpdateRuleCmd{
				ID: tt.id, OwnerID: careOwnerID, Input: validRule, At: now,
			})
			_, deleteErr := app.NewDeleteRule(rules, tracer()).Handle(t.Context(), app.DeleteRuleCmd{ID: tt.id, OwnerID: careOwnerID})

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, updateErr)
				requireError(t, tt.expectedErr, deleteErr)
				return
			}
			require.NoError(t, updateErr)
			require.NoError(t, deleteErr)
			require.Len(t, rules.DeleteCalls(), 1)
		})
	}

	t.Run(`Given a command and a query of another kind,
	when the rule handlers get them,
	then they return an error`, func(t *testing.T) {
		t.Parallel()
		deps, rules := newCareDeps(&careErrs{}), newRules(nil, nil)
		_, err := app.NewCreateRule(deps.products, ruleProblems(nil), rules, tracer()).Handle(t.Context(), otherCmd{})
		requireError(t, cqs.InvalidCommandError{}, err)
		_, err = app.NewUpdateRule(deps.products, ruleProblems(nil), rules, tracer()).Handle(t.Context(), otherCmd{})
		requireError(t, cqs.InvalidCommandError{}, err)
		_, err = app.NewDeleteRule(rules, tracer()).Handle(t.Context(), otherCmd{})
		requireError(t, cqs.InvalidCommandError{}, err)
		_, err = app.NewListRules(deps.species, deps.products, deps.trees, ruleProblems(nil), rules, tracer()).Handle(t.Context(), otherQuery{})
		requireError(t, cqs.InvalidQueryError{}, err)
		_, err = app.NewFindRule(deps.species, deps.products, deps.trees, ruleProblems(nil), rules, tracer()).Handle(t.Context(), otherQuery{})
		requireError(t, cqs.InvalidQueryError{}, err)
	})
}

func TestListRules_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		query       app.ListRulesQuery
		find        error
		errs        careErrs
		expected    []uuid.UUID
		expectedErr error
	}{
		{name: "no filter", expected: []uuid.UUID{pruningRule, pineRule, hailRule}},
		{name: "a juniper", query: app.ListRulesQuery{TreeIDs: []uuid.UUID{bigJuniper}}, expected: []uuid.UUID{pruningRule, hailRule}},
		{name: "a dead pine", query: app.ListRulesQuery{TreeIDs: []uuid.UUID{blackPine}}, expected: []uuid.UUID{}},
		{
			name: "a pruning of a juniper", query: app.ListRulesQuery{TreeIDs: []uuid.UUID{bigJuniper}, WorkKind: "structural_pruning"},
			expected: []uuid.UUID{pruningRule},
		},
		{name: "a pruning of an olive", query: app.ListRulesQuery{TreeIDs: []uuid.UUID{balconyOlive}, WorkKind: "structural_pruning"}, expected: []uuid.UUID{}},
		{name: "a wiring", query: app.ListRulesQuery{TreeIDs: []uuid.UUID{bigJuniper}, WorkKind: "wiring_on"}, expected: []uuid.UUID{}},
		{name: "March", query: app.ListRulesQuery{Month: time.March}, expected: []uuid.UUID{pruningRule}},
		{name: "April", query: app.ListRulesQuery{Month: time.April}, expected: []uuid.UUID{}},
		{name: "failing rules", find: errTest, expectedErr: errTest},
		{name: "failing trees", errs: careErrs{trees: errTest}, expectedErr: errTest},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the rules are listed,
		then it returns the ones that apply, by trigger, or the error`, func(t *testing.T) {
			t.Parallel()
			deps := newCareDeps(&tt.errs)
			tt.query.OwnerID, tt.query.Locale = careOwnerID, "ca"

			got, err := app.NewListRules(deps.species, deps.products, deps.trees, ruleProblems(nil), newRules(tt.find, nil), tracer()).Handle(t.Context(), tt.query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expected, ruleIDs(t, got))
		})
	}
}

func TestFindRule_Handle(t *testing.T) {
	t.Parallel()
	t.Run(`Given a rule for the junipers,
	when it is searched by its owner and by its id with someone else's,
	then it comes with its active trees and the other one is not found`, func(t *testing.T) {
		t.Parallel()
		deps := newCareDeps(&careErrs{})
		handler := app.NewFindRule(deps.species, deps.products, deps.trees, ruleProblems(nil), newRules(nil, nil), tracer())

		got, err := handler.Handle(t.Context(), app.FindRuleQuery{ID: pruningRule, OwnerID: careOwnerID, Locale: "ca"})
		_, alienErr := handler.Handle(t.Context(), app.FindRuleQuery{ID: alienRule, OwnerID: careOwnerID, Locale: "ca"})

		require.NoError(t, err)
		require.Equal(t, app.RuleView{
			ID: pruningRule, Trigger: "pruning", Title: "After the pruning", Species: []app.NamedRef{{ID: juniperID, Name: "Savina"}}, Months: []int{3},
			Products: app.ProductDoses{{ID: calciumID, Name: "Calci", Type: "fertilizer", Dose: "3 ml/L"}}, Method: "spray", Notes: "On the cuts.",
			Trees: []app.NamedRef{{ID: bigJuniper, Name: "Savina gran"}, {ID: smallJuniper, Name: "Savina petita"}},
		}, got)
		require.ErrorIs(t, alienErr, rule.ErrNotFound)
	})
}

func TestLogApplication_ChosenTrees(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		trees       []uuid.UUID
		expectedErr error
	}{
		{name: "one of the junipers", trees: []uuid.UUID{bigJuniper}},
		{name: "no tree", trees: []uuid.UUID{}, expectedErr: care.ErrInvalidTrees},
		{name: "a sold juniper", trees: []uuid.UUID{bigJuniper, soldJuniper}, expectedErr: care.ErrInvalidTrees},
		{name: "an unknown tree", trees: []uuid.UUID{uuid.New()}, expectedErr: care.ErrInvalidTrees},
	}
	for _, tt := range tests {
		t.Run(`Given an application for `+tt.name+`,
		when it is logged,
		then only the chosen trees and their species get it or it returns the error`, func(t *testing.T) {
			t.Parallel()
			deps := newCareDeps(&careErrs{})

			handler := app.NewLogApplication(deps.users, deps.products, deps.trees, deps.applications, newScheduleRepo(&scheduleErrs{}), tracer())

			_, err := handler.Handle(t.Context(), app.LogApplicationCmd{
				ID: uuid.New(), OwnerID: careOwnerID, Input: validCare, TreeIDs: tt.trees, At: now,
			})

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				require.Empty(t, deps.applications.AddCalls())
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.trees, deps.applications.AddCalls()[0].A.TreeIDs())
			require.Equal(t, []uuid.UUID{juniperID}, deps.applications.AddCalls()[0].A.SpeciesIDs())
		})
	}
}

func TestApplicationAdvice_Handle(t *testing.T) {
	t.Parallel()
	valid := app.ApplicationAdviceQuery{ProductIDs: []uuid.UUID{copperID, limitedID}, Method: "spray", TreeIDs: []uuid.UUID{smallJuniper}, On: "2026-12-01"}
	with := func(change func(q *app.ApplicationAdviceQuery)) app.ApplicationAdviceQuery {
		q := valid
		change(&q)
		return q
	}
	small := app.NamedRef{ID: smallJuniper, Name: "Savina petita"}
	tests := []struct {
		name        string
		query       cqs.Query
		errs        adviceErrs
		expected    app.ApplicationAdviceView
		expectedErr error
	}{
		{name: "another query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "an invalid date", query: with(func(q *app.ApplicationAdviceQuery) { q.On = "tomorrow" }), expectedErr: care.ErrInvalidAppliedOn},
		{name: "an invalid method", query: with(func(q *app.ApplicationAdviceQuery) { q.Method = "" }), expectedErr: care.ErrInvalidMethod},
		{name: "a failing user", query: valid, errs: adviceErrs{user: errTest}, expectedErr: errTest},
		{name: "failing products", query: valid, errs: adviceErrs{visible: errTest}, expectedErr: errTest},
		{name: "failing schedules", query: valid, errs: adviceErrs{schedules: errTest}, expectedErr: errTest},
		{name: "failing applications", query: valid, errs: adviceErrs{applications: errTest}, expectedErr: errTest},
		{
			name: "copper on the roots, which does not clash", expected: app.ApplicationAdviceView{Clashes: []app.ClashView{}},
			query: with(func(q *app.ApplicationAdviceQuery) { q.ProductIDs, q.Method = []uuid.UUID{copperID}, "other" }),
		},
		{
			name: "copper four days before the sulphur and a second yearly dose", query: valid,
			expected: app.ApplicationAdviceView{
				Clashes: []app.ClashView{{
					On: "2026-12-01", Rotation: "copper", OtherID: sulphurPlanID, OtherOn: "2026-12-05", OtherRotation: "sulphur", OtherProducts: "Sulfatodyo",
					Trees: []app.NamedRef{small}, MarginDays: 7,
				}},
				Years: []app.YearCountView{{
					Tree: small, Product: app.NamedRef{ID: limitedID, Name: "Duaxo"}, Year: 2026, Done: 2, Limit: 1, Over: true,
				}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the advice of an application is asked for,
		then it returns the clashes and the yearly counts with it or the error`, func(t *testing.T) {
			t.Parallel()
			deps := newAdviceDeps(&tt.errs)
			query := tt.query
			if q, ok := query.(app.ApplicationAdviceQuery); ok {
				q.OwnerID, q.Locale, q.At = careOwnerID, "ca", now
				query = q
			}

			got, err := app.NewApplicationAdvice(&app.ApplicationAdviceDeps{
				Users: deps.Users, Species: deps.Species, Products: deps.Products, Trees: deps.Trees, Applications: deps.Applications, Schedules: deps.Schedules,
			}, tracer()).Handle(t.Context(), query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			view, ok := got.(app.ApplicationAdviceView)
			require.True(t, ok)
			for i := range view.Clashes {
				view.Clashes[i].StepID = uuid.Nil
			}
			require.Equal(t, tt.expected, view)
		})
	}
}

func TestFindRule_References(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		problems    error
		problem     uuid.UUID
		expected    int
		expectedErr error
	}{
		{name: "its problem", problem: ruleMildew, expected: 1},
		{name: "another problem", problem: uuid.New()},
		{name: "failing problems", problem: ruleMildew, problems: errTest, expectedErr: errTest},
	}
	for _, tt := range tests {
		t.Run(`Given a disease rule that replaces a product and `+tt.name+`,
		when the rules of the problem are listed,
		then it comes with the names of both or it is left out`, func(t *testing.T) {
			t.Parallel()
			deps, rules := newCareDeps(&careErrs{}), newRules(nil, nil)
			rules.FindByOwnerFunc = func(context.Context, uuid.UUID) ([]*rule.Rule, error) {
				return []*rule.Rule{fixtures.RuleBuilder{OwnerID: &careOwnerID, Details: fixtures.RuleDetailsBuilder{
					Trigger: new(rule.Disease), AllSpecies: new(true), Products: &[]care.ProductDose{fixtures.ProductDose(calciumID, "")},
					ReplacesID: &soapID, ProblemID: &ruleMildew,
				}}.Build()}, nil
			}

			got, err := app.NewListRules(deps.species, deps.products, deps.trees, ruleProblems(tt.problems), rules, tracer()).Handle(t.Context(), app.ListRulesQuery{
				OwnerID: careOwnerID, Locale: "ca", Problem: tt.problem,
			})

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			views, ok := got.([]app.RuleView)
			require.True(t, ok)
			require.Len(t, views, tt.expected)
			if tt.expected > 0 {
				require.Equal(t, app.NamedRef{ID: ruleMildew, Name: fixtures.ProblemBuilder{}.Build().Details().Names.For("ca")}, views[0].Problem)
				require.Equal(t, soapID, views[0].Replaces.ID)
				require.NotEmpty(t, views[0].Replaces.Name)
			}
		})
	}
}
