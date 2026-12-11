package web_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/stretchr/testify/require"
)

func suggestedCase(stale bool) *app.CaseView {
	c := openCase
	c.Suggestion = &app.SuggestionView{
		On: "2026-12-01", Model: "claude-opus-5-5", Context: "Full sun.", Stale: stale,
		Candidates: []app.CandidateView{
			{
				ProblemID: powderyMildew.ID, Problem: "Oïdi", Kind: "fungus", Confidence: "high",
				Reason: "White powder on the leaves.", Check: "Rub a leaf.", Current: true,
			},
			{ProblemID: ownProblem.ID, Problem: "Taques del balcó", Kind: "abiotic", Confidence: "low", Reason: "Spots.", Check: "Move it."},
		},
	}
	return &c
}

func withSuggestion(c *app.CaseView, enabled bool) func(o *envOptions) {
	return func(o *envOptions) {
		withHealth(o)
		o.cases = []app.CaseView{*c, closedCase}
		o.diagnosis = enabled
	}
}

func TestHandler_CaseSuggestion(t *testing.T) {
	t.Parallel()
	casePath := "/health/" + openCase.ID.String()
	t.Run(`Given an open case with photos and the suggestion enabled,
	when its page is requested,
	then it offers to suggest a diagnosis`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withSuggestion(&openCase, true)).get(t, casePath, true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `action="`+casePath+`/suggest#suggestion"`)
		require.Contains(t, resp.Body, "Suggereix un diagnòstic")
		require.Contains(t, resp.Body, "Claude (Anthropic)")
		require.Contains(t, resp.Body, "Context de l&#39;arbre (opcional)")
		require.Contains(t, resp.Body, `name="context"`)
		require.NotContains(t, resp.Body, `<details class="bk-suggestion-more">`)
	})

	t.Run(`Given the suggestion disabled,
	when the case page is requested,
	then it does not offer it`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withSuggestion(&openCase, false)).get(t, casePath, true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.NotContains(t, resp.Body, `id="suggestion"`)
	})

	t.Run(`Given an open case without photos,
	when its page is requested,
	then it does not offer the suggestion`, func(t *testing.T) {
		t.Parallel()
		c := openCase
		c.Photos = nil

		resp := newEnv(t, withSuggestion(&c, true)).get(t, casePath, true)

		require.NotContains(t, resp.Body, "/suggest")
	})

	t.Run(`Given a stored suggestion that still matches the case,
	when the case page is requested,
	then it shows the candidates with apply only for the ones not applied and asks again only behind the context form`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withSuggestion(suggestedCase(false), true)).get(t, casePath+"?saved=suggested", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "S&#39;ha desat el suggeriment de diagnòstic.")
		require.Contains(t, resp.Body, "Suggeriment del")
		require.Contains(t, resp.Body, "claude-opus-5-5")
		require.Contains(t, resp.Body, "White powder on the leaves.")
		require.Contains(t, resp.Body, "Confiança alta")
		require.Contains(t, resp.Body, "És el diagnòstic actual.")
		require.Contains(t, resp.Body, `name="problem" value="`+ownProblem.ID.String()+`"`)
		require.NotContains(t, resp.Body, `name="problem" value="`+powderyMildew.ID.String()+`"`)
		require.Contains(t, resp.Body, `name="certainty" value="suspected"`)
		require.Contains(t, resp.Body, `action="`+casePath+`/suggestion/`+ownProblem.ID.String()+`/dismiss"`)
		require.NotContains(t, resp.Body, `/suggestion/`+powderyMildew.ID.String()+`/dismiss"`)
		require.Contains(t, resp.Body, `<span class="bk-suggestion-label">Context:</span> Full sun.`)
		require.Contains(t, resp.Body, `<details class="bk-suggestion-more">`)
		require.Contains(t, resp.Body, "Afegeix context i torna a suggerir")
		require.Contains(t, resp.Body, `name="context"`)
		require.Contains(t, resp.Body, `>Full sun.</textarea>`)
		require.NotContains(t, resp.Body, "Hi ha fotos o símptomes nous")
	})

	t.Run(`Given a stored suggestion and new photos since,
	when the case page is requested,
	then it warns and offers to ask again`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withSuggestion(suggestedCase(true), true)).get(t, casePath, true)

		require.Contains(t, resp.Body, "Hi ha fotos o símptomes nous")
		require.Contains(t, resp.Body, "Torna a suggerir")
		require.Contains(t, resp.Body, `action="`+casePath+`/suggest#suggestion"`)
		require.NotContains(t, resp.Body, `<details class="bk-suggestion-more">`)
	})

	t.Run(`Given a stored suggestion without candidates,
	when the case page is requested,
	then it says nothing in the catalogue fits`, func(t *testing.T) {
		t.Parallel()
		c := openCase
		c.Suggestion = &app.SuggestionView{On: "2026-12-01", Model: "claude-opus-5-5"}

		resp := newEnv(t, withSuggestion(&c, true)).get(t, casePath, true)

		require.Contains(t, resp.Body, "Cap problema del teu catàleg encaixa")
	})

	t.Run(`Given an open case,
	when a suggestion is asked,
	then the command is sent and it goes back to the suggestion`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withSuggestion(&openCase, true))

		resp := e.post(t, casePath+"/suggest", url.Values{"context": {"Repotted two weeks ago."}}, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, casePath+"?saved=suggested#suggestion", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.SuggestDiagnosisCmdName)[0].(app.SuggestDiagnosisCmd)
		require.True(t, ok)
		require.Equal(t, openCase.ID, cmd.CaseID)
		require.Equal(t, e.user.ID, cmd.OwnerID)
		require.Equal(t, "ca", cmd.Locale)
		require.Equal(t, "Repotted two weeks ago.", cmd.Context)
		require.False(t, cmd.At.IsZero())
	})

	errorTests := []struct {
		name     string
		err      error
		expected string
	}{
		{name: "the daily limit reached", err: health.ErrSuggestionLimit, expected: "Ja has demanat tots els suggeriments d&#39;avui."},
		{name: "a case without photos", err: health.ErrNoCasePhotos, expected: "Afegeix almenys una foto al cas"},
		{name: "a failing service", err: health.ErrSuggestionFailed, expected: "No s&#39;ha pogut obtenir el suggeriment."},
		{name: "a refused request", err: health.ErrSuggestionRefused, expected: "Claude no ha volgut respondre"},
		{name: "the suggestion disabled", err: health.ErrSuggestionDisabled, expected: "El suggeriment de diagnòstic no està activat."},
		{name: "an invalid context", err: health.ErrInvalidSuggestionContext, expected: "El context no pot passar de 1000 caràcters."},
		{name: "an up to date suggestion", err: health.ErrSuggestionUpToDate, expected: "El suggeriment ja és al dia."},
	}
	for _, tt := range errorTests {
		t.Run(`Given `+tt.name+`,
		when a suggestion is asked,
		then the case page shows the error in the suggestion panel`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withSuggestion(&openCase, true)(o)
				o.commandErrs[app.SuggestDiagnosisCmdName] = tt.err
			})

			resp := e.post(t, casePath+"/suggest", url.Values{"context": {"Full sun."}}, true)

			require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
			require.Contains(t, resp.Body, tt.expected)
			require.Contains(t, resp.Body, `>Full sun.</textarea>`)
		})
	}

	t.Run(`Given a case without photos,
	when a suggestion is asked,
	then the case page shows why it cannot be suggested`, func(t *testing.T) {
		t.Parallel()
		c := openCase
		c.Photos = nil
		e := newEnv(t, func(o *envOptions) {
			withSuggestion(&c, true)(o)
			o.commandErrs[app.SuggestDiagnosisCmdName] = health.ErrNoCasePhotos
		})

		resp := e.post(t, casePath+"/suggest", nil, true)

		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		require.Contains(t, resp.Body, "Afegeix almenys una foto al cas")
		require.NotContains(t, resp.Body, "/suggest#suggestion")
	})

	redirectTests := []struct {
		name           string
		err            error
		expectedStatus int
	}{
		{name: "someone else's case", err: health.ErrCaseNotFound, expectedStatus: http.StatusNotFound},
		{name: "a closed case", err: health.ErrCaseClosed, expectedStatus: http.StatusSeeOther},
	}
	for _, tt := range redirectTests {
		t.Run(`Given `+tt.name+`,
		when a suggestion is asked,
		then it answers like the other case actions`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withSuggestion(&openCase, true)(o)
				o.commandErrs[app.SuggestDiagnosisCmdName] = tt.err
			})

			resp := e.post(t, casePath+"/suggest", nil, true)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
		})
	}

	t.Run(`Given an invalid case id,
	when a suggestion is asked,
	then it answers not found`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withSuggestion(&openCase, true)).post(t, "/health/nope/suggest", nil, true)

		require.Equal(t, http.StatusNotFound, resp.StatusCode)
	})

	t.Run(`Given a stored suggestion with dismissed problems,
	when the case page is requested,
	then it lists them`, func(t *testing.T) {
		t.Parallel()
		c := suggestedCase(false)
		c.Suggestion.Dismissed = []string{"Trips", "Pugó"}

		resp := newEnv(t, withSuggestion(c, true)).get(t, casePath, true)

		require.Contains(t, resp.Body, "Descartats: Trips, Pugó")
	})

	t.Run(`Given a candidate of the stored suggestion,
	when it is dismissed,
	then the command is sent and it goes back to the suggestion`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withSuggestion(suggestedCase(false), true))

		resp := e.post(t, casePath+"/suggestion/"+ownProblem.ID.String()+"/dismiss", nil, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, casePath+"?saved=dismissed#suggestion", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.DismissCandidateCmdName)[0].(app.DismissCandidateCmd)
		require.True(t, ok)
		require.Equal(t, app.DismissCandidateCmd{CaseID: openCase.ID, OwnerID: e.user.ID, ProblemID: ownProblem.ID}, cmd)
	})

	dismissTests := []struct {
		name           string
		path           string
		err            error
		expectedStatus int
	}{
		{name: "an invalid problem id", path: casePath + "/suggestion/nope/dismiss", expectedStatus: http.StatusNotFound},
		{name: "an invalid case id", path: "/health/nope/suggestion/" + ownProblem.ID.String() + "/dismiss", expectedStatus: http.StatusNotFound},
		{name: "a problem that is not a candidate", err: health.ErrCandidateNotFound, expectedStatus: http.StatusNotFound},
		{name: "a case without suggestion", err: health.ErrSuggestionNotFound, expectedStatus: http.StatusNotFound},
		{name: "a closed case", err: health.ErrCaseClosed, expectedStatus: http.StatusSeeOther},
		{name: "a failing command", err: errTest, expectedStatus: http.StatusInternalServerError},
	}
	for _, tt := range dismissTests {
		t.Run(`Given `+tt.name+`,
		when a candidate is dismissed,
		then it answers like the other case actions`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withSuggestion(suggestedCase(false), true)(o)
				o.commandErrs[app.DismissCandidateCmdName] = tt.err
			})
			path := tt.path
			if path == "" {
				path = casePath + "/suggestion/" + ownProblem.ID.String() + "/dismiss"
			}

			resp := e.post(t, path, nil, true)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
		})
	}
}
