package web_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	plannedInspection = app.WorkView{
		ID: uuid.MustParse("5c5c5c5c-0000-4000-8000-000000000010"), Trees: []app.NamedRef{pomegranateRef}, CaseID: openCase.ID, Kind: "inspection", On: "2027-03-01",
		Notes: "Are the tips still yellow?", Planned: true,
	}
	doneInspection = app.WorkView{
		ID: uuid.MustParse("5c5c5c5c-0000-4000-8000-000000000011"), Trees: []app.NamedRef{pomegranateRef}, CaseID: openCase.ID, Kind: "inspection", On: "2026-11-20",
	}
)

func withCaseWorks(o *envOptions) {
	withWorks(o)
	withHealth(o)
	o.works = append(o.works, doneInspection)
	o.planned = append(o.planned, plannedInspection)
}

func inspectionForm(caseID string) url.Values {
	return url.Values{"case": {caseID}, "back": {"case"}, "trees": {balconyPomegranate.ID.String()}, "kind": {"inspection"}, "on": {"2027-03-01"}}
}

func TestHandler_CaseWorks(t *testing.T) {
	t.Parallel()
	t.Run(`Given an open case with a planned inspection and one done,
	when its page is requested,
	then it lists only the works of the case and offers to plan and log one`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withCaseWorks).get(t, "/health/"+openCase.ID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `id="works"`)
		require.Contains(t, resp.Body, `href="/planned-works/new?case=`+openCase.ID.String()+`"`)
		require.Contains(t, resp.Body, `href="/works/new?case=`+openCase.ID.String()+`"`)
		require.Contains(t, resp.Body, `href="/planned-works/`+plannedInspection.ID.String()+`?back=case">Inspecció</a>`)
		require.Contains(t, resp.Body, `href="/works/`+doneInspection.ID.String()+`?back=case">Inspecció</a>`)
		require.NotContains(t, resp.Body, plannedPruning.ID.String())
		require.NotContains(t, resp.Body, doneTransplant.ID.String())
		require.Contains(t, resp.Body, "També s&#39;esborraran els treballs planificats del cas (1).")
		require.NotContains(t, resp.Body, `<a class="bk-treatment-chip" href="/health/`+openCase.ID.String()+`">`)
	})

	t.Run(`Given a planned inspection of a case,
	when the agenda is requested,
	then its card carries the chip to the case`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withCaseWorks).get(t, "/schedules", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `<a class="bk-treatment-chip" href="/health/`+openCase.ID.String()+`"><i class="bi bi-bandaid" aria-hidden="true"></i> Cas</a>`)
	})
}

func TestHandler_NewCaseWorkForm(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name             string
		path             string
		expectedStatus   int
		expectedLocation string
	}{
		{name: "an open case", path: "/planned-works/new?case=" + openCase.ID.String(), expectedStatus: http.StatusOK},
		{name: "an open case and a work done", path: "/works/new?case=" + openCase.ID.String(), expectedStatus: http.StatusOK},
		{
			name: "a closed case", path: "/planned-works/new?case=" + closedCase.ID.String(),
			expectedStatus: http.StatusSeeOther, expectedLocation: "/health/" + closedCase.ID.String(),
		},
		{name: "an unknown case", path: "/planned-works/new?case=" + uuid.NewString(), expectedStatus: http.StatusNotFound},
		{name: "a broken id", path: "/works/new?case=nope", expectedStatus: http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the form of a new work is requested,
		then it answers as expected`, func(t *testing.T) {
			t.Parallel()

			resp := newEnv(t, withCaseWorks).get(t, tt.path, true)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			require.Equal(t, tt.expectedLocation, resp.Header.Get("Location"))
			if tt.expectedStatus != http.StatusOK {
				return
			}
			require.Contains(t, resp.Body, `<input type="hidden" name="case" value="`+openCase.ID.String()+`">`)
			require.Contains(t, resp.Body, `<input type="hidden" name="back" value="case">`)
			require.Contains(t, resp.Body, `<option value="inspection" selected>Inspecció</option>`)
			require.Contains(t, resp.Body, `value="`+balconyPomegranate.ID.String()+`" checked>`)
			require.NotContains(t, resp.Body, `value="`+deadPine.ID.String()+`"`)
			require.Contains(t, resp.Body, `href="/health/`+openCase.ID.String()+`#works"`)
		})
	}
}

func TestHandler_CreateCaseWork(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name             string
		path             string
		cmdName          string
		expectedLocation string
	}{
		{name: "a planned inspection", path: "/planned-works/new", cmdName: app.PlanWorkCmdName, expectedLocation: "?saved=planned#works"},
		{name: "an inspection done", path: "/works/new", cmdName: app.LogWorkCmdName, expectedLocation: "?saved=work_logged#works"},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+` for a case,
		when the form is submitted,
		then it links the work to the case and goes back to the case`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, withCaseWorks)

			resp := e.post(t, tt.path, inspectionForm(openCase.ID.String()), true)

			require.Equal(t, http.StatusSeeOther, resp.StatusCode)
			require.Equal(t, "/health/"+openCase.ID.String()+tt.expectedLocation, resp.Header.Get("Location"))
			switch cmd := e.commandsOf(tt.cmdName)[0].(type) {
			case app.PlanWorkCmd:
				require.Equal(t, openCase.ID, cmd.CaseID)
				require.Equal(t, "inspection", cmd.Input.Kind)
			case app.LogWorkCmd:
				require.Equal(t, openCase.ID, cmd.CaseID)
			default:
				t.Fatalf("unexpected command %T", cmd)
			}
		})
	}

	errTests := []struct {
		name             string
		err              error
		expectedStatus   int
		expectedLocation string
		expectedMessage  string
	}{
		{name: "a tree outside the case", err: health.ErrTreeNotInCase, expectedStatus: http.StatusUnprocessableEntity, expectedMessage: `name="case" value="`},
		{name: "a case closed meanwhile", err: health.ErrCaseClosed, expectedStatus: http.StatusSeeOther, expectedLocation: "/health/" + openCase.ID.String()},
		{name: "a case of someone else", err: health.ErrCaseNotFound, expectedStatus: http.StatusNotFound},
	}
	for _, tt := range errTests {
		t.Run(`Given `+tt.name+`,
		when a planned inspection is submitted,
		then it answers as expected`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withCaseWorks(o)
				o.commandErrs[app.PlanWorkCmdName] = tt.err
			})

			resp := e.post(t, "/planned-works/new", inspectionForm(openCase.ID.String()), true)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			require.Equal(t, tt.expectedLocation, resp.Header.Get("Location"))
			require.Contains(t, resp.Body, tt.expectedMessage)
		})
	}

	t.Run(`Given a planned inspection of a case,
	when it is done from the case page,
	then it goes back to the works of the case`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withCaseWorks)

		resp := e.post(t, "/planned-works/"+plannedInspection.ID.String()+"/done", url.Values{"back": {"case"}}, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/health/"+openCase.ID.String()+"?saved=work_done#works", resp.Header.Get("Location"))
	})
}
