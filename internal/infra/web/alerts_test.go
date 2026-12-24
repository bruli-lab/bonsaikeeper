package web_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	alertSchedule = uuid.MustParse("e1e1e1e1-0000-4000-8000-000000000001")
	alertPlan     = uuid.MustParse("e1e1e1e1-0000-4000-8000-000000000002")
	alertTree     = uuid.MustParse("e1e1e1e1-0000-4000-8000-000000000003")
	alertCase     = uuid.MustParse("e1e1e1e1-0000-4000-8000-000000000004")
)

func withAlerts(o *envOptions) {
	o.alertCount = 4
	o.alerts = app.AlertsView{
		Today: "2026-12-04",
		Active: []app.AlertView{
			{Kind: "task_due", Fingerprint: "task_due:s", SubjectID: alertSchedule, Name: "Duaxo", Detail: "Savina gran", Since: "2026-12-04"},
			{Kind: "task_due", Fingerprint: "task_due:p", SubjectID: alertPlan, Work: true, Name: "pinching", Detail: "Magraner", Since: "2026-11-30", Days: 4},
			{Kind: "case_quiet", Fingerprint: "case_quiet:c", SubjectID: alertCase, Since: "2026-11-01"},
			{Kind: "wire_on", Fingerprint: "wire_on:t", SubjectID: alertTree, Name: "Savina gran", Since: "2026-08-01"},
		},
		Dismissed: []app.AlertView{{Kind: "tree_no_photo", Fingerprint: "tree_no_photo:t", SubjectID: alertTree, Name: "Ullastre", Since: "2026-05-01"}},
	}
}

