package web_test

import (
	"net/http"
	"net/url"
	"strconv"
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
		ID: id, Products: app.ProductDoses{{ID: duaxo.ID, Name: product, Brand: "Compo", Type: "fungicide", Dose: "5 ml/L"}}, Method: "spray",
		Species: []app.NamedRef{{ID: nejikan.ID, Name: nejikan.Name}},
		Trees:   []app.NamedRef{{ID: balconyPomegranate.ID, Name: balconyPomegranate.Name}},
		TreeGroups: []app.TreeGroup{{
			Species: app.NamedRef{ID: nejikan.ID, Name: nejikan.Name},
			Trees:   []app.NamedRef{{ID: balconyPomegranate.ID, Name: balconyPomegranate.Name}},
		}},
		Unit: "week", Every: 2, Weekdays: []int{int(weekdayOn(dueOn))}, StartOn: dueOn, NextOn: dueOn, DueOn: dueOn,
	}
}

func weekdayOn(date string) time.Weekday {
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return time.Sunday
	}
	return d.Weekday()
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
	today.Unit, today.Every, today.Weekdays = "once", 0, nil
	upcoming = scheduleView(upcomingID, "Bio-Rend", dayFrom(t, 20))
	upcoming.Unit, upcoming.Every, upcoming.Weekdays, upcoming.MonthBy = "month", 1, nil, "day"
	paused = scheduleView(pausedID, "Aliette", dayFrom(t, 5))
	paused.Paused, paused.Unit, paused.Every, paused.Weekdays = true, "year", 3, nil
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
		require.Contains(t, resp.Body, `<a class="bk-tab bk-tab-agenda active" href="/schedules" aria-current="page">`)
		require.Contains(t, resp.Body, `<strong>Agenda: el que tens previst</strong>`)
		require.Contains(t, resp.Body, `<a class="bk-nav-item active" href="/applications" aria-current="page">`)
		body := resp.Body
		positions := []int{
			strings.Index(body, `id="applications-group-overdue">Endarrerides`), strings.Index(body, `id="applications-group-today">Avui`),
			strings.Index(body, `id="applications-group-upcoming">Properes`), strings.Index(body, `id="applications-group-paused">En pausa`),
		}
		for i := range positions {
			require.Positive(t, positions[i])
			if i > 0 {
				require.Less(t, positions[i-1], positions[i])
			}
		}
		require.Contains(t, body, `class="bk-panel bk-application bk-schedule bk-schedule-overdue"`)
		require.Contains(t, body, "Cada 2 setmanes, "+weekdayNames[weekdayOn(overdue.DueOn)]+" · <span class=\"bk-postponed\">ajornada</span>")
		require.Contains(t, body, "Una sola vegada")
		require.Contains(t, body, "Cada mes, el dia "+strconv.Itoa(dayOfMonth(t, upcoming.StartOn)))
		require.Contains(t, body, "Cada 3 anys, el ")
		require.Contains(t, body, " · en pausa")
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
		"repeat": {"custom"}, "unit": {"week"}, "every": {" 2 "}, "weekdays": {"4", "1"}, "ends": {"after"}, "count": {"6"},
		"species": {nejikan.ID.String(), "nope"},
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
		require.Contains(t, resp.Body, `<option value="monthly_day" data-template="Cada mes, el dia %d" selected>Cada mes, el dia `+
			strconv.Itoa(dayOfMonth(t, dayFrom(t, 0)))+`</option>`)
		require.Contains(t, resp.Body, `data-repeat-custom hidden`)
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
			Products: []app.ProductDoseInput{{ProductID: duaxo.ID, Dose: "5 ml/L"}}, Method: "spray", Notes: "Evening.", NextOn: "2026-12-12",
			Repeat: app.RepeatInput{Unit: "week", Every: 2, Weekdays: []int{4, 1}, Count: 6},
		}, cmd.Input)
		require.Equal(t, []uuid.UUID{nejikan.ID}, cmd.SpeciesIDs)
		require.Empty(t, cmd.DoneOn)
	})

	tests := map[string]struct {
		err     error
		message string
	}{
		"an invalid repetition": {care.ErrInvalidRepeat, "Revisa la repetició: cada quant es repeteix (entre 1 i 99) i que encaixi amb la data."},
		"an invalid end":        {care.ErrInvalidRepeatEnd, "Revisa quan acaba la repetició"},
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
			require.Contains(t, resp.Body, `<option value="custom" data-template="Personalitzada…" selected>`)
			require.Contains(t, resp.Body, `<option value="week" selected>setmanes</option>`)
			require.Contains(t, resp.Body, `name="every" value=" 2 "`)
			require.Contains(t, resp.Body, `id="weekday-4" name="weekdays" value="4" checked`)
			require.Contains(t, resp.Body, `id="ends-after" value="after" checked`)
			require.Contains(t, resp.Body, `name="count" value="6"`)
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
		require.Contains(t, resp.Body, `<input type="hidden" name="trees_listed" value="true">`)
		for _, tr := range overdue.Trees {
			require.Contains(t, resp.Body, `id="done-tree-`+tr.ID.String()+`" value="`+tr.ID.String()+`" checked>`)
		}
		require.Contains(t, resp.Body, `name="next_on" value="`+overdue.DueOn+`"`)
		require.Contains(t, resp.Body, `<option value="biweekly" data-template="Cada 2 setmanes, el %s" selected>Cada 2 setmanes, el `+
			weekdayNames[weekdayOn(overdue.DueOn)]+`</option>`)
		require.Contains(t, resp.Body, `value="`+deadPine.SpeciesID.String()+`" checked>`)
		require.Contains(t, resp.Body, `action="`+schedulePath(overdue.ID, "/delete")+`"`)
	})

	t.Run(`Given a schedule in a season,
	when its page is requested,
	then the form keeps the custom repetition with the end of the season`, func(t *testing.T) {
		t.Parallel()
		overdue, _, _, _ := agenda(t)
		overdue.Every, overdue.Weekdays, overdue.SeasonEnd = 4, nil, "2027-06-19"
		e := newEnv(t, func(o *envOptions) {
			withApplications(o)
			o.schedules = []app.ScheduleView{overdue}
		})

		resp := e.get(t, schedulePath(overdue.ID, ""), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `<option value="custom" data-template="Personalitzada…" selected>`)
		require.Contains(t, resp.Body, `id="ends-season" value="season" checked`)
		require.Contains(t, resp.Body, `name="season_end" value="2027-06-19"`)
		require.Contains(t, resp.Body, "Cada any, fins al")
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
		require.Contains(t, resp.Body, "Revisa la repetició")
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
			name: "a schedule done for some of its trees", path: schedulePath(overdue.ID, "/done"),
			form: url.Values{
				"done_on": {"2026-12-01"}, "back": {"agenda"}, "trees_listed": {"true"},
				"trees": {balconyPomegranate.ID.String(), "not-an-id"},
			},
			command: app.DoScheduleCmdName, expectedStatus: http.StatusSeeOther, expectedLocation: "/schedules?saved=done",
			expectedCommand: app.DoScheduleCmd{ID: overdue.ID, DoneOn: "2026-12-01", TreeIDs: []uuid.UUID{balconyPomegranate.ID}},
		},
		{
			name: "a schedule postponed from a tree", path: schedulePath(overdue.ID, "/postpone"),
			form:    url.Values{"to": {"2026-12-02"}, "back": {"tree:" + balconyPomegranate.ID.String()}},
			command: app.PostponeScheduleCmdName, expectedStatus: http.StatusSeeOther, expectedLocation: treePath("?saved=postponed"),
			expectedCommand: app.PostponeScheduleCmd{ID: overdue.ID, To: "2026-12-02"},
		},
		{
			name: "a schedule postponed from the home page", path: schedulePath(overdue.ID, "/postpone"), form: url.Values{"to": {"2026-12-02"}, "back": {"home"}},
			command: app.PostponeScheduleCmdName, expectedStatus: http.StatusSeeOther, expectedLocation: "/?saved=postponed",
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
		form.Set("repeat", "monthly_day")

		resp := e.post(t, "/applications/new", form, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/schedules?saved=repeats", resp.Header.Get("Location"))
		logged, ok := e.commandsOf(app.LogApplicationCmdName)[0].(app.LogApplicationCmd)
		require.True(t, ok)
		cmd, ok := e.commandsOf(app.CreateScheduleCmdName)[0].(app.CreateScheduleCmd)
		require.True(t, ok)
		require.Equal(t, app.ScheduleInput{
			Products: formProducts, Method: "spray", Notes: "Evening.", NextOn: "2026-11-29",
			Repeat: app.RepeatInput{Unit: "month", Every: 1, MonthBy: "day"},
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
		form.Set("repeat", "custom")
		form.Set("unit", "week")
		form.Set("every", "0")

		resp := e.post(t, "/applications/new", form, true)

		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		require.Contains(t, resp.Body, "Revisa la repetició")
		require.Empty(t, e.commandsOf(app.LogApplicationCmdName))
	})

	t.Run(`Given an application that does not repeat,
	when the form is submitted,
	then it only logs the application`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withSchedules(t))
		form := validApplicationForm()
		form.Set("repeat", "once")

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
		require.Contains(t, resp.Body, "Properes feines")
		require.Equal(t, 3, strings.Count(resp.Body, `bk-panel bk-application bk-schedule`))
		require.Contains(t, resp.Body, schedulePath(today.ID, "/done"))
		require.NotContains(t, resp.Body, schedulePath(paused.ID, ""))
		require.Contains(t, resp.Body, `<input type="hidden" name="back" value="tree:`+balconyPomegranate.ID.String()+`">`)
		require.Contains(t, resp.Body, `href="/schedules/new?species=`+nejikan.ID.String()+`"`)
		query, ok := e.queriesOf(app.ListSchedulesQueryName)[0].(app.ListSchedulesQuery)
		require.True(t, ok)
		require.Equal(t, app.ListSchedulesQuery{OwnerID: e.user.ID, Locale: "ca", SpeciesID: nejikan.ID, TreeID: balconyPomegranate.ID}, query)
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

var weekdayNames = map[time.Weekday]string{
	time.Sunday: "diumenge", time.Monday: "dilluns", time.Tuesday: "dimarts", time.Wednesday: "dimecres",
	time.Thursday: "dijous", time.Friday: "divendres", time.Saturday: "dissabte",
}

func dayOfMonth(t *testing.T, date string) int {
	t.Helper()
	d, err := time.Parse(time.DateOnly, date)
	require.NoError(t, err)
	return d.Day()
}

func TestHandler_ScheduleRepeatLabels(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		edit     func(v *app.ScheduleView)
		expected string
	}{
		"several weekdays until a date": {
			edit: func(v *app.ScheduleView) {
				v.Every, v.Weekdays, v.StartOn, v.EndsOn = 1, []int{1, 4}, "2026-12-07", "2027-03-31"
			},
			expected: "Cada setmana, dilluns, dijous, fins al 31/03/2027",
		},
		"the first saturday of every month, six times": {
			edit: func(v *app.ScheduleView) {
				v.Unit, v.Every, v.Weekdays, v.MonthBy, v.StartOn, v.Count = "month", 1, nil, "weekday", "2026-12-05", 6
			},
			expected: "Cada mes, el primer dissabte, 6 vegades",
		},
		"the last saturday every two months": {
			edit: func(v *app.ScheduleView) {
				v.Unit, v.Every, v.Weekdays, v.MonthBy, v.StartOn = "month", 2, nil, "last_weekday", "2026-12-26"
			},
			expected: "Cada 2 mesos, l&#39;últim dissabte",
		},
		"every ten days": {
			edit:     func(v *app.ScheduleView) { v.Unit, v.Every, v.Weekdays = "day", 10, nil },
			expected: "Cada 10 dies",
		},
		"every year": {
			edit:     func(v *app.ScheduleView) { v.Unit, v.Every, v.Weekdays, v.StartOn = "year", 1, nil, "2026-04-01" },
			expected: "Cada any, el 1 d&#39;abril",
		},
		"every four weeks in a season": {
			edit: func(v *app.ScheduleView) {
				v.Every, v.Weekdays, v.StartOn, v.SeasonEnd = 4, nil, "2027-04-24", "2027-06-19"
			},
			expected: "Cada 4 setmanes, cada any del 24 d&#39;abril al 19 de juny",
		},
	}
	for name, tt := range tests {
		t.Run(`Given a schedule repeating `+name+`,
		when the agenda is requested,
		then its card describes the repetition`, func(t *testing.T) {
			t.Parallel()
			v := scheduleView(upcomingID, "Bio-Rend", dayFrom(t, 20))
			tt.edit(&v)
			e := newEnv(t, func(o *envOptions) {
				withApplications(o)
				o.schedules = []app.ScheduleView{v}
			})

			resp := e.get(t, "/schedules", true)

			require.Equal(t, http.StatusOK, resp.StatusCode)
			require.Contains(t, resp.Body, tt.expected)
		})
	}
}

func TestHandler_ScheduleNotes(t *testing.T) {
	t.Parallel()
	t.Run(`Given a schedule with notes,
	when the agenda is requested,
	then its card shows the notes`, func(t *testing.T) {
		t.Parallel()
		v := scheduleView(upcomingID, "Re-cobre", dayFrom(t, 20))
		v.Notes = "Palmatum: only if the buds are closed."
		e := newEnv(t, func(o *envOptions) {
			withApplications(o)
			o.schedules = []app.ScheduleView{v}
		})

		resp := e.get(t, "/schedules", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `<p class="bk-multiline bk-application-notes">Palmatum: only if the buds are closed.</p>`)
	})
}

func TestHandler_ScheduleRepeatPresets(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		preset   string
		date     string
		expected app.RepeatInput
	}{
		"weekly":                        {"weekly", "2026-12-05", app.RepeatInput{Unit: "week", Every: 1, Weekdays: []int{6}}},
		"fortnightly":                   {"biweekly", "2026-12-07", app.RepeatInput{Unit: "week", Every: 2, Weekdays: []int{1}}},
		"monthly by day":                {"monthly_day", "2026-12-05", app.RepeatInput{Unit: "month", Every: 1, MonthBy: "day"}},
		"monthly by nth":                {"monthly_weekday", "2026-12-05", app.RepeatInput{Unit: "month", Every: 1, MonthBy: "weekday"}},
		"monthly last":                  {"monthly_last", "2026-12-26", app.RepeatInput{Unit: "month", Every: 1, MonthBy: "last_weekday"}},
		"yearly":                        {"yearly", "2026-12-05", app.RepeatInput{Unit: "year", Every: 1}},
		"once":                          {"once", "2026-12-05", app.RepeatInput{Unit: "once"}},
		"custom every days":             {"custom", "2026-12-05", app.RepeatInput{Unit: "day", Every: 3, EndsOn: "2027-01-31"}},
		"custom in a season":            {"custom", "2026-12-05", app.RepeatInput{Unit: "week", Every: 4, SeasonEnd: "2027-02-06"}},
		"custom season without its end": {"custom", "2026-12-05", app.RepeatInput{Unit: "week", Every: 4, SeasonEnd: "-"}},
	}
	for name, tt := range tests {
		t.Run(`Given the `+name+` preset,
		when the schedule form is submitted,
		then it sends the matching repetition`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, withSchedules(t))
			form := validScheduleForm()
			form.Set("next_on", tt.date)
			form.Set("repeat", tt.preset)
			form.Set("unit", "day")
			form.Set("every", "3")
			form.Set("ends", "on")
			form.Set("ends_on", "2027-01-31")
			if tt.expected.SeasonEnd != "" {
				form.Set("unit", "week")
				form.Set("every", "4")
				form["weekdays"] = []string{"6"}
				form.Set("ends", "season")
				form.Set("season_end", strings.TrimPrefix(tt.expected.SeasonEnd, "-"))
			}

			resp := e.post(t, "/schedules/new", form, true)

			require.Equal(t, http.StatusSeeOther, resp.StatusCode)
			cmd, ok := e.commandsOf(app.CreateScheduleCmdName)[0].(app.CreateScheduleCmd)
			require.True(t, ok)
			require.Equal(t, tt.expected, cmd.Input.Repeat)
		})
	}
}

