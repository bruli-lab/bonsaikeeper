//go:build functional

package functional_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/tests/harness"
	"github.com/stretchr/testify/require"
)

func TestDiagnosisSuggestion(t *testing.T) {
	t.Parallel()
	t.Run(`Given the suggestion enabled with a limit of two a day,
	when the owner asks for a suggestion on a case with photos, reopens it, adds a photo, applies a candidate and asks again,
	then Claude is called only when asked, the stored suggestion is shown, the stale notice appears and the limit stops the third call`, func(t *testing.T) {
		t.Parallel()
		claude := harness.StartFakeClaude(t, "Oïdi")
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL), Env: []string{
			"ANTHROPIC_API_KEY=sk-functional", "DIAGNOSIS_API_URL=" + claude.URL, "DIAGNOSIS_MODEL=claude-haiku-5-5", "DIAGNOSIS_DAILY_LIMIT=2",
		}})
		owner := setUpOwner(t, app)
		juniper := speciesOption(t, owner.Get(t, app.BaseURL+"/trees/new").Body, "Savina pudenta")
		tree := addTree(t, owner, app, "Savina gran", juniper, "active")
		day := today(t).Format("2006-01-02")

		page := owner.Post(t, app.BaseURL+"/health/new", url.Values{
			"trees": {tree}, "noticed_on": {day}, "symptoms": {"White powder on the new shoots."}, "parts": {"shoots"},
			"kind": {"unknown"}, "problem_name": {"Something white"}, "certainty": {"suspected"},
		})
		match := openedCase.FindStringSubmatch(page.Path)
		require.NotNil(t, match, page.Path)
		caseID := match[1]
		caseURL := app.BaseURL + "/health/" + caseID
		require.NotContains(t, page.Body, "/suggest")
		page = owner.Post(t, caseURL+"/suggest", nil)
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		require.Contains(t, page.Body, "Afegeix almenys una foto al cas")
		require.Empty(t, claude.Calls())

		photo := []harness.File{{Field: "photos", Name: "mildew.png", Data: fixtures.PNG(300, 200)}}
		page = owner.PostFiles(t, app.BaseURL+"/trees/"+tree+"/photos?case="+caseID, photo, nil)
		require.Contains(t, page.Body, "Suggereix un diagnòstic")
		page = owner.Post(t, caseURL+"/suggest", nil)
		require.Equal(t, "/health/"+caseID+"?saved=suggested", page.Path)
		require.Contains(t, page.Body, "Rub a shoot: the powder wipes off.")
		require.Contains(t, page.Body, "Confiança mitjana")
		require.Contains(t, page.Body, "claude-haiku-5-5")
		mildew := problemOption(t, page.Body, "Oïdi")
		require.Contains(t, page.Body, `name="problem" value="`+mildew+`"`)
		calls := claude.Calls()
		require.Len(t, calls, 1)
		require.Equal(t, "sk-functional", calls[0].APIKey)
		require.Equal(t, 1, calls[0].Images)
		require.Contains(t, calls[0].Text, "Juniperus")
		require.Contains(t, calls[0].Text, "White powder on the new shoots.")
		require.Contains(t, calls[0].Text, "Catalan")

		page = owner.Get(t, caseURL)
		require.Contains(t, page.Body, "Rub a shoot: the powder wipes off.")
		require.Contains(t, page.Body, `<details class="bk-suggestion-more">`)
		require.Len(t, claude.Calls(), 1)

		page = owner.PostFiles(t, app.BaseURL+"/trees/"+tree+"/photos?case="+caseID, photo, nil)
		require.Contains(t, page.Body, "Hi ha fotos o símptomes nous")
		require.Contains(t, page.Body, "Torna a suggerir")
		require.Len(t, claude.Calls(), 1)

		page = owner.Post(t, caseURL+"/diagnose", url.Values{"kind": {"fungus"}, "problem": {mildew}, "certainty": {"suspected"}, "on": {day}})
		require.Equal(t, "/health/"+caseID+"?saved=diagnosed", page.Path)
		require.Contains(t, page.Body, "<h1>Oïdi</h1>")
		require.Contains(t, page.Body, "És el diagnòstic actual.")

		page = owner.Post(t, caseURL+"/suggest", url.Values{"context": {"Repotted two weeks ago."}})
		require.Equal(t, "/health/"+caseID+"?saved=suggested", page.Path)
		calls = claude.Calls()
		require.Len(t, calls, 2)
		require.Equal(t, 2, calls[1].Images)
		require.Contains(t, calls[1].Text, "Repotted two weeks ago.")
		require.Contains(t, page.Body, `<span class="bk-suggestion-label">Context:</span> Repotted two weeks ago.`)
		require.NotContains(t, page.Body, "Hi ha fotos o símptomes nous")

		page = owner.Post(t, caseURL+"/suggest", nil)
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		require.Contains(t, page.Body, "Ja has demanat tots els suggeriments d&#39;avui.")
		require.Len(t, claude.Calls(), 2)

		page = owner.Post(t, caseURL+"/suggestion/"+mildew+"/dismiss", nil)
		require.Equal(t, "/health/"+caseID+"?saved=dismissed", page.Path)
		require.Contains(t, page.Body, "Descartats: Oïdi")
		require.NotContains(t, page.Body, "Rub a shoot: the powder wipes off.")
		require.Equal(t, http.StatusNotFound, owner.Post(t, caseURL+"/suggestion/"+mildew+"/dismiss", nil).Status)
	})
}