func TestHandler_AlertBell(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		change      func(o *envOptions)
		expected    []string
		notExpected []string
	}{
		{
			name: "four alerts", change: withAlerts,
			expected: []string{
				`class="btn btn-sm btn-outline-secondary bk-bell bk-bell-on" href="/alerts" aria-label="Avisos: 4"`,
				`<span class="bk-bell-count" aria-hidden="true">4</span>`,
				`class="bk-nav-item bk-nav-alerts bk-nav-alerts-on" href="/alerts" aria-label="Avisos: 4"`,
				`<span>Avisos</span><span class="bk-nav-count" aria-hidden="true">4</span>`,
			},
		},
		{
			name: "no alerts", change: func(*envOptions) {},
			expected: []string{
				`class="btn btn-sm btn-outline-secondary bk-bell" href="/alerts" aria-label="Avisos"`,
				`class="bk-nav-item bk-nav-alerts" href="/alerts" aria-label="Avisos"`,
			},
			notExpected: []string{"bk-bell-count", "bk-nav-count"},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when a page is requested,
		then the bell shows the expected count`, func(t *testing.T) {
			t.Parallel()

			resp := newEnv(t, tt.change).get(t, "/trees", true)

			require.Equal(t, http.StatusOK, resp.StatusCode)
			for _, s := range tt.expected {
				require.Contains(t, resp.Body, s)
			}
			for _, s := range tt.notExpected {
				require.NotContains(t, resp.Body, s)
			}
		})
	}

	t.Run(`Given an anonymous visitor,
	when the login page is requested,
	then there is no bell and the alerts are not counted`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withAlerts)

		resp := e.get(t, "/login", false)

		require.NotContains(t, resp.Body, "bk-bell")
		require.NotContains(t, resp.Body, "bk-nav-alerts")
		require.Empty(t, e.queriesOf(app.CountAlertsQueryName))
	})
}

func TestHandler_AlertsPage(t *testing.T) {
	t.Parallel()
	t.Run(`Given active and dismissed alerts,
	when the alerts page is requested,
	then each alert has its text, link and buttons, and the dismissed ones can be shown again`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withAlerts)

		resp := e.get(t, "/alerts?saved=dismissed", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		body := resp.Body
		require.Contains(t, body, "S&#39;ha amagat l&#39;avís.")
		require.Contains(t, body, `<a class="bk-alert-text" href="/schedules/`+alertSchedule.String()+`">Avui toca: Duaxo</a>`)
		require.Contains(t, body, `<a class="bk-alert-text" href="/planned-works/`+alertPlan.String()+`">Tocava el 30/11/2026: Pinçat</a>`)
		require.Contains(t, body, `href="/health/`+alertCase.String()+`#observations">Cas Problema desconegut: no hi has apuntat res des del 01/11/2026</a>`)
		require.Contains(t, body, `href="/works/new?tree=`+alertTree.String()+`&amp;kind=wiring_off">Savina gran té filferro des del 01/08/2026</a>`)
		require.Contains(t, body, `<form method="post" action="/planned-works/`+alertPlan.String()+`/done">`)
		require.Contains(t, body, `<form method="post" action="/schedules/`+alertSchedule.String()+`/postpone">`)
		require.Contains(t, body, `<input type="hidden" name="to" value="2026-12-05">`)
		require.Equal(t, 4, strings.Count(body, `<input type="hidden" name="back" value="alerts">`))
		require.Equal(t, 4, strings.Count(body, `action="/alerts/dismiss"`))
		require.Contains(t, body, "<summary>Amagats (1)</summary>")
		require.Contains(t, body, `<form method="post" action="/alerts/restore">`)
		require.Contains(t, body, `Ullastre: cap foto des del 01/05/2026`)
	})

	t.Run(`Given no alerts,
	when the alerts page is requested,
	then it says there is nothing to do`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, nil).get(t, "/alerts", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "No tens cap avís. Tot al dia!")
		require.NotContains(t, resp.Body, "bk-alerts-dismissed")
	})

	t.Run(`Given an alert of wire on too long,
	when its link to log the work is followed,
	then the form comes with «Treure filferro» chosen`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withTrees).get(t, "/works/new?tree="+balconyPomegranate.ID.String()+"&kind=wiring_off", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `<option value="wiring_off" selected>`)
	})
}

func TestHandler_RemindersFailingAlert(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, reason, expected string
	}{
		{name: "ntfy out of reach", reason: "unreachable", expected: "Els recordatoris no s&#39;envien des del 19/12/2026: no es pot connectar amb ntfy"},
		{name: "ntfy rejecting them", reason: "rejected", expected: "Els recordatoris no s&#39;envien des del 19/12/2026: ntfy els rebutja. Revisa el topic del perfil"},
	}
	for _, tt := range tests {
		t.Run(`Given reminders that are not sent with `+tt.name+`,
		when the alerts page is requested,
		then the alert says since when and why, and links to the reminders of the profile`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				o.alerts = app.AlertsView{Today: "2026-12-24", Active: []app.AlertView{
					{Kind: "reminders_failing", Fingerprint: "reminders_failing:u", SubjectID: uuid.New(), Name: tt.reason, Since: "2026-12-19", Days: 5},
				}}
			})

			resp := e.get(t, "/alerts", true)

			require.Equal(t, http.StatusOK, resp.StatusCode)
			require.Contains(t, resp.Body, `<a class="bk-alert-text" href="/profile#reminders">`+tt.expected+`</a>`)
			require.Contains(t, resp.Body, "bi-bell-slash")
			require.Contains(t, resp.Body, `value="reminders_failing:u"`)
			require.NotContains(t, resp.Body, `name="back" value="alerts"`)
		})
	}
}

func TestHandler_AlertActions(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		path         string
		form         url.Values
		cmdName      string
		cmdErr       error
		expectedCode int
		expectedTo   string
	}{
		{
			name: "dismissing an alert", path: "/alerts/dismiss", form: url.Values{"fingerprint": {"wire_on:t"}}, cmdName: app.DismissAlertCmdName,
			expectedCode: http.StatusSeeOther, expectedTo: "/alerts?saved=dismissed",
		},
		{
			name: "dismissing an alert that is already gone", path: "/alerts/dismiss", form: url.Values{"fingerprint": {"wire_on:x"}},
			cmdName: app.DismissAlertCmdName, cmdErr: app.ErrAlertNotFound, expectedCode: http.StatusSeeOther, expectedTo: "/alerts?saved=dismissed",
		},
		{
			name: "a schedule done from the alerts", path: "/schedules/" + alertSchedule.String() + "/done", form: url.Values{"back": {"alerts"}, "done_on": {"2026-12-04"}},
			cmdName: app.DoScheduleCmdName, expectedCode: http.StatusSeeOther, expectedTo: "/alerts?saved=done",
		},
		{
			name: "a planned work postponed from the alerts", path: "/planned-works/" + plannedPruning.ID.String() + "/postpone",
			form: url.Values{"back": {"alerts"}, "to": {"2026-12-05"}}, cmdName: app.PostponePlannedWorkCmdName, expectedCode: http.StatusSeeOther,
			expectedTo: "/alerts?saved=work_postponed",
		},
		{
			name: "restoring an alert", path: "/alerts/restore", form: url.Values{"fingerprint": {"wire_on:t"}}, cmdName: app.RestoreAlertCmdName,
			expectedCode: http.StatusSeeOther, expectedTo: "/alerts?saved=restored",
		},
		{
			name: "a failing restore", path: "/alerts/restore", form: url.Values{"fingerprint": {"wire_on:t"}}, cmdName: app.RestoreAlertCmdName,
			cmdErr: errTest, expectedCode: http.StatusInternalServerError,
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the form is posted,
		then it runs the command and goes back to the alerts`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withWorks(o)
				o.schedules = []app.ScheduleView{scheduleView(alertSchedule, "Duaxo", "2026-12-04")}
				if tt.cmdErr != nil {
					o.commandErrs[tt.cmdName] = tt.cmdErr
				}
			})

			resp := e.post(t, tt.path, tt.form, true)

			require.Equal(t, tt.expectedCode, resp.StatusCode)
			require.Equal(t, tt.expectedTo, resp.Header.Get("Location"))
			cmds := e.commandsOf(tt.cmdName)
			require.Len(t, cmds, 1)
			switch c := cmds[0].(type) {
			case app.DismissAlertCmd:
				require.Equal(t, e.user.ID, c.OwnerID)
				require.Equal(t, tt.form.Get("fingerprint"), c.Fingerprint)
			case app.RestoreAlertCmd:
				require.Equal(t, e.user.ID, c.OwnerID)
				require.Equal(t, tt.form.Get("fingerprint"), c.Fingerprint)
			}
		})
	}
}