func withSchedulesOf(t *testing.T) []app.ScheduleView {
	t.Helper()
	overdue, today, upcoming, paused := agenda(t)
	return []app.ScheduleView{overdue, today, upcoming, paused}
}

func TestHandler_AgendaTabs(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		path        string
		change      func(o *envOptions)
		expected    []string
		notExpected []string
	}{
		{
			name: "scheduled applications and planned works", path: "/schedules",
			change: func(o *envOptions) {
				withWorks(o)
				o.schedules = withSchedulesOf(t)
			},
			expected: []string{
				`data-tabs data-default="applications"`, `href="#applications"`, `href="#works"`, `id="works-group-overdue"`, `id="applications-group-today"`,
			},
		},
		{
			name: "only planned works", path: "/schedules", change: withWorks,
			expected: []string{`data-default="works"`, "No tens cap aplicació programada."},
		},
		{
			name: "the works tab asked for", path: "/schedules?show=works&saved=planned", change: withWorks,
			expected: []string{`data-default="works"`},
		},
		{
			name: "a product filter", path: "/schedules?product=" + uuid.NewString(), change: withWorks,
			notExpected: []string{`data-tabs`, `id="works"`},
		},
		{name: "nothing planned", path: "/schedules", change: func(*envOptions) {}, notExpected: []string{`data-tabs`}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the agenda list is requested,
		then applications and works are separate tabs when there is something to show`, func(t *testing.T) {
			t.Parallel()

			resp := newEnv(t, tt.change).get(t, tt.path, true)

			require.Equal(t, http.StatusOK, resp.StatusCode)
			for _, s := range tt.expected {
				require.Contains(t, resp.Body, s)
			}
			for _, s := range tt.notExpected {
				require.NotContains(t, resp.Body, s)
			}
		})
	}
}

func TestHandler_AgendaDueToday(t *testing.T) {
	t.Parallel()
	t.Run(`Given applications and planned works for several days, some of them today,
	when the agenda is requested,
	then only the ones due today are highlighted`, func(t *testing.T) {
		t.Parallel()
		pinching := app.WorkView{ID: uuid.New(), Trees: []app.NamedRef{pomegranateRef}, Kind: "pinching", On: dayFrom(t, 0), Planned: true}
		e := newEnv(t, func(o *envOptions) {
			withWorks(o)
			o.schedules = withSchedulesOf(t)
			o.planned = append(o.planned, pinching)
		})

		resp := e.get(t, "/schedules", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Equal(t, 2, strings.Count(resp.Body, "bk-schedule-today"))
		require.Contains(t, resp.Body, `class="bk-panel bk-application bk-schedule bk-schedule-today"`)
		require.Contains(t, resp.Body, `class="bk-panel bk-application bk-work bk-schedule bk-work-planned bk-schedule-today"`)
	})
}
