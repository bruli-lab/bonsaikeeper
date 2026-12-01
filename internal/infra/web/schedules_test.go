package web_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	overdueID  = uuid.MustParse("5c5c5c5c-0000-4000-8000-000000000001")
	todayID    = uuid.MustParse("5c5c5c5c-0000-4000-8000-000000000002")
	upcomingID = uuid.MustParse("5c5c5c5c-0000-4000-8000-000000000003")
	pausedID   = uuid.MustParse("5c5c5c5c-0000-4000-8000-000000000004")
)

func scheduleView(id uuid.UUID, product, dueOn string) app.ScheduleView {
	return app.ScheduleView{
		ID: id, ProductID: duaxo.ID, Product: product, Brand: "Compo", Type: "fungicide", Method: "spray", Dose: "5 ml/L",
		Species: []app.NamedRef{{ID: nejikan.ID, Name: nejikan.Name}},
		Trees:   []app.NamedRef{{ID: balconyPomegranate.ID, Name: balconyPomegranate.Name}},
		Unit:    "week", Every: 2, NextOn: dueOn, DueOn: dueOn,
	}
}

func dayFrom(t *testing.T, days int) string {
	t.Helper()
	today, err := time.Parse(time.DateOnly, todayIn(t, "Europe/Madrid"))
	require.NoError(t, err)
	return today.AddDate(0, 0, days).Format(time.DateOnly)
}

func agenda(t *testing.T) (overdue, today, upcoming, paused app.ScheduleView) {
	t.Helper()
	overdue = scheduleView(overdueID, "Duaxo", dayFrom(t, -3))
	overdue.NextOn, overdue.PostponedTo = dayFrom(t, -10), dayFrom(t, -3)
	today = scheduleView(todayID, "Sulfatodyo", dayFrom(t, 0))
	today.Unit, today.Every = "once", 0
	upcoming = scheduleView(upcomingID, "Bio-Rend", dayFrom(t, 20))
	upcoming.Unit, upcoming.Every = "month", 1
	paused = scheduleView(pausedID, "Aliette", dayFrom(t, 5))
	paused.Paused, paused.Unit, paused.Every = true, "year", 3
	return overdue, today, upcoming, paused
}

func withSchedules(t *testing.T) func(o *envOptions) {
	t.Helper()
	overdue, today, upcoming, paused := agenda(t)
	return func(o *envOptions) {
		withApplications(o)
		o.schedules = []app.ScheduleView{overdue, today, upcoming, paused}
	}
}

func schedulePath(id uuid.UUID, suffix string) string {
	return "/schedules/" + id.String() + suffix
}

func TestHandler_SchedulesPage(t *testing.T) {
	t.Parallel()
	t.Run(`Given overdue, today, upcoming and paused schedules,
	when the agenda is requested,
	then it groups them and offers the done and tomorrow buttons for the active ones`, func(t *testing.T) {
		t.Parallel()
		overdue, today, upcoming, paused := agenda(t)
		e := newEnv(t, withSchedules(t))

		resp := e.get(t, "/schedules?saved=done", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "S&#39;ha apuntat a l&#39;historial i s&#39;ha programat la propera.")
		require.Contains(t, resp.Body, `<a class="bk-tab active" href="/schedules" aria-current="page">`)
		require.Contains(t, resp.Body, `<a class="bk-nav-item active" href="/applications" aria-current="page">`)
		body := resp.Body
		positions := []int{
			strings.Index(body, `id="group-overdue">Endarrerides`), strings.Index(body, `id="group-today">Avui`),
			strings.Index(body, `id="group-upcoming">Properes`), strings.Index(body, `id="group-paused">En pausa`),
		}
		for i := range positions {
			require.Positive(t, positions[i])
			if i > 0 {
				require.Less(t, positions[i-1], positions[i])
			}
		}
		require.Contains(t, body, `class="bk-panel bk-application bk-schedule bk-schedule-overdue"`)
		require.Contains(t, body, "Cada 2 setmanes · <span class=\"bk-postponed\">ajornada</span>")
		require.Contains(t, body, "Una sola vegada")
		require.Contains(t, body, "Cada mes")
		require.Contains(t, body, "Cada 3 anys · en pausa")
		require.Contains(t, body, `<form method="post" action="`+schedulePath(overdue.ID, "/done")+`">`)
		require.Contains(t, body, `<input type="hidden" name="done_on" value="`+dayFrom(t, 0)+`">`)
		require.Contains(t, body, `<input type="hidden" name="to" value="`+dayFrom(t, 1)+`">`)
		require.Contains(t, body, `<input type="hidden" name="back" value="agenda">`)
		require.Equal(t, 1, strings.Count(body, `name="once" value="true"`))
		require.Contains(t, body, schedulePath(today.ID, "/done"))
		require.Contains(t, body, schedulePath(upcoming.ID, "/postpone"))
		require.NotContains(t, body, schedulePath(paused.ID, "/done"))
		query, ok := e.queriesOf(app.ListSchedulesQueryName)[0].(app.ListSchedulesQuery)
		require.True(t, ok)
		require.Equal(t, app.ListSchedulesQuery{OwnerID: e.user.ID, Locale: "ca"}, query)
	})

	t.Run(`Given no schedules,
	when the agenda is requested,
	then it explains that there are none`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withApplications).get(t, "/schedules", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "Encara no has programat cap aplicació.")
	})

	t.Run(`Given a failing query,
	when the agenda is requested,
	then it answers Internal Server Error`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) { o.queryErr = errTest })

		require.Equal(t, http.StatusInternalServerError, e.get(t, "/schedules", true).StatusCode)
	})
}

