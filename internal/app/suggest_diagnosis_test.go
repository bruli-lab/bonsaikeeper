package app_test

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func noSuggestions() *DiagnosisSuggestionRepositoryMock {
	return &DiagnosisSuggestionRepositoryMock{
		FindByCaseFunc: func(context.Context, uuid.UUID) (*health.Suggestion, error) { return nil, health.ErrSuggestionNotFound },
	}
}

func casePhotos(n int) []*photo.Photo {
	photos := make([]*photo.Photo, 0, n)
	for i := range n {
		photos = append(photos, fixtures.PhotoBuilder{
			ID: new(uuid.New()), TreeID: &bigJuniper, CaseID: &caseID, TakenOn: new(time.Date(2026, time.November, 28-i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)),
		}.Build())
	}
	return photos
}

type suggestDeps struct {
	health      healthDeps
	storage     *PhotoStorageMock
	suggestions *DiagnosisSuggestionRepositoryMock
	advisor     *DiagnosisAdvisorMock
}

type suggestErrs struct {
	health   healthErrs
	photos   []*photo.Photo
	count    int
	countErr error
	storage  error
	advisor  error
	save     error
	previous *health.Suggestion
	findErr  error
}

func newSuggestDeps(errs *suggestErrs) suggestDeps {
	h := newHealthDeps(&errs.health)
	photos := errs.photos
	h.photos.FindByCaseFunc = func(context.Context, uuid.UUID) ([]*photo.Photo, error) { return photos, errs.health.photos }
	return suggestDeps{
		health: h,
		storage: &PhotoStorageMock{GetFunc: func(_ context.Context, id uuid.UUID, size photo.Size) (io.ReadCloser, error) {
			if errs.storage != nil {
				return nil, errs.storage
			}
			return io.NopCloser(strings.NewReader(id.String() + "/" + size.String())), nil
		}},
		suggestions: &DiagnosisSuggestionRepositoryMock{
			FindByCaseFunc: func(context.Context, uuid.UUID) (*health.Suggestion, error) {
				switch {
				case errs.findErr != nil:
					return nil, errs.findErr
				case errs.previous == nil:
					return nil, health.ErrSuggestionNotFound
				}
				return errs.previous, nil
			},
			CountSinceFunc: func(context.Context, uuid.UUID, time.Time) (int, error) { return errs.count, errs.countErr },
			SaveFunc:       func(context.Context, *health.Suggestion) error { return errs.save },
		},
		advisor: &DiagnosisAdvisorMock{SuggestFunc: func(context.Context, *app.DiagnosisRequest) (*app.DiagnosisAdvice, error) {
			if errs.advisor != nil {
				return nil, errs.advisor
			}
			return &app.DiagnosisAdvice{Model: "claude-opus-5-5", Candidates: []health.Candidate{
				{ProblemID: thripsID, Confidence: health.HighConfidence, Reason: "Silver streaks on the needles.", Check: "Shake a branch over white paper."},
				{ProblemID: strangerProb, Confidence: health.MediumConfidence, Reason: "x", Check: "y"},
				{ProblemID: uuid.New(), Confidence: health.LowConfidence, Reason: "x", Check: "y"},
				{ProblemID: mildewID, Confidence: "certain", Reason: "x", Check: "y"},
				{ProblemID: thripsID, Confidence: health.LowConfidence, Reason: "again", Check: "again"},
			}}, nil
		}},
	}
}

func (d suggestDeps) handler(limit int, withAdvisor bool) *app.SuggestDiagnosis {
	deps := &app.SuggestDiagnosisDeps{
		Users: d.health.users, Species: d.health.species, Trees: d.health.trees, Problems: d.health.problems, Cases: d.health.cases,
		Photos: d.health.photos, Storage: d.storage, Suggestions: d.suggestions, DailyLimit: limit,
	}
	if withAdvisor {
		deps.Advisor = d.advisor
	}
	return app.NewSuggestDiagnosis(deps, tracer())
}

func answeredSuggestion(t *testing.T, photos []*photo.Photo, note string) *health.Suggestion {
	t.Helper()
	c, err := newHealthDeps(&healthErrs{}).cases.FindByID(t.Context(), caseID)
	require.NoError(t, err)
	ids := make([]uuid.UUID, 0, len(photos))
	for _, p := range photos {
		ids = append(ids, p.ID())
	}
	return health.RestoreSuggestion(&health.SuggestionData{
		CaseID: caseID, OwnerID: careOwnerID, Fingerprint: health.SuggestionFingerprint(c, ids), Model: "claude-opus-5-5", Context: note, CreatedAt: now,
	})
}

