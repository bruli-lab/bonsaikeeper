//go:build infra

package postgres_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestDiagnosisSuggestionRepository(t *testing.T) {
	t.Parallel()
	t.Run(`Given an open case,
	when its suggestion is saved twice, read, counted and the case deleted,
	then the latest suggestion stays, every request counts and the case takes its suggestion with it`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		cases := postgres.NewCaseRepository(w.pool, tracer())
		problems := postgres.NewProblemRepository(w.pool, tracer())
		repo := postgres.NewDiagnosisSuggestionRepository(w.pool, tracer())
		catalogue, err := problems.FindVisible(t.Context(), w.owner)
		require.NoError(t, err)
		free := health.Diagnosis{Kind: health.Unknown, ProblemName: "Dark spots", Certainty: health.Suspected}
		c := fixtures.CaseBuilder{ID: new(uuid.New()), OwnerID: &w.owner, Diagnosis: &free, Trees: &[]health.CaseTree{{TreeID: w.olive1.ID()}}}.Build()
		require.NoError(t, cases.Add(t.Context(), c))
		known := func(uuid.UUID) bool { return true }

		_, err = repo.FindByCase(t.Context(), c.ID())
		require.ErrorIs(t, err, health.ErrSuggestionNotFound)

		first := health.NewSuggestion(c, "first", "claude-opus-5-5", []health.Candidate{
			{ProblemID: catalogue[0].ID(), Confidence: health.HighConfidence, Reason: "Dark spots.", Check: "Look under the leaves."},
		}, known, fixtures.CreatedAt)
		require.NoError(t, repo.Save(t.Context(), first))
		later := fixtures.CreatedAt.Add(2 * time.Hour)
		second := health.NewSuggestion(c, "second", "claude-haiku-5-5", []health.Candidate{
			{ProblemID: catalogue[1].ID(), Confidence: health.LowConfidence, Reason: "Yellow leaves.", Check: "Check the roots."},
			{ProblemID: catalogue[2].ID(), Confidence: health.MediumConfidence, Reason: "Webs.", Check: "Use a lens."},
		}, known, later)
		require.NoError(t, second.AddContext("Repotted two weeks ago."))
		require.NoError(t, repo.Save(t.Context(), second))

		found, err := repo.FindByCase(t.Context(), c.ID())
		require.NoError(t, err)
		require.Equal(t, second.Data().Candidates, found.Data().Candidates)
		require.Equal(t, "claude-haiku-5-5", found.Data().Model)
		require.True(t, found.Matches("second"))
		require.Equal(t, w.owner, found.Data().OwnerID)
		require.True(t, later.Equal(found.Data().CreatedAt))
		require.Empty(t, found.Dismissed())
		require.Equal(t, "Repotted two weeks ago.", found.Context())

		require.NoError(t, found.Dismiss(catalogue[2].ID()))
		require.NoError(t, repo.SaveDismissed(t.Context(), found))
		found, err = repo.FindByCase(t.Context(), c.ID())
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{catalogue[2].ID()}, found.Dismissed())
		other := fixtures.CaseBuilder{ID: new(uuid.New()), OwnerID: &w.owner, Diagnosis: &free, Trees: &[]health.CaseTree{{TreeID: w.olive1.ID()}}}.Build()
		require.ErrorIs(t, repo.SaveDismissed(t.Context(), health.NewSuggestion(other, "x", "m", nil, known, later)), health.ErrSuggestionNotFound)

		count, err := repo.CountSince(t.Context(), w.owner, fixtures.CreatedAt)
		require.NoError(t, err)
		require.Equal(t, 2, count)
		count, err = repo.CountSince(t.Context(), w.owner, fixtures.CreatedAt.Add(time.Hour))
		require.NoError(t, err)
		require.Equal(t, 1, count)
		count, err = repo.CountSince(t.Context(), w.other, fixtures.CreatedAt)
		require.NoError(t, err)
		require.Zero(t, count)

		require.NoError(t, cases.Delete(t.Context(), c.ID()))
		_, err = repo.FindByCase(t.Context(), c.ID())
		require.ErrorIs(t, err, health.ErrSuggestionNotFound)
		count, err = repo.CountSince(t.Context(), w.owner, fixtures.CreatedAt)
		require.NoError(t, err)
		require.Equal(t, 2, count)
	})
}
