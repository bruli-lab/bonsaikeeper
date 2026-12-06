package web_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/memo"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	overdueMemo = app.MemoView{
		ID: uuid.MustParse("6d6d6d6d-0000-4000-8000-000000000001"), Title: "Mirar si es pot trasplantar", Trees: []app.NamedRef{pomegranateRef},
		Unit: "month", Every: 1, MonthBy: "day", StartOn: "2026-01-10", NextOn: "2026-01-10", DueOn: "2026-01-10", Notes: "Arrels per sota.",
	}
	plainMemo = app.MemoView{
		ID: uuid.MustParse("6d6d6d6d-0000-4000-8000-000000000002"), Title: "Comprar akadama", Unit: "once", StartOn: "2027-02-01", NextOn: "2027-02-01",
		DueOn: "2027-02-01",
	}
	caseMemo = app.MemoView{
		ID: uuid.MustParse("6d6d6d6d-0000-4000-8000-000000000003"), Title: "Inspecció", Trees: []app.NamedRef{pomegranateRef}, CaseID: openCase.ID,
		Unit: "once", StartOn: "2027-03-01", NextOn: "2027-03-01", DueOn: "2027-03-01",
	}
	doneMemo = app.DoneMemoView{
		ID: uuid.MustParse("6d6d6d6d-0000-4000-8000-000000000004"), Title: "Comprar filferro", DueOn: "2026-11-01", DoneOn: "2026-11-03",
	}
	doneCaseMemo = app.DoneMemoView{
		ID: uuid.MustParse("6d6d6d6d-0000-4000-8000-000000000005"), Title: "Inspecció", Trees: []app.NamedRef{pomegranateRef}, CaseID: openCase.ID,
		DueOn: "2026-11-20", DoneOn: "2026-11-20",
	}
)

func withMemos(o *envOptions) {
	withHealth(o)
	o.memos = []app.MemoView{overdueMemo, plainMemo, caseMemo}
	o.doneMemos = []app.DoneMemoView{doneMemo, doneCaseMemo}
}

func TestHandler_AgendaMemos(t *testing.T) {
	t.Parallel()
	t.Run(`Given pending and done reminders,
	when the agenda is requested with the reminders tab,
	then it lists them in their own tab with the done ones below`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withMemos).get(t, "/schedules?show=reminders", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `data-default="reminders"`)
		require.Contains(t, resp.Body, `href="#reminders"><i class="bi bi-bell" aria-hidden="true"></i> Recordatoris <span class="bk-count">3</span>`)
		require.Contains(t, resp.Body, `href="/reminders/`+overdueMemo.ID.String()+`?back=agenda">Mirar si es pot trasplantar</a>`)
		require.Contains(t, resp.Body, `action="/reminders/`+overdueMemo.ID.String()+`/done"`)
		require.Contains(t, resp.Body, `action="/reminders/`+overdueMemo.ID.String()+`/postpone"`)
		require.Contains(t, resp.Body, "Cada mes")
		require.Contains(t, resp.Body, `<a class="bk-treatment-chip" href="/health/`+openCase.ID.String()+`">`)
		require.Contains(t, resp.Body, `id="done-reminders"`)
		require.Contains(t, resp.Body, "Comprar filferro")
		require.Contains(t, resp.Body, `action="/reminders/done/`+doneMemo.ID.String()+`/delete"`)
		require.NotContains(t, resp.Body, "Mostra&#39;ls tots")
		require.Contains(t, resp.Body, `href="/reminders/new?back=agenda"`)
	})

	t.Run(`Given more done reminders than the limit,
	when the agenda is requested,
	then it offers to show them all`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withMemos(o)
			for range 25 {
				o.doneMemos = append(o.doneMemos, app.DoneMemoView{ID: uuid.New(), Title: "Regar", DueOn: "2026-10-01", DoneOn: "2026-10-01"})
			}
		})

		resp := e.get(t, "/schedules?show=reminders", true)
		all := e.get(t, "/schedules?show=reminders&done=all", true)

		require.Contains(t, resp.Body, `href="/schedules?show=reminders&amp;done=all#done-reminders">Mostra&#39;ls tots</a>`)
		require.NotContains(t, all.Body, "done=all#done-reminders")
		require.Equal(t, 20, e.queriesOf(app.ListDoneMemosQueryName)[0].(app.ListDoneMemosQuery).Limit)
		require.Equal(t, 0, e.queriesOf(app.ListDoneMemosQueryName)[1].(app.ListDoneMemosQuery).Limit)
	})

	t.Run(`Given only reminders,
	when the agenda is requested without a tab,
	then the reminders tab is the default one`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, func(o *envOptions) {
			withTrees(o)
			o.memos = []app.MemoView{plainMemo}
		}).get(t, "/schedules", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `data-default="reminders"`)
	})
}

