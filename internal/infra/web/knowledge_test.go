package web_test

import (
	"net/http"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	duaxoTwice = app.CourseView{
		Products: app.ProductDoses{{ID: duaxo.ID, Name: "Duaxo", Brand: "Compo", Type: "fungicide", Dose: "5 ml/L"}}, Method: "spray",
		Times: 2, EveryDays: 14, ApplicationID: sprayed.ID,
	}
	mildewKnowledge = app.KnowledgeView{
		ProblemID: powderyMildew.ID, Open: 1,
		Closed: []app.KnowledgeCase{{Case: closedCase, Courses: []app.CourseView{duaxoTwice}}},
		Treatments: []app.TreatmentView{{
			Course: duaxoTwice, Cases: 2, Trees: 3, Worked: 2,
			Results: []app.ResultCount{{Result: "cured", Count: 1}, {Result: "improved", Count: 1}, {Result: "lost", Count: 1}},
		}},
		Untreated: []app.ResultCount{{Result: "no_effect", Count: 1}},
		Species:   []app.SpeciesCount{{Name: "Magraner", Trees: 3}},
	}
)

func withKnowledge(o *envOptions) {
	withApplications(o)
	withHealth(o)
	o.knowledge = mildewKnowledge
}

func TestHandler_ProblemKnowledge(t *testing.T) {
	t.Parallel()
	t.Run(`Given closed cases of a problem,
	when its page is requested,
	then it shows the treatments with their results, the species and the closed cases`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withKnowledge)

		resp := e.get(t, "/problems/"+powderyMildew.ID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "Què n&#39;has après")
		require.Contains(t, resp.Body, "Ara en tens 1 casos oberts.")
		require.Contains(t, resp.Body, "Magraner (3)")
		require.Contains(t, resp.Body, "Polvorització · 5 ml/L · 2 cops, cada 14 dies</strong>")
		require.Contains(t, resp.Body, "2 de 3 arbres curats o millorats · 2 casos")
		require.Contains(t, resp.Body, `<span class="bk-result bk-result-lost">Perdut 1</span>`)
		require.Contains(t, resp.Body, `Sense tractament: <span class="bk-result bk-result-no_effect">Sense efecte 1</span>`)
		require.Contains(t, resp.Body, `href="/health/`+closedCase.ID.String()+`">Tancat el 01/07/2026</a>`)
		require.Contains(t, resp.Body, "Copper worked.")
		query, ok := e.queriesOf(app.ProblemKnowledgeQueryName)[0].(app.ProblemKnowledgeQuery)
		require.True(t, ok)
		require.Equal(t, powderyMildew.ID, query.ProblemID)
		require.Equal(t, e.user.ID, query.OwnerID)
	})

	t.Run(`Given a problem without closed cases,
	when its page is requested,
	then it says there is nothing learnt yet`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withHealth).get(t, "/problems/"+powderyMildew.ID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "Encara no has tancat cap cas d&#39;aquest problema.")
		require.NotContains(t, resp.Body, "casos oberts")
	})
}

func TestHandler_CaseReuse(t *testing.T) {
	t.Parallel()
	t.Run(`Given an open case of a catalogue problem with treatments that worked before,
	when its page is requested,
	then it offers to reuse them as a step`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withKnowledge).get(t, "/health/"+openCase.ID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "Què t&#39;ha funcionat abans")
		require.Contains(t, resp.Body, `href="/schedules/new?case=`+openCase.ID.String()+`&amp;from=`+sprayed.ID.String()+`&amp;times=2&amp;every=14"`)
		require.Contains(t, resp.Body, `href="/problems/`+powderyMildew.ID.String()+`#knowledge"`)
	})

	t.Run(`Given a closed case,
	when its page is requested,
	then it offers no reuse`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withKnowledge).get(t, "/health/"+closedCase.ID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.NotContains(t, resp.Body, "Reutilitza aquest tractament")
	})

	tests := []struct {
		name           string
		query          string
		expectedStatus int
		expected       []string
	}{
		{
			name: "a treatment applied twice, 14 days apart", query: "&from=" + sprayed.ID.String() + "&times=2&every=14", expectedStatus: http.StatusOK,
			expected: []string{
				"Copiat d&#39;un tractament anterior.", `<option value="custom" data-template="Personalitzada…" selected>`, `name="every" value="14"`,
				`<option value="day" selected>`, `id="ends-after" value="after" checked`, `name="count" value="2"`, `<option value="spray" selected>`,
			},
		},
		{
			name: "a treatment applied once", query: "&from=" + sprayed.ID.String() + "&times=1", expectedStatus: http.StatusOK,
			expected: []string{`<option value="once" data-template=`, "Copiat d&#39;un tractament anterior."},
		},
		{name: "an unknown application", query: "&from=" + uuid.NewString(), expectedStatus: http.StatusNotFound},
		{name: "a broken application id", query: "&from=nope", expectedStatus: http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when it is reused as a step of an open case,
		then the step form answers as expected`, func(t *testing.T) {
			t.Parallel()

			resp := newEnv(t, withKnowledge).get(t, "/schedules/new?case="+openCase.ID.String()+tt.query, true)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			for _, expected := range tt.expected {
				require.Contains(t, resp.Body, expected)
			}
			if tt.expectedStatus == http.StatusOK {
				require.Regexp(t, `value="`+duaxo.ID.String()+`"[^>]*selected`, resp.Body)
			}
		})
	}
}
