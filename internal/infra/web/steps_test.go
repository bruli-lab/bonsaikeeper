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

var stepID = uuid.MustParse("5c5c5c5c-0000-4000-8000-000000000009")

func withTreatment(t *testing.T) func(o *envOptions) {
	t.Helper()
	return func(o *envOptions) {
		withSchedules(t)(o)
		withHealth(o)
		step := scheduleView(stepID, "Sofre", dayFrom(t, 2))
		step.CaseID = openCase.ID
		applied := sprayed
		applied.ID, applied.CaseID = uuid.New(), openCase.ID
		o.schedules = append(o.schedules, step)
		o.applications = append(o.applications, applied)
	}
}

func stepForm(caseID string) url.Values {
	return url.Values{
		"case": {caseID}, "trees": {balconyPomegranate.ID.String()}, "product": {duaxo.ID.String()}, "dose": {"5 ml/L"},
		"method": {"spray"}, "next_on": {"2026-12-12"}, "repeat": {"weekly"},
	}
}

func TestHandler_CaseTreatment(t *testing.T) {
	t.Parallel()
	t.Run(`Given an open case with a step and an application done,
	when its page is requested,
	then it lists only the treatment of the case and offers to add a step`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withTreatment(t)).get(t, "/health/"+openCase.ID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `href="/schedules/new?case=`+openCase.ID.String()+`"`)
		require.Contains(t, resp.Body, `href="/schedules/`+stepID.String()+`">Sofre <span`)
		require.Contains(t, resp.Body, `<input type="hidden" name="back" value="case">`)
		require.NotContains(t, resp.Body, schedulePath(overdueID, ""))
		require.Contains(t, resp.Body, "Aplicacions fetes <span class=\"bk-count\">1</span>")
		require.NotContains(t, resp.Body, "bk-treatment-chip")
		require.Contains(t, resp.Body, "En tancar-lo s&#39;esborraran els passos pendents (1).")
	})

	t.Run(`Given a treatment step,
	when the agenda is requested,
	then its card carries the chip to the case`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withTreatment(t)).get(t, "/schedules", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `<a class="bk-treatment-chip" href="/health/`+openCase.ID.String()+`">`)
	})

	t.Run(`Given an application done for a case,
	when the history is requested,
	then its card carries the chip to the case`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withTreatment(t)).get(t, "/applications", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `<a class="bk-treatment-chip" href="/health/`+openCase.ID.String()+`">`)
	})

	t.Run(`Given a planned step and an application of a case in the calendar,
	when the calendar is requested,
	then both entries are marked as treatment`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withTreatment(t)(o)
			o.calendar = []app.CalendarEntry{
				{On: dayFrom(t, 0), Planned: true, ScheduleID: stepID, CaseID: openCase.ID, Products: app.ProductDoses{{Name: "Sofre"}}},
				{On: dayFrom(t, 0), ScheduleID: todayID, Products: app.ProductDoses{{Name: "Sulfatodyo"}}},
			}
		})

		resp := e.get(t, "/schedules/calendar", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `bk-calendar-planned bk-calendar-treatment" href="/schedules/`+stepID.String()+`"`)
		require.Contains(t, resp.Body, `<span class="visually-hidden">Tractament: </span>Sofre</a>`)
		require.NotContains(t, resp.Body, `bk-calendar-treatment" href="/applications/`)
	})
}