func TestHandler_MemoForm(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name             string
		path             string
		expectedStatus   int
		expectedContains []string
	}{
		{
			name: "a new reminder", path: "/reminders/new", expectedStatus: http.StatusOK,
			expectedContains: []string{
				`<h1>Nou recordatori</h1>`, `action="/reminders/new"`, `name="title"`, `data-repeat`, `<label class="form-label" for="next_on">Data</label>`,
			},
		},
		{
			name: "a new reminder for a tree", path: "/reminders/new?tree=" + balconyPomegranate.ID.String(), expectedStatus: http.StatusOK,
			expectedContains: []string{
				`value="` + balconyPomegranate.ID.String() + `" checked>`, `name="back" value="tree:` + balconyPomegranate.ID.String() + `"`,
				`data-tree-picker data-trees-optional>`,
			},
		},
		{
			name: "a new reminder of a case", path: "/reminders/new?case=" + openCase.ID.String(), expectedStatus: http.StatusOK,
			expectedContains: []string{
				`<input type="hidden" name="case" value="` + openCase.ID.String() + `">`, `href="/health/` + openCase.ID.String() + `#reminders"`,
				"Almenys un arbre del cas.", `data-tree-picker>`,
			},
		},
		{
			name: "a reminder", path: "/reminders/" + overdueMemo.ID.String(), expectedStatus: http.StatusOK,
			expectedContains: []string{
				`<h1>Recordatori</h1>`, `value="Mirar si es pot trasplantar"`, `action="/reminders/` + overdueMemo.ID.String() + `/done"`,
				`action="/reminders/` + overdueMemo.ID.String() + `/delete"`, `id="to" name="to"`,
			},
		},
		{name: "a missing reminder", path: "/reminders/" + uuid.NewString(), expectedStatus: http.StatusNotFound},
		{name: "an invalid id", path: "/reminders/nope", expectedStatus: http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when its page is requested,
		then it answers as expected`, func(t *testing.T) {
			t.Parallel()

			resp := newEnv(t, withMemos).get(t, tt.path, true)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			for _, s := range tt.expectedContains {
				require.Contains(t, resp.Body, s)
			}
		})
	}
}

func TestHandler_SaveMemo(t *testing.T) {
	t.Parallel()
	form := func(change func(url.Values)) url.Values {
		v := url.Values{"title": {"Comprar akadama"}, "next_on": {dayFrom(t, 3)}, "repeat": {"once"}, "notes": {"Gra petit"}}
		if change != nil {
			change(v)
		}
		return v
	}
	tests := []struct {
		name             string
		path             string
		form             url.Values
		commandErr       error
		cmdName          string
		expectedStatus   int
		expectedLocation string
		expectedContains string
	}{
		{
			name: "a new reminder from the agenda", path: "/reminders/new", form: form(func(v url.Values) { v.Set("back", "agenda") }),
			cmdName: app.CreateMemoCmdName, expectedStatus: http.StatusSeeOther, expectedLocation: "/schedules?show=reminders&saved=memo_created",
		},
		{
			name: "a new reminder of a case", path: "/reminders/new", cmdName: app.CreateMemoCmdName, expectedStatus: http.StatusSeeOther,
			form: form(func(v url.Values) {
				v.Set("back", "case")
				v.Set("case", openCase.ID.String())
				v.Set("trees", balconyPomegranate.ID.String())
			}),
			expectedLocation: "/health/" + openCase.ID.String() + "?saved=memo_created#reminders",
		},
		{
			name: "a title too long", path: "/reminders/new", form: form(nil), commandErr: memo.ErrInvalidTitle, cmdName: app.CreateMemoCmdName,
			expectedStatus: http.StatusUnprocessableEntity, expectedContains: "Escriu què has de fer, en una línia de fins a 120 caràcters.",
		},
		{
			name: "a case reminder without trees", path: "/reminders/new", commandErr: memo.ErrNoCaseTrees, cmdName: app.CreateMemoCmdName,
			form:           form(func(v url.Values) { v.Set("case", openCase.ID.String()) }),
			expectedStatus: http.StatusUnprocessableEntity, expectedContains: "Tria almenys un arbre del cas.",
		},
		{
			name: "an edited reminder of a tree", path: "/reminders/" + overdueMemo.ID.String(), cmdName: app.UpdateMemoCmdName,
			form:           form(func(v url.Values) { v.Set("back", "tree:"+balconyPomegranate.ID.String()) }),
			expectedStatus: http.StatusSeeOther, expectedLocation: "/trees/" + balconyPomegranate.ID.String() + "?saved=memo_updated#schedules",
		},
		{
			name: "a reminder done from the home page", path: "/reminders/" + overdueMemo.ID.String() + "/done", cmdName: app.DoMemoCmdName,
			form: url.Values{"back": {"home"}, "done_on": {dayFrom(t, 0)}}, expectedStatus: http.StatusSeeOther, expectedLocation: "/?saved=memo_done",
		},
		{
			name: "a reminder postponed from the alerts", path: "/reminders/" + overdueMemo.ID.String() + "/postpone", cmdName: app.PostponeMemoCmdName,
			form: url.Values{"back": {"alerts"}, "to": {dayFrom(t, 1)}}, expectedStatus: http.StatusSeeOther, expectedLocation: "/alerts?saved=memo_postponed",
		},
		{
			name: "a deleted reminder", path: "/reminders/" + plainMemo.ID.String() + "/delete", cmdName: app.DeleteMemoCmdName,
			form: url.Values{}, expectedStatus: http.StatusSeeOther, expectedLocation: "/schedules?show=reminders&saved=memo_deleted",
		},
		{
			name: "a deleted done reminder", path: "/reminders/done/" + doneMemo.ID.String() + "/delete", cmdName: app.DeleteDoneMemoCmdName,
			form: url.Values{"back": {"agenda"}}, expectedStatus: http.StatusSeeOther, expectedLocation: "/schedules?show=reminders&saved=done_memo_deleted",
		},
		{
			name: "a missing done reminder", path: "/reminders/done/" + doneMemo.ID.String() + "/delete", cmdName: app.DeleteDoneMemoCmdName,
			commandErr: memo.ErrDoneNotFound, form: url.Values{}, expectedStatus: http.StatusNotFound,
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the form is submitted,
		then it answers as expected`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withMemos(o)
				if tt.commandErr != nil {
					o.commandErrs[tt.cmdName] = tt.commandErr
				}
			})

			resp := e.post(t, tt.path, tt.form, true)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			require.Equal(t, tt.expectedLocation, resp.Header.Get("Location"))
			require.Contains(t, resp.Body, tt.expectedContains)
			require.Len(t, e.commandsOf(tt.cmdName), 1)
		})
	}
	t.Run(`Given a new monthly reminder of a case,
	when the form is submitted,
	then the command carries the case, the trees and the repetition`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withMemos)

		e.post(t, "/reminders/new", form(func(v url.Values) {
			v.Set("case", openCase.ID.String())
			v.Set("trees", balconyPomegranate.ID.String())
			v.Set("repeat", "monthly_day")
		}), true)

		cmd, ok := e.commandsOf(app.CreateMemoCmdName)[0].(app.CreateMemoCmd)
		require.True(t, ok)
		require.Equal(t, openCase.ID, cmd.CaseID)
		require.Equal(t, []uuid.UUID{balconyPomegranate.ID}, cmd.Input.TreeIDs)
		require.Equal(t, "Comprar akadama", cmd.Input.Title)
		require.Equal(t, "month", cmd.Input.Repeat.Unit)
	})
}