func validScheduleForm() url.Values {
	return url.Values{
		"product": {duaxo.ID.String()}, "method": {"spray"}, "dose": {"5 ml/L"}, "notes": {"Evening."}, "next_on": {"2026-12-12"},
		"unit": {"week"}, "every": {" 2 "}, "species": {nejikan.ID.String(), "nope"},
	}
}

func TestHandler_NewScheduleForm(t *testing.T) {
	t.Parallel()
	t.Run(`Given a product and a species in the address,
	when the form is requested,
	then it preselects them, starts today and repeats every month`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withSchedules(t))

		resp := e.get(t, "/schedules/new?product="+duaxo.ID.String()+"&species="+nejikan.ID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "<h1>Programa una aplicació</h1>")
		require.Contains(t, resp.Body, `value="`+duaxo.ID.String()+`" data-dose="5 ml/L" data-methods="spray" selected>`)
		require.Contains(t, resp.Body, `value="`+nejikan.ID.String()+`" checked>`)
		require.Contains(t, resp.Body, `name="next_on" value="`+dayFrom(t, 0)+`"`)
		require.Contains(t, resp.Body, `<option value="month" selected>Per mesos</option>`)
		require.Contains(t, resp.Body, `name="every" value="1"`)
		require.NotContains(t, resp.Body, "/delete")
	})
}

func TestHandler_CreateSchedule(t *testing.T) {
	t.Parallel()
	t.Run(`Given a valid form,
	when it is submitted,
	then it creates the schedule and goes to the agenda`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withSchedules(t))

		resp := e.post(t, "/schedules/new", validScheduleForm(), true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/schedules?saved=created", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.CreateScheduleCmdName)[0].(app.CreateScheduleCmd)
		require.True(t, ok)
		require.NotEqual(t, uuid.Nil, cmd.ID)
		require.Equal(t, e.user.ID, cmd.OwnerID)
		require.Equal(t, app.ScheduleInput{
			ProductID: duaxo.ID, Method: "spray", Dose: "5 ml/L", Notes: "Evening.", NextOn: "2026-12-12", Unit: "week", Every: 2,
		}, cmd.Input)
		require.Equal(t, []uuid.UUID{nejikan.ID}, cmd.SpeciesIDs)
		require.Empty(t, cmd.DoneOn)
	})

	tests := map[string]struct {
		err     error
		message string
	}{
		"an invalid repetition": {care.ErrInvalidRepeat, "Tria cada quantes setmanes, mesos o anys es repeteix (entre 1 i 99)."},
		"no date":               {care.ErrInvalidNextOn, "Posa una data vàlida. Per ajornar-la, no pot ser anterior a avui."},
		"no species":            {care.ErrInvalidSpecies, "Tria com a mínim una espècie."},
	}
	for name, tt := range tests {
		t.Run(`Given `+name+`,
		when the form is submitted,
		then it shows the form again with the error and the values`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withSchedules(t)(o)
				o.commandErrs[app.CreateScheduleCmdName] = tt.err
			})

			resp := e.post(t, "/schedules/new", validScheduleForm(), true)

			require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
			require.Contains(t, resp.Body, tt.message)
			require.Contains(t, resp.Body, `name="next_on" value="2026-12-12"`)
			require.Contains(t, resp.Body, `<option value="week" selected>Per setmanes</option>`)
			require.Contains(t, resp.Body, `name="every" value=" 2 "`)
		})
	}
}