func TestHandler_PostponedAlerts(t *testing.T) {
	t.Parallel()
	t.Run(`Given a due task and a future one, both postponed too many times,
	when the alerts page is requested,
	then each one says how many times, and the future one offers to do it but not to postpone it again`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			o.alerts = app.AlertsView{Today: "2026-12-04", Active: []app.AlertView{
				{Kind: "task_due", Fingerprint: "task_due:s", SubjectID: alertSchedule, Name: "Duaxo", Since: "2026-12-04", Count: 3},
				{Kind: "task_postponed", Fingerprint: "task_postponed:p", SubjectID: alertPlan, Work: true, Name: "pinching", Since: "2026-12-08", Count: 4},
			}}
		})

		resp := e.get(t, "/alerts", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `href="/schedules/`+alertSchedule.String()+`">Avui toca: Duaxo (ajornat 3 vegades)</a>`)
		require.Contains(t, resp.Body, `href="/planned-works/`+alertPlan.String()+`">Pinçat: ajornat 4 vegades, ara al 08/12/2026. Ho fas o ho esborres?</a>`)
		require.Contains(t, resp.Body, `action="/schedules/`+alertSchedule.String()+`/postpone"`)
		require.Contains(t, resp.Body, `action="/planned-works/`+alertPlan.String()+`/done"`)
		require.NotContains(t, resp.Body, `action="/planned-works/`+alertPlan.String()+`/postpone"`)
	})
}

func TestHandler_AlertMemoMessages(t *testing.T) {
	t.Parallel()
	tests := []struct {
		saved, expected string
	}{
		{saved: "memo_done", expected: "Recordatori fet."},
		{saved: "memo_postponed", expected: "Recordatori ajornat."},
	}
	for _, tt := range tests {
		t.Run(`Given a reminder changed from the alerts with `+tt.saved+`,
		when the alerts page is shown,
		then it confirms it`, func(t *testing.T) {
			t.Parallel()

			resp := newEnv(t, nil).get(t, "/alerts?saved="+tt.saved, true)

			require.Contains(t, resp.Body, tt.expected)
		})
	}
}