func TestHandler_MemosElsewhere(t *testing.T) {
	t.Parallel()
	t.Run(`Given reminders of a case,
	when the case page is requested,
	then it lists the pending and the done ones of the case`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withMemos).get(t, "/health/"+openCase.ID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `id="reminders"`)
		require.Contains(t, resp.Body, `href="/reminders/new?case=`+openCase.ID.String()+`"`)
		require.Contains(t, resp.Body, `href="/reminders/`+caseMemo.ID.String()+`?back=case">Inspecció</a>`)
		require.Contains(t, resp.Body, `action="/reminders/done/`+doneCaseMemo.ID.String()+`/delete"`)
		require.NotContains(t, resp.Body, "Comprar akadama")
		require.NotContains(t, resp.Body, "Comprar filferro")
		require.Contains(t, resp.Body, "També s&#39;esborraran els recordatoris pendents del cas (1).")
	})

	t.Run(`Given reminders for a tree,
	when the tree page is requested,
	then its upcoming tasks include them`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withMemos).get(t, "/trees/"+balconyPomegranate.ID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `?back=tree%3a`+balconyPomegranate.ID.String()+`">Mirar si es pot trasplantar</a>`)
		require.Contains(t, resp.Body, `href="/reminders/new?tree=`+balconyPomegranate.ID.String()+`"`)
		require.NotContains(t, resp.Body, "Comprar akadama")
	})

	t.Run(`Given an overdue reminder,
	when the home page is requested,
	then the week shows it and counts it as due`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, func(o *envOptions) {
			withDashboard(t)(o)
			o.memos = []app.MemoView{overdueMemo, plainMemo}
		}).get(t, "/", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `?back=home">Mirar si es pot trasplantar</a>`)
		require.NotContains(t, resp.Body, "Comprar akadama")
		require.Contains(t, resp.Body, `href="/reminders/new?back=home"`)
	})

	t.Run(`Given a pending and a done reminder this month,
	when the calendar is requested,
	then it shows both with the bell`, func(t *testing.T) {
		t.Parallel()
		memoID, doneID := uuid.New(), uuid.New()

		resp := newEnv(t, func(o *envOptions) {
			withDashboard(t)(o)
			o.calendar = []app.CalendarEntry{
				{On: dayFrom(t, 0), Planned: true, MemoID: memoID, MemoTitle: "Comprar akadama"},
				{On: dayFrom(t, 0), MemoID: doneID, MemoTitle: "Inspecció", Tree: app.NamedRef{Name: "Pi"}},
			}
		}).get(t, "/", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `bk-calendar-memo" href="/reminders/`+memoID.String()+`"`)
		require.Contains(t, resp.Body, `<span class="visually-hidden">Recordatori: </span>Comprar akadama</a>`)
		require.Contains(t, resp.Body, `href="/schedules?show=reminders#done-reminders"`)
		require.Contains(t, resp.Body, "Inspecció · Pi")
	})

	t.Run(`Given a due reminder alert,
	when the alerts page is requested,
	then its buttons act on the reminder`, func(t *testing.T) {
		t.Parallel()
		today := dayFrom(t, 0)

		resp := newEnv(t, func(o *envOptions) {
			o.alerts = app.AlertsView{Today: today, Active: []app.AlertView{
				{Kind: "task_due", Fingerprint: "task_due:x", SubjectID: plainMemo.ID, Memo: true, Name: "Comprar akadama", Since: today},
			}}
		}).get(t, "/alerts", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `href="/reminders/`+plainMemo.ID.String()+`">Avui toca: Comprar akadama</a>`)
		require.Contains(t, resp.Body, `action="/reminders/`+plainMemo.ID.String()+`/done"`)
		require.Contains(t, resp.Body, `action="/reminders/`+plainMemo.ID.String()+`/postpone"`)
	})
}