func TestHandler_SchedulePage(t *testing.T) {
	t.Parallel()
	t.Run(`Given a schedule of a species without active trees,
	when its page is requested,
	then it shows the card, the actions and the form with its values`, func(t *testing.T) {
		t.Parallel()
		overdue, _, _, _ := agenda(t)
		overdue.Species = append(overdue.Species, app.NamedRef{ID: deadPine.SpeciesID, Name: deadPine.Species})
		e := newEnv(t, func(o *envOptions) {
			withApplications(o)
			o.schedules = []app.ScheduleView{overdue}
		})

		resp := e.get(t, schedulePath(overdue.ID, "?saved=postponed"), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "<h1>Aplicació programada</h1>")
		require.Contains(t, resp.Body, "S&#39;ha ajornat l&#39;aplicació.")
		require.Contains(t, resp.Body, `<input type="hidden" name="back" value="schedule">`)
		require.Contains(t, resp.Body, `name="done_on" value="`+dayFrom(t, 0)+`" max="`+dayFrom(t, 0)+`"`)
		require.Contains(t, resp.Body, `name="to" value="`+dayFrom(t, 1)+`" min="`+dayFrom(t, 0)+`"`)
		require.Contains(t, resp.Body, `action="`+schedulePath(overdue.ID, "/pause")+`"`)
		require.Contains(t, resp.Body, `name="next_on" value="`+overdue.DueOn+`"`)
		require.Contains(t, resp.Body, `<option value="week" selected>Per setmanes</option>`)
		require.Contains(t, resp.Body, `value="`+deadPine.SpeciesID.String()+`" checked>`)
		require.Contains(t, resp.Body, `action="`+schedulePath(overdue.ID, "/delete")+`"`)
	})

	t.Run(`Given an unknown schedule,
	when its page is requested,
	then it answers Not Found`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withSchedules(t))

		require.Equal(t, http.StatusNotFound, e.get(t, schedulePath(uuid.New(), ""), true).StatusCode)
		require.Equal(t, http.StatusNotFound, e.get(t, "/schedules/nope", true).StatusCode)
	})
}

func TestHandler_UpdateSchedule(t *testing.T) {
	t.Parallel()
	overdue, _, _, _ := agenda(t)
	t.Run(`Given a valid form,
	when it is submitted,
	then it updates the schedule and shows it again`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withSchedules(t))

		resp := e.post(t, schedulePath(overdue.ID, ""), validScheduleForm(), true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, schedulePath(overdue.ID, "?saved=updated"), resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.UpdateScheduleCmdName)[0].(app.UpdateScheduleCmd)
		require.True(t, ok)
		require.Equal(t, overdue.ID, cmd.ID)
		require.Equal(t, "2026-12-12", cmd.Input.NextOn)
		require.Equal(t, []uuid.UUID{nejikan.ID}, cmd.SpeciesIDs)
	})

	t.Run(`Given an invalid repetition,
	when the form is submitted,
	then it shows the error`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withSchedules(t)(o)
			o.commandErrs[app.UpdateScheduleCmdName] = care.ErrInvalidRepeat
		})

		resp := e.post(t, schedulePath(overdue.ID, ""), validScheduleForm(), true)

		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		require.Contains(t, resp.Body, "Tria cada quantes setmanes")
	})
}