func TestHandler_NewStepForm(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name             string
		caseID           string
		expectedStatus   int
		expectedLocation string
	}{
		{name: "an open case", caseID: openCase.ID.String(), expectedStatus: http.StatusOK},
		{name: "a closed case", caseID: closedCase.ID.String(), expectedStatus: http.StatusSeeOther, expectedLocation: "/health/" + closedCase.ID.String()},
		{name: "an unknown case", caseID: uuid.NewString(), expectedStatus: http.StatusNotFound},
		{name: "a broken id", caseID: "nope", expectedStatus: http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the form of a new step is requested,
		then it answers as expected`, func(t *testing.T) {
			t.Parallel()

			resp := newEnv(t, withTreatment(t)).get(t, "/schedules/new?case="+tt.caseID, true)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			require.Equal(t, tt.expectedLocation, resp.Header.Get("Location"))
			if tt.expectedStatus != http.StatusOK {
				return
			}
			require.Contains(t, resp.Body, "<h1>Nou pas de tractament</h1>")
			require.Contains(t, resp.Body, `<input type="hidden" name="case" value="`+openCase.ID.String()+`">`)
			require.Contains(t, resp.Body, `name="trees" id="tree-`+balconyPomegranate.ID.String()+`" value="`+balconyPomegranate.ID.String()+`" checked`)
			require.NotContains(t, resp.Body, `name="species"`)
			require.Contains(t, resp.Body, `href="/health/`+openCase.ID.String()+`#treatment"`)
			require.Contains(t, resp.Body, `<option value="weekly" data-template=`)
		})
	}
}

func TestHandler_CreateStep(t *testing.T) {
	t.Parallel()
	t.Run(`Given a valid step form,
	when it is submitted,
	then it creates the step for the case and goes back to the case`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withTreatment(t))

		resp := e.post(t, "/schedules/new", stepForm(openCase.ID.String()), true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/health/"+openCase.ID.String()+"?saved=step#treatment", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.CreateScheduleCmdName)[0].(app.CreateScheduleCmd)
		require.True(t, ok)
		require.Equal(t, openCase.ID, cmd.CaseID)
		require.Equal(t, []uuid.UUID{balconyPomegranate.ID}, cmd.TreeIDs)
		require.Empty(t, cmd.SpeciesIDs)
	})

	tests := []struct {
		name             string
		err              error
		expectedStatus   int
		expectedLocation string
		expectedMessage  string
	}{
		{name: "a tree outside the case", err: health.ErrTreeNotInCase, expectedStatus: http.StatusUnprocessableEntity, expectedMessage: "bk-species-check"},
		{name: "a case closed meanwhile", err: health.ErrCaseClosed, expectedStatus: http.StatusSeeOther, expectedLocation: "/health/" + openCase.ID.String()},
		{name: "a case of someone else", err: health.ErrCaseNotFound, expectedStatus: http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the step form is submitted,
		then it answers as expected`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withTreatment(t)(o)
				o.commandErrs[app.CreateScheduleCmdName] = tt.err
			})

			resp := e.post(t, "/schedules/new", stepForm(openCase.ID.String()), true)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			require.Equal(t, tt.expectedLocation, resp.Header.Get("Location"))
			require.Contains(t, resp.Body, tt.expectedMessage)
		})
	}
}

func TestHandler_StepActions(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name             string
		path             string
		form             url.Values
		expectedLocation string
	}{
		{
			name: "done from the case page", path: "/done", form: url.Values{"back": {"case"}, "done_on": {"2026-12-01"}},
			expectedLocation: "/health/" + openCase.ID.String() + "?saved=done#treatment",
		},
		{
			name: "postponed from the case page", path: "/postpone", form: url.Values{"back": {"case"}, "to": {"2026-12-20"}},
			expectedLocation: "/health/" + openCase.ID.String() + "?saved=postponed#treatment",
		},
		{name: "deleted", path: "/delete", form: url.Values{}, expectedLocation: "/health/" + openCase.ID.String() + "?saved=step_deleted#treatment"},
	}
	for _, tt := range tests {
		t.Run(`Given a treatment step `+tt.name+`,
		when the action is sent,
		then it goes back to the case`, func(t *testing.T) {
			t.Parallel()

			resp := newEnv(t, withTreatment(t)).post(t, schedulePath(stepID, tt.path), tt.form, true)

			require.Equal(t, http.StatusSeeOther, resp.StatusCode)
			require.Equal(t, tt.expectedLocation, resp.Header.Get("Location"))
		})
	}

	t.Run(`Given a step page,
	when it is requested,
	then it edits the trees of the case and points to the case`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withTreatment(t)).get(t, schedulePath(stepID, ""), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `name="trees" id="tree-`+balconyPomegranate.ID.String()+`" value="`+balconyPomegranate.ID.String()+`" checked`)
		require.NotContains(t, resp.Body, `name="case"`)
		require.Contains(t, resp.Body, "Pas del tractament de")
	})

	t.Run(`Given a step page,
	when it is saved,
	then the update carries the chosen trees`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withTreatment(t))
		form := stepForm("ignored")

		resp := e.post(t, schedulePath(stepID, ""), form, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		cmd, ok := e.commandsOf(app.UpdateScheduleCmdName)[0].(app.UpdateScheduleCmd)
		require.True(t, ok)
		require.Equal(t, []uuid.UUID{balconyPomegranate.ID}, cmd.TreeIDs)
	})
}
