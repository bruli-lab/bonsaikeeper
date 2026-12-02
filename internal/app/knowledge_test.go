package app_test

import (
	"context"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/product"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	curedCase     = uuid.MustParse("b0b0b0b0-0000-4000-8000-000000000011")
	lostCase      = uuid.MustParse("b0b0b0b0-0000-4000-8000-000000000012")
	untreatedCase = uuid.MustParse("b0b0b0b0-0000-4000-8000-000000000013")
	lastSoap      = uuid.MustParse("b0b0b0b0-0000-4000-8000-000000000021")
)

func knowledgeCases() []*health.Case {
	thrips := health.Diagnosis{Kind: health.Pest, ProblemID: thripsID, Certainty: health.Confirmed}
	stranger := uuid.New()
	return []*health.Case{
		fixtures.CaseBuilder{
			ID: &curedCase, OwnerID: &careOwnerID, ClosedOn: new("2026-07-01"), Lessons: new("Soap twice."),
			Trees: &[]health.CaseTree{{TreeID: bigJuniper, Result: health.Cured}, {TreeID: balconyOlive, Result: health.Improved}},
		}.Build(),
		fixtures.CaseBuilder{
			ID: &lostCase, OwnerID: &careOwnerID, ClosedOn: new("2026-09-01"), Trees: &[]health.CaseTree{{TreeID: smallJuniper, Result: health.Lost}},
		}.Build(),
		fixtures.CaseBuilder{
			ID: &untreatedCase, OwnerID: &careOwnerID, ClosedOn: new("2026-08-01"), Trees: &[]health.CaseTree{{TreeID: bigJuniper, Result: health.NoEffect}},
		}.Build(),
		fixtures.CaseBuilder{ID: new(uuid.New()), OwnerID: &careOwnerID, Trees: &[]health.CaseTree{{TreeID: bigJuniper}}}.Build(),
		fixtures.CaseBuilder{ID: new(uuid.New()), OwnerID: &careOwnerID, Diagnosis: &thrips, ClosedOn: new("2026-09-01")}.Build(),
		fixtures.CaseBuilder{ID: new(uuid.New()), OwnerID: &stranger, ClosedOn: new("2026-09-01")}.Build(),
	}
}

func knowledgeApplication(id, caseID uuid.UUID, on string, productID uuid.UUID, trees ...uuid.UUID) *care.Application {
	return fixtures.ApplicationBuilder{
		ID: &id, OwnerID: &careOwnerID, CaseID: &caseID, AppliedOn: &on, Method: new(product.Spray), TreeIDs: &trees,
		Products: &[]care.ProductDose{fixtures.ProductDose(productID, "5 ml/L")},
	}.Build()
}

func knowledgeApplications() []*care.Application {
	return []*care.Application{
		knowledgeApplication(uuid.New(), curedCase, "2026-06-01", soapID, bigJuniper, balconyOlive),
		knowledgeApplication(uuid.New(), curedCase, "2026-06-15", soapID, bigJuniper, balconyOlive),
		knowledgeApplication(lastSoap, lostCase, "2026-08-10", soapID, smallJuniper),
		knowledgeApplication(uuid.New(), lostCase, "2026-08-20", calciumID, smallJuniper),
		knowledgeApplication(uuid.New(), uuid.Nil, "2026-08-20", calciumID, bigJuniper),
	}
}

func knowledgeHandler(problemsErr error) *app.ProblemKnowledge {
	hd := newHealthDeps(&healthErrs{problems: problemsErr})
	hd.cases.FindByOwnerFunc = func(context.Context, uuid.UUID, uuid.UUID) ([]*health.Case, error) { return knowledgeCases(), nil }
	cd := newCareDeps(&careErrs{})
	cd.applications.FindByOwnerFunc = func(context.Context, uuid.UUID, *app.ApplicationFilter) ([]*care.Application, error) {
		return knowledgeApplications(), nil
	}
	return app.NewProblemKnowledge(hd.users, hd.species, cd.products, hd.trees, hd.problems, hd.cases, cd.applications, tracer())
}

func TestProblemKnowledge_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		query       cqs.Query
		problemsErr error
		expectedErr error
	}{
		{name: "an invalid query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "a problem of someone else", query: app.ProblemKnowledgeQuery{ProblemID: strangerProb, OwnerID: careOwnerID}, expectedErr: health.ErrProblemNotFound},
		{name: "a failing problem repository", query: app.ProblemKnowledgeQuery{ProblemID: mildewID, OwnerID: careOwnerID}, problemsErr: errTest, expectedErr: errTest},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the error`, func(t *testing.T) {
			t.Parallel()

			_, err := knowledgeHandler(tt.problemsErr).Handle(t.Context(), tt.query)

			requireError(t, tt.expectedErr, err)
		})
	}

	t.Run(`Given three closed mildew cases, an open one and cases of other problems or owners,
	when the knowledge of mildew is requested,
	then it sums up the treatments by result, the untreated trees and the species`, func(t *testing.T) {
		t.Parallel()

		result, err := knowledgeHandler(nil).Handle(t.Context(), app.ProblemKnowledgeQuery{
			ProblemID: mildewID, OwnerID: careOwnerID, Locale: "ca", At: now,
		})

		require.NoError(t, err)
		k, ok := result.(app.KnowledgeView)
		require.True(t, ok)
		require.Equal(t, 1, k.Open)
		require.Len(t, k.Closed, 3)
		require.Equal(t, []uuid.UUID{lostCase, untreatedCase, curedCase}, []uuid.UUID{k.Closed[0].Case.ID, k.Closed[1].Case.ID, k.Closed[2].Case.ID})
		require.Equal(t, app.CourseView{
			Products: app.ProductDoses{{ID: soapID, Name: "Sabó potàssic", Brand: "Massó", Type: "insecticide", Dose: "5 ml/L"}}, Method: "spray",
			Times: 2, EveryDays: 14, ApplicationID: k.Closed[2].Courses[0].ApplicationID,
		}, k.Closed[2].Courses[0])
		require.Empty(t, k.Closed[1].Courses)
		require.Len(t, k.Treatments, 2)
		soap := k.Treatments[0]
		require.Equal(t, "Sabó potàssic", soap.Course.Products.Names())
		require.Equal(t, lastSoap, soap.Course.ApplicationID)
		require.Equal(t, 1, soap.Course.Times)
		require.Equal(t, []int{2, 3, 2}, []int{soap.Cases, soap.Trees, soap.Worked})
		require.Equal(t, []app.ResultCount{{Result: "cured", Count: 1}, {Result: "improved", Count: 1}, {Result: "lost", Count: 1}}, soap.Results)
		calcium := k.Treatments[1]
		require.Equal(t, []int{1, 1, 0}, []int{calcium.Cases, calcium.Trees, calcium.Worked})
		require.Equal(t, []app.ResultCount{{Result: "no_effect", Count: 1}}, k.Untreated)
		require.Equal(t, []app.SpeciesCount{{Name: "Savina", Trees: 3}, {Name: "Ullastre", Trees: 1}}, k.Species)
	})
}