func TestHandler_ScheduleActions(t *testing.T) {
	t.Parallel()
	overdue, _, _, _ := agenda(t)
	tests := []struct {
		name             string
		path             string
		form             url.Values
		command          string
		err              error
		expectedStatus   int
		expectedLocation string
		expectedCommand  any
	}{
		{
			name: "a schedule done from the agenda", path: schedulePath(overdue.ID, "/done"), form: url.Values{"done_on": {"2026-12-01"}, "back": {"agenda"}},
			command: app.DoScheduleCmdName, expectedStatus: http.StatusSeeOther, expectedLocation: "/schedules?saved=done",
			expectedCommand: app.DoScheduleCmd{ID: overdue.ID, DoneOn: "2026-12-01"},
		},
		{
			name: "a one-off schedule done from a tree", path: schedulePath(overdue.ID, "/done"),
			form:    url.Values{"done_on": {"2026-12-01"}, "once": {"true"}, "back": {"tree:" + balconyPomegranate.ID.String()}},
			command: app.DoScheduleCmdName, expectedStatus: http.StatusSeeOther, expectedLocation: "/schedules?saved=finished",
			expectedCommand: app.DoScheduleCmd{ID: overdue.ID, DoneOn: "2026-12-01"},
		},
		{
			name: "a schedule postponed from a tree", path: schedulePath(overdue.ID, "/postpone"),
			form:    url.Values{"to": {"2026-12-02"}, "back": {"tree:" + balconyPomegranate.ID.String()}},
			command: app.PostponeScheduleCmdName, expectedStatus: http.StatusSeeOther, expectedLocation: treePath("?saved=postponed"),
			expectedCommand: app.PostponeScheduleCmd{ID: overdue.ID, To: "2026-12-02"},
		},
		{
			name: "a schedule postponed with the back address of a tree out of the schedule", path: schedulePath(overdue.ID, "/postpone"),
			form:    url.Values{"to": {"2026-12-02"}, "back": {"tree:" + uuid.NewString()}},
			command: app.PostponeScheduleCmdName, expectedStatus: http.StatusSeeOther, expectedLocation: "/schedules?saved=postponed",
			expectedCommand: app.PostponeScheduleCmd{ID: overdue.ID, To: "2026-12-02"},
		},
		{
			name: "a schedule paused", path: schedulePath(overdue.ID, "/pause"), form: url.Values{"back": {"schedule"}},
			command: app.PauseScheduleCmdName, expectedStatus: http.StatusSeeOther, expectedLocation: schedulePath(overdue.ID, "?saved=paused"),
			expectedCommand: app.PauseScheduleCmd{ID: overdue.ID, Paused: true},
		},
		{
			name: "a schedule resumed", path: schedulePath(overdue.ID, "/resume"), form: url.Values{},
			command: app.PauseScheduleCmdName, expectedStatus: http.StatusSeeOther, expectedLocation: "/schedules?saved=resumed",
			expectedCommand: app.PauseScheduleCmd{ID: overdue.ID},
		},
		{
			name: "a schedule deleted", path: schedulePath(overdue.ID, "/delete"), form: url.Values{"back": {"schedule"}},
			command: app.DeleteScheduleCmdName, expectedStatus: http.StatusSeeOther, expectedLocation: "/schedules?saved=deleted",
			expectedCommand: app.DeleteScheduleCmd{ID: overdue.ID},
		},
		{
			name: "a schedule whose species have no active trees", path: schedulePath(overdue.ID, "/done"), form: url.Values{"done_on": {"2026-12-01"}},
			command: app.DoScheduleCmdName, err: care.ErrNoTrees, expectedStatus: http.StatusUnprocessableEntity,
		},
		{
			name: "a date before today", path: schedulePath(overdue.ID, "/postpone"), form: url.Values{"to": {"2020-01-01"}},
			command: app.PostponeScheduleCmdName, err: care.ErrInvalidNextOn, expectedStatus: http.StatusUnprocessableEntity,
		},
		{name: "an unknown schedule", path: schedulePath(uuid.New(), "/done"), form: url.Values{}, command: app.DoScheduleCmdName, expectedStatus: http.StatusNotFound},
		{
			name: "a failing command", path: schedulePath(overdue.ID, "/delete"), form: url.Values{},
			command: app.DeleteScheduleCmdName, err: errTest, expectedStatus: http.StatusInternalServerError,
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the action is posted,
		then it answers the expected result`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withSchedules(t)(o)
				o.commandErrs[tt.command] = tt.err
			})

			resp := e.post(t, tt.path, tt.form, true)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			require.Equal(t, tt.expectedLocation, resp.Header.Get("Location"))
			if tt.expectedCommand == nil {
				return
			}
			switch cmd := e.commandsOf(tt.command)[0].(type) {
			case app.DoScheduleCmd:
				require.NotEqual(t, uuid.Nil, cmd.ApplicationID)
				require.Equal(t, e.user.ID, cmd.OwnerID)
				cmd.ApplicationID, cmd.OwnerID, cmd.At = uuid.Nil, uuid.Nil, time.Time{}
				require.Equal(t, tt.expectedCommand, cmd)
			case app.PostponeScheduleCmd:
				cmd.OwnerID, cmd.At = uuid.Nil, time.Time{}
				require.Equal(t, tt.expectedCommand, cmd)
			case app.PauseScheduleCmd:
				cmd.OwnerID, cmd.At = uuid.Nil, time.Time{}
				require.Equal(t, tt.expectedCommand, cmd)
			case app.DeleteScheduleCmd:
				require.Equal(t, e.user.ID, cmd.OwnerID)
				cmd.OwnerID = uuid.Nil
				require.Equal(t, tt.expectedCommand, cmd)
			}
		})
	}
}

func TestHandler_LogRepeatingApplication(t *testing.T) {
	t.Parallel()
	t.Run(`Given an application that repeats every month,
	when the form is submitted,
	then it logs the application, schedules the next one and goes to the agenda`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withSchedules(t))
		form := validApplicationForm()
		form.Set("unit", "month")
		form.Set("every", "1")

		resp := e.post(t, "/applications/new", form, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/schedules?saved=repeats", resp.Header.Get("Location"))
		logged, ok := e.commandsOf(app.LogApplicationCmdName)[0].(app.LogApplicationCmd)
		require.True(t, ok)
		cmd, ok := e.commandsOf(app.CreateScheduleCmdName)[0].(app.CreateScheduleCmd)
		require.True(t, ok)
		require.Equal(t, app.ScheduleInput{
			ProductID: duaxo.ID, Method: "spray", Dose: "5 ml/L", Notes: "Evening.", NextOn: "2026-11-29", Unit: "month", Every: 1,
		}, cmd.Input)
		require.Equal(t, "2026-11-29", cmd.DoneOn)
		require.Equal(t, logged.SpeciesIDs, cmd.SpeciesIDs)
		require.Equal(t, logged.At, cmd.At)
	})

	t.Run(`Given an invalid repetition,
	when the form is submitted,
	then it logs nothing and shows the error`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withSchedules(t))
		form := validApplicationForm()
		form.Set("unit", "week")
		form.Set("every", "0")

		resp := e.post(t, "/applications/new", form, true)

		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		require.Contains(t, resp.Body, "Tria cada quantes setmanes")
		require.Empty(t, e.commandsOf(app.LogApplicationCmdName))
	})

	t.Run(`Given an application that does not repeat,
	when the form is submitted,
	then it only logs the application`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withSchedules(t))
		form := validApplicationForm()
		form.Set("unit", "once")

		resp := e.post(t, "/applications/new", form, true)

		require.Equal(t, "/applications?saved=logged", resp.Header.Get("Location"))
		require.Empty(t, e.commandsOf(app.CreateScheduleCmdName))
	})
}

func TestHandler_SchedulesElsewhere(t *testing.T) {
	t.Parallel()
	t.Run(`Given due schedules,
	when the home page is requested,
	then it shows how many are due and links to the agenda`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withSchedules(t)).get(t, "/", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `<a class="alert alert-warning bk-due" href="/schedules">`)
		require.Contains(t, resp.Body, "Aplicacions pendents per avui: 2")
	})

	t.Run(`Given an active tree with schedules of its species,
	when its page is requested,
	then it shows the active ones with buttons that come back to the tree`, func(t *testing.T) {
		t.Parallel()
		_, today, _, paused := agenda(t)
		e := newEnv(t, withSchedules(t))

		resp := e.get(t, treePath(""), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "Properes aplicacions")
		require.Equal(t, 3, strings.Count(resp.Body, `bk-panel bk-application bk-schedule`))
		require.Contains(t, resp.Body, schedulePath(today.ID, "/done"))
		require.NotContains(t, resp.Body, schedulePath(paused.ID, ""))
		require.Contains(t, resp.Body, `<input type="hidden" name="back" value="tree:`+balconyPomegranate.ID.String()+`">`)
		require.Contains(t, resp.Body, `href="/schedules/new?species=`+nejikan.ID.String()+`"`)
		query, ok := e.queriesOf(app.ListSchedulesQueryName)[0].(app.ListSchedulesQuery)
		require.True(t, ok)
		require.Equal(t, app.ListSchedulesQuery{OwnerID: e.user.ID, Locale: "ca", SpeciesID: nejikan.ID}, query)
	})

	t.Run(`Given a dead tree,
	when its page is requested,
	then it shows no schedules`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withSchedules(t))

		resp := e.get(t, "/trees/"+deadPine.ID.String(), true)

		require.NotContains(t, resp.Body, "Properes aplicacions")
		require.Empty(t, e.queriesOf(app.ListSchedulesQueryName))
	})

	t.Run(`Given a product,
	when its page is requested,
	then it links to schedule an application of it`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withSchedules(t)).get(t, "/products/"+duaxo.ID.String(), true)

		require.Contains(t, resp.Body, `href="/schedules/new?product=`+duaxo.ID.String()+`"`)
	})
}
