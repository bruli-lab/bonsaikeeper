package app_test

import (
	"context"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func storedSuggestion() *health.Suggestion {
	return health.RestoreSuggestion(&health.SuggestionData{
		CaseID: caseID, OwnerID: careOwnerID, Fingerprint: "fp", Model: "claude-opus-5-5", CreatedAt: now,
		Candidates: []health.Candidate{
			{ProblemID: mildewID, Confidence: health.MediumConfidence, Reason: "White powder.", Check: "Rub it off."},
			{ProblemID: thripsID, Confidence: health.LowConfidence, Reason: "Streaks.", Check: "Shake a branch."},
		},
	})
}

func TestDismissCandidate_Handle(t *testing.T) {
	t.Parallel()
	cured := []health.CaseTree{{TreeID: bigJuniper, Result: health.Cured}}
	closed := fixtures.CaseBuilder{ID: &caseID, OwnerID: &careOwnerID, ClosedOn: new("2026-11-30"), Trees: &cured}.Build()
	own := app.DismissCandidateCmd{CaseID: caseID, OwnerID: careOwnerID, ProblemID: thripsID}
	unknown := app.DismissCandidateCmd{CaseID: caseID, OwnerID: careOwnerID, ProblemID: uuid.New()}
	tests := []struct {
		name        string
		cmd         cqs.Command
		stored      *health.Case
		findErr     error
		saveErr     error
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "someone else's case", cmd: app.DismissCandidateCmd{CaseID: caseID, OwnerID: uuid.New(), ProblemID: thripsID}, expectedErr: health.ErrCaseNotFound},
		{name: "a closed case", cmd: own, stored: closed, expectedErr: health.ErrCaseClosed},
		{name: "no suggestion", cmd: own, findErr: health.ErrSuggestionNotFound, expectedErr: health.ErrSuggestionNotFound},
		{name: "a problem that is not a candidate", cmd: unknown, expectedErr: health.ErrCandidateNotFound},
		{name: "a failing save", cmd: own, saveErr: errTest, expectedErr: errTest},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when DismissCandidate is handled,
		then it returns an error`, func(t *testing.T) {
			t.Parallel()
			deps := newHealthDeps(&healthErrs{stored: tt.stored})
			suggestions := &DiagnosisSuggestionRepositoryMock{
				FindByCaseFunc: func(context.Context, uuid.UUID) (*health.Suggestion, error) {
					if tt.findErr != nil {
						return nil, tt.findErr
					}
					return storedSuggestion(), nil
				},
				SaveDismissedFunc: func(context.Context, *health.Suggestion) error { return tt.saveErr },
			}

			_, err := app.NewDismissCandidate(deps.cases, suggestions, tracer()).Handle(t.Context(), tt.cmd)

			requireError(t, tt.expectedErr, err)
		})
	}

	t.Run(`Given a stored suggestion,
	when one of its candidates is dismissed,
	then the suggestion is saved with it dismissed`, func(t *testing.T) {
		t.Parallel()
		deps := newHealthDeps(&healthErrs{})
		suggestions := &DiagnosisSuggestionRepositoryMock{
			FindByCaseFunc:    func(context.Context, uuid.UUID) (*health.Suggestion, error) { return storedSuggestion(), nil },
			SaveDismissedFunc: func(context.Context, *health.Suggestion) error { return nil },
		}

		_, err := app.NewDismissCandidate(deps.cases, suggestions, tracer()).Handle(t.Context(), own)

		require.NoError(t, err)
		require.Len(t, suggestions.SaveDismissedCalls(), 1)
		require.Equal(t, []uuid.UUID{thripsID}, suggestions.SaveDismissedCalls()[0].S.Dismissed())
	})
}
