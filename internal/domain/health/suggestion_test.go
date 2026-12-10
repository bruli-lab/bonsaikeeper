package health_test

import (
	"strings"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestParseConfidence(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"low", "medium", "high"} {
		t.Run(`Given the confidence `+value+`,
		when ParseConfidence function is called,
		then it returns it`, func(t *testing.T) {
			t.Parallel()

			c, err := health.ParseConfidence(value)

			require.NoError(t, err)
			require.Equal(t, value, c.String())
		})
	}

	t.Run(`Given an unknown confidence,
	when ParseConfidence function is called,
	then it returns an invalid confidence error`, func(t *testing.T) {
		t.Parallel()

		_, err := health.ParseConfidence("sure")

		require.ErrorIs(t, err, health.ErrInvalidConfidence)
	})
}

func TestNewSuggestion(t *testing.T) {
	t.Parallel()
	c := fixtures.CaseBuilder{}.Build()
	mildew, mites, rot, scale, stranger := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	known := func(id uuid.UUID) bool { return id != stranger }

	t.Run(`Given candidates with unknown, repeated, invalid and extra problems,
	when NewSuggestion function is called,
	then it keeps the first three valid ones`, func(t *testing.T) {
		t.Parallel()
		candidates := []health.Candidate{
			{ProblemID: stranger, Confidence: health.HighConfidence, Reason: "Not mine.", Check: "Nothing."},
			{ProblemID: mildew, Confidence: health.HighConfidence, Reason: "  White powder.  ", Check: "Rub a leaf."},
			{ProblemID: mildew, Confidence: health.LowConfidence, Reason: "Again.", Check: "Again."},
			{ProblemID: mites, Confidence: "sure", Reason: "Dots.", Check: "Shake a branch."},
			{ProblemID: mites, Confidence: health.MediumConfidence, Reason: strings.Repeat("a", health.MaxCandidateTextSize+1), Check: "Look."},
			{ProblemID: mites, Confidence: health.MediumConfidence, Reason: "Dots.", Check: "Shake a branch."},
			{ProblemID: rot, Confidence: health.LowConfidence, Reason: "Wilting.", Check: "Look at the roots."},
			{ProblemID: scale, Confidence: health.LowConfidence, Reason: "Bumps.", Check: "Scratch one."},
		}

		s := health.NewSuggestion(c, "fp", "claude-opus-5-5", candidates, known, now)

		d := s.Data()
		require.Equal(t, c.ID(), s.CaseID())
		require.Equal(t, c.OwnerID(), d.OwnerID)
		require.Equal(t, "claude-opus-5-5", d.Model)
		require.Equal(t, now, d.CreatedAt)
		require.Equal(t, []health.Candidate{
			{ProblemID: mildew, Confidence: health.HighConfidence, Reason: "White powder.", Check: "Rub a leaf."},
			{ProblemID: mites, Confidence: health.MediumConfidence, Reason: "Dots.", Check: "Shake a branch."},
			{ProblemID: rot, Confidence: health.LowConfidence, Reason: "Wilting.", Check: "Look at the roots."},
		}, s.Candidates())
		require.True(t, s.Matches("fp"))
		require.False(t, s.Matches("other"))
	})

	t.Run(`Given no candidates,
	when NewSuggestion function is called,
	then it returns an empty suggestion`, func(t *testing.T) {
		t.Parallel()

		s := health.NewSuggestion(c, "fp", "claude-haiku-5-5", nil, known, now)

		require.Empty(t, s.Candidates())
	})
}

func TestRestoreSuggestion(t *testing.T) {
	t.Parallel()
	t.Run(`Given stored suggestion data,
	when RestoreSuggestion function is called and the data is changed afterwards,
	then the suggestion keeps its own copy`, func(t *testing.T) {
		t.Parallel()
		data := &health.SuggestionData{
			CaseID: fixtures.DefaultCaseID, OwnerID: ownerID, Fingerprint: "fp", Model: "claude-opus-5-5", CreatedAt: now,
			Candidates: []health.Candidate{{ProblemID: fixtures.DefaultProblemID, Confidence: health.LowConfidence, Reason: "r", Check: "c"}},
		}

		s := health.RestoreSuggestion(data)
		data.Candidates[0].Reason = "changed"

		require.Equal(t, "r", s.Candidates()[0].Reason)
		require.Equal(t, "r", s.Data().Candidates[0].Reason)
	})
}

func TestSuggestionPhotos(t *testing.T) {
	t.Parallel()
	ids := []uuid.UUID{uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()}
	tests := []struct {
		name     string
		ids      []uuid.UUID
		expected []uuid.UUID
	}{
		{name: "no photos", ids: nil, expected: nil},
		{name: "two photos", ids: ids[:2], expected: ids[:2]},
		{name: "five photos", ids: ids, expected: ids[:health.MaxSuggestionPhotos]},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when SuggestionPhotos function is called,
		then it returns at most the first four`, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tt.expected, health.SuggestionPhotos(tt.ids))
		})
	}
}

func TestSuggestionFingerprint(t *testing.T) {
	t.Parallel()
	first, second := uuid.New(), uuid.New()
	base := health.SuggestionFingerprint(fixtures.CaseBuilder{}.Build(), []uuid.UUID{first, second})
	tests := []struct {
		name   string
		c      *health.Case
		photos []uuid.UUID
		same   bool
	}{
		{name: "the same photos in another order", c: fixtures.CaseBuilder{}.Build(), photos: []uuid.UUID{second, first}, same: true},
		{name: "a new photo", c: fixtures.CaseBuilder{}.Build(), photos: []uuid.UUID{first, second, uuid.New()}},
		{name: "other symptoms", c: fixtures.CaseBuilder{Symptoms: new("Brown spots.")}.Build(), photos: []uuid.UUID{first, second}},
		{name: "other parts", c: fixtures.CaseBuilder{Parts: &[]string{"roots"}}.Build(), photos: []uuid.UUID{first, second}},
		{name: "other trees", c: fixtures.CaseBuilder{Trees: &[]health.CaseTree{{TreeID: maple}}}.Build(), photos: []uuid.UUID{first, second}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when SuggestionFingerprint function is called,
		then the fingerprint changes only when what is sent changes`, func(t *testing.T) {
			t.Parallel()

			fp := health.SuggestionFingerprint(tt.c, tt.photos)

			require.Equal(t, tt.same, fp == base)
		})
	}
}