func TestSuggestDiagnosis_Handle(t *testing.T) {
	t.Parallel()
	cured := []health.CaseTree{{TreeID: bigJuniper, Result: health.Cured}}
	closed := fixtures.CaseBuilder{ID: &caseID, OwnerID: &careOwnerID, ClosedOn: new("2026-11-30"), Trees: &cured}.Build()
	own, one := app.SuggestDiagnosisCmd{CaseID: caseID, OwnerID: careOwnerID}, casePhotos(1)
	badContext := app.SuggestDiagnosisCmd{CaseID: caseID, OwnerID: careOwnerID, Context: "Full sun\x00"}
	upToDate := answeredSuggestion(t, one, "")
	tests := []struct {
		name        string
		cmd         cqs.Command
		noAdvisor   bool
		errs        suggestErrs
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, errs: suggestErrs{photos: one}, expectedErr: cqs.InvalidCommandError{}},
		{name: "the feature off", cmd: own, noAdvisor: true, errs: suggestErrs{photos: one}, expectedErr: health.ErrSuggestionDisabled},
		{name: "someone else's case", cmd: app.SuggestDiagnosisCmd{CaseID: caseID, OwnerID: uuid.New()}, errs: suggestErrs{photos: one}, expectedErr: health.ErrCaseNotFound},
		{name: "a closed case", cmd: own, errs: suggestErrs{photos: one, health: healthErrs{stored: closed}}, expectedErr: health.ErrCaseClosed},
		{name: "no photos", cmd: own, expectedErr: health.ErrNoCasePhotos},
		{name: "failing photos", cmd: own, errs: suggestErrs{health: healthErrs{photos: errTest}}, expectedErr: errTest},
		{name: "the daily limit reached", cmd: own, errs: suggestErrs{photos: one, count: 10}, expectedErr: health.ErrSuggestionLimit},
		{name: "a failing count", cmd: own, errs: suggestErrs{photos: one, countErr: errTest}, expectedErr: errTest},
		{name: "an invalid context", cmd: badContext, errs: suggestErrs{photos: one}, expectedErr: health.ErrInvalidSuggestionContext},
		{name: "an up to date suggestion", cmd: own, errs: suggestErrs{photos: one, previous: upToDate}, expectedErr: health.ErrSuggestionUpToDate},
		{name: "a failing previous suggestion", cmd: own, errs: suggestErrs{photos: one, findErr: errTest}, expectedErr: errTest},
		{name: "failing problems", cmd: own, errs: suggestErrs{photos: one, health: healthErrs{problems: errTest}}, expectedErr: errTest},
		{name: "a failing storage", cmd: own, errs: suggestErrs{photos: one, storage: errTest}, expectedErr: errTest},
		{name: "a failing advisor", cmd: own, errs: suggestErrs{photos: one, advisor: health.ErrSuggestionFailed}, expectedErr: health.ErrSuggestionFailed},
		{name: "a failing save", cmd: own, errs: suggestErrs{photos: one, save: errTest}, expectedErr: errTest},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when SuggestDiagnosis is handled,
		then it returns an error`, func(t *testing.T) {
			t.Parallel()
			deps := newSuggestDeps(&tt.errs)

			_, err := deps.handler(10, !tt.noAdvisor).Handle(t.Context(), tt.cmd)

			requireError(t, tt.expectedErr, err)
			if tt.errs.save == nil {
				require.Empty(t, deps.suggestions.SaveCalls())
			}
		})
	}

	t.Run(`Given an open case with six photos,
	when SuggestDiagnosis is handled,
	then it sends the four newest with the context and saves only the known candidates`, func(t *testing.T) {
		t.Parallel()
		photos := casePhotos(6)
		deps := newSuggestDeps(&suggestErrs{photos: photos, count: 9})

		_, err := deps.handler(10, true).Handle(t.Context(), app.SuggestDiagnosisCmd{CaseID: caseID, OwnerID: careOwnerID, Locale: "ca", At: now})

		require.NoError(t, err)
		require.Len(t, deps.advisor.SuggestCalls(), 1)
		req := deps.advisor.SuggestCalls()[0].Req
		require.Equal(t, "ca", req.Locale)
		require.Equal(t, time.December, req.Month)
		require.Equal(t, 3, req.DaysSince)
		require.Len(t, req.Photos, health.MaxSuggestionPhotos)
		require.Equal(t, photos[0].ID().String()+"/medium", string(req.Photos[0].JPEG))
		require.Equal(t, "2026-11-28", req.Photos[0].TakenOn)
		require.Len(t, req.Trees, 2)
		require.Len(t, req.Problems, 2)
		require.Less(t, req.Problems[0].ID.String(), req.Problems[1].ID.String())
		since := deps.suggestions.CountSinceCalls()[0].Since
		require.Equal(t, 0, since.Hour())
		saved := deps.suggestions.SaveCalls()[0].S.Data()
		require.Equal(t, caseID, saved.CaseID)
		require.Equal(t, careOwnerID, saved.OwnerID)
		require.Equal(t, "claude-opus-5-5", saved.Model)
		require.Equal(t, now, saved.CreatedAt)
		require.Equal(t, []health.Candidate{
			{ProblemID: thripsID, Confidence: health.HighConfidence, Reason: "Silver streaks on the needles.", Check: "Shake a branch over white paper."},
		}, saved.Candidates)
		stored := newHealthDeps(&healthErrs{}).cases
		c, _ := stored.FindByID(t.Context(), caseID)
		ids := []uuid.UUID{photos[0].ID(), photos[1].ID(), photos[2].ID(), photos[3].ID()}
		require.Equal(t, health.SuggestionFingerprint(c, ids), saved.Fingerprint)
		require.Empty(t, req.RuledOut)
		require.Empty(t, req.Context)
		require.Empty(t, saved.Dismissed)
		require.Empty(t, saved.Context)
	})

	t.Run(`Given a previous suggestion with a dismissed problem,
	when SuggestDiagnosis is handled,
	then it tells the advisor, keeps it dismissed and drops it from the new candidates`, func(t *testing.T) {
		t.Parallel()
		previous := health.RestoreSuggestion(&health.SuggestionData{
			CaseID: caseID, OwnerID: careOwnerID, Fingerprint: "old", Model: "claude-opus-5-5", CreatedAt: now,
			Candidates: []health.Candidate{{ProblemID: thripsID, Confidence: health.LowConfidence, Reason: "x", Check: "y"}},
			Dismissed:  []uuid.UUID{thripsID},
		})
		deps := newSuggestDeps(&suggestErrs{photos: casePhotos(1), previous: previous})

		_, err := deps.handler(10, true).Handle(t.Context(), app.SuggestDiagnosisCmd{CaseID: caseID, OwnerID: careOwnerID, Locale: "ca", At: now})

		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{thripsID}, deps.advisor.SuggestCalls()[0].Req.RuledOut)
		saved := deps.suggestions.SaveCalls()[0].S.Data()
		require.Empty(t, saved.Candidates)
		require.Equal(t, []uuid.UUID{thripsID}, saved.Dismissed)
	})

	t.Run(`Given an up to date suggestion and a new context from the owner,
	when SuggestDiagnosis is handled,
	then it sends the context to the advisor and saves it with the suggestion`, func(t *testing.T) {
		t.Parallel()
		photos := casePhotos(1)
		deps := newSuggestDeps(&suggestErrs{photos: photos, previous: answeredSuggestion(t, photos, "Full sun.")})
		cmd := app.SuggestDiagnosisCmd{CaseID: caseID, OwnerID: careOwnerID, Locale: "ca", Context: "  Repotted two weeks ago.  ", At: now}

		_, err := deps.handler(10, true).Handle(t.Context(), cmd)

		require.NoError(t, err)
		require.Equal(t, "Repotted two weeks ago.", deps.advisor.SuggestCalls()[0].Req.Context)
		require.Equal(t, "Repotted two weeks ago.", deps.suggestions.SaveCalls()[0].S.Context())
	})

	t.Run(`Given no daily limit,
	when SuggestDiagnosis is handled,
	then it does not count the requests`, func(t *testing.T) {
		t.Parallel()
		deps := newSuggestDeps(&suggestErrs{photos: casePhotos(1), count: 50})

		_, err := deps.handler(0, true).Handle(t.Context(), app.SuggestDiagnosisCmd{CaseID: caseID, OwnerID: careOwnerID, Locale: "en", At: now})

		require.NoError(t, err)
		require.Empty(t, deps.suggestions.CountSinceCalls())
		require.Len(t, deps.suggestions.SaveCalls(), 1)
	})
}

func TestFindCase_Suggestion(t *testing.T) {
	t.Parallel()
	stored := storedCase()
	photoID := fixtures.PhotoBuilder{}.Build().ID()
	tests := []struct {
		name        string
		fingerprint string
		stale       bool
	}{
		{name: "the same photos and symptoms", fingerprint: health.SuggestionFingerprint(stored, []uuid.UUID{photoID})},
		{name: "a new photo", fingerprint: health.SuggestionFingerprint(stored, nil), stale: true},
	}
	for _, tt := range tests {
		t.Run(`Given a stored suggestion with `+tt.name+`,
		when FindCase is handled,
		then it shows the suggestion and whether it is stale`, func(t *testing.T) {
			t.Parallel()
			deps := newHealthDeps(&healthErrs{})
			suggestion := health.RestoreSuggestion(&health.SuggestionData{
				CaseID: caseID, OwnerID: careOwnerID, Fingerprint: tt.fingerprint, Model: "claude-opus-5-5", Context: "Full sun.", CreatedAt: now,
				Candidates: []health.Candidate{
					{ProblemID: mildewID, Confidence: health.MediumConfidence, Reason: "White powder.", Check: "Rub it off."},
					{ProblemID: strangerProb, Confidence: health.LowConfidence, Reason: "x", Check: "y"},
				},
			})
			suggestions := &DiagnosisSuggestionRepositoryMock{
				FindByCaseFunc: func(context.Context, uuid.UUID) (*health.Suggestion, error) { return suggestion, nil },
			}

			result, err := app.NewFindCase(deps.users, deps.species, deps.trees, deps.problems, deps.cases, deps.photos, suggestions, tracer()).
				Handle(t.Context(), app.FindCaseQuery{ID: caseID, OwnerID: careOwnerID, Locale: "ca", At: now})

			require.NoError(t, err)
			v, ok := result.(app.CaseView)
			require.True(t, ok)
			require.Equal(t, &app.SuggestionView{
				On: "2026-12-01", Model: "claude-opus-5-5", Context: "Full sun.", Stale: tt.stale,
				Candidates: []app.CandidateView{{
					ProblemID: mildewID, Problem: "Oïdi", Kind: "fungus", Confidence: "medium", Reason: "White powder.", Check: "Rub it off.", Current: true,
				}},
			}, v.Suggestion)
		})
	}

	t.Run(`Given a stored suggestion with a dismissed candidate,
	when FindCase is handled,
	then it hides the candidate and lists it as dismissed`, func(t *testing.T) {
		t.Parallel()
		deps := newHealthDeps(&healthErrs{})
		suggestion := health.RestoreSuggestion(&health.SuggestionData{
			CaseID: caseID, OwnerID: careOwnerID, Fingerprint: "fp", Model: "claude-opus-5-5", CreatedAt: now,
			Candidates: []health.Candidate{{ProblemID: mildewID, Confidence: health.MediumConfidence, Reason: "White powder.", Check: "Rub it off."}},
			Dismissed:  []uuid.UUID{mildewID, strangerProb},
		})
		suggestions := &DiagnosisSuggestionRepositoryMock{
			FindByCaseFunc: func(context.Context, uuid.UUID) (*health.Suggestion, error) { return suggestion, nil },
		}

		result, err := app.NewFindCase(deps.users, deps.species, deps.trees, deps.problems, deps.cases, deps.photos, suggestions, tracer()).
			Handle(t.Context(), app.FindCaseQuery{ID: caseID, OwnerID: careOwnerID, Locale: "ca", At: now})

		require.NoError(t, err)
		v, ok := result.(app.CaseView)
		require.True(t, ok)
		require.Empty(t, v.Suggestion.Candidates)
		require.Equal(t, []string{"Oïdi"}, v.Suggestion.Dismissed)
	})

	t.Run(`Given a failing suggestion repository,
	when FindCase is handled,
	then it returns the error`, func(t *testing.T) {
		t.Parallel()
		deps := newHealthDeps(&healthErrs{})
		suggestions := &DiagnosisSuggestionRepositoryMock{
			FindByCaseFunc: func(context.Context, uuid.UUID) (*health.Suggestion, error) { return nil, errTest },
		}

		_, err := app.NewFindCase(deps.users, deps.species, deps.trees, deps.problems, deps.cases, deps.photos, suggestions, tracer()).
			Handle(t.Context(), app.FindCaseQuery{ID: caseID, OwnerID: careOwnerID, Locale: "ca", At: now})

		requireError(t, errTest, err)
	})
}
