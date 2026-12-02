package web_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	pomegranateRef = app.NamedRef{ID: balconyPomegranate.ID, Name: balconyPomegranate.Name}
	doneTransplant = app.WorkView{ID: uuid.New(), Trees: []app.NamedRef{pomegranateRef}, Kind: "transplant", On: "2026-03-20", Notes: "Akadama and pumice."}
	donePruning    = app.WorkView{ID: uuid.New(), Trees: []app.NamedRef{{ID: deadPine.ID, Name: deadPine.Name}}, Kind: "maintenance_pruning", On: "2026-11-02"}
	plannedPruning = app.WorkView{
		ID: uuid.New(), Trees: []app.NamedRef{pomegranateRef}, Kind: "structural_pruning", On: "2027-02-15", Notes: "Before the buds open.", Planned: true,
	}
	overdueWiring = app.WorkView{ID: uuid.New(), Trees: []app.NamedRef{pomegranateRef}, Kind: "wiring_off", On: "2026-01-10", Planned: true}
)

func withWorks(o *envOptions) {
	withTrees(o)
	o.works = []app.WorkView{donePruning, doneTransplant}
	o.planned = []app.WorkView{overdueWiring, plannedPruning}
}

func TestHandler_WorksPage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name             string
		path             string
		expectedLocation string
	}{
		{name: "the old works page", path: "/works", expectedLocation: "/applications?what=works"},
		{
			name: "a kind and a tree", path: "/works?kind=transplant&tree=" + balconyPomegranate.ID.String(),
			expectedLocation: "/applications?tree=" + balconyPomegranate.ID.String() + "&what=transplant",
		},
		{name: "an unknown kind", path: "/works?kind=watering", expectedLocation: "/applications?what=works"},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when it is requested,
		then it moves to the history`, func(t *testing.T) {
			t.Parallel()

			resp := newEnv(t, withWorks).get(t, tt.path, true)

			require.Equal(t, http.StatusMovedPermanently, resp.StatusCode)
			require.Equal(t, tt.expectedLocation, resp.Header.Get("Location"))
		})
	}
}

func TestHandler_HistoryWithWorks(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		path        string
		expected    []string
		notExpected []string
	}{
		{
			name: "no filter", path: "/applications?saved=work_logged",
			expected: []string{
				"S&#39;ha registrat el treball.", "4 registres", "Novembre de 2026", "Març de 2026", "Poda de manteniment", "Trasplantament",
				"Duaxo <span", `href="/works/` + doneTransplant.ID.String() + `"`, `href="/works/new"`,
			},
		},
		{
			name: "only works", path: "/applications?what=works",
			expected:    []string{"2 registres", `<option value="works" selected>`},
			notExpected: []string{"Duaxo <span"},
		},
		{
			name: "a kind of work", path: "/applications?what=transplant",
			expected:    []string{"1 registres", `<option value="transplant" selected>Trasplantament</option>`},
			notExpected: []string{"Poda de manteniment</a>", "Duaxo <span"},
		},
		{
			name: "only applications", path: "/applications?what=applications",
			expected:    []string{"2 registres", "Duaxo <span"},
			notExpected: []string{"Trasplantament</a>"},
		},
		{name: "a product", path: "/applications?product=" + duaxo.ID.String(), notExpected: []string{"Trasplantament</a>"}},
		{name: "a date range", path: "/applications?what=works&from=2026-11-01", expected: []string{"1 registres", "Poda de manteniment</a>"}},
	}
	for _, tt := range tests {
		t.Run(`Given applications and works and `+tt.name+`,
		when the history is requested,
		then it lists the expected entries`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withApplications(o)
				withWorks(o)
			})

			resp := e.get(t, tt.path, true)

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

func TestHandler_WorkForms(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		path        string
		expected    []string
		notExpected []string
	}{
		{
			name: "a new work from the tree page", path: "/works/new?tree=" + balconyPomegranate.ID.String(),
			expected: []string{
				"Registra un treball", `value="` + balconyPomegranate.ID.String() + `" checked>`, deadPine.Name,
				`name="back" value="tree:` + balconyPomegranate.ID.String() + `"`, `max="`,
			},
		},
		{
			name: "a new planned work", path: "/planned-works/new?back=agenda",
			expected:    []string{"Planifica un treball", `name="back" value="agenda"`, `min="`, "Sortirà a l&#39;agenda"},
			notExpected: []string{deadPine.Name},
		},
		{
			name: "a logged work", path: "/works/" + doneTransplant.ID.String(),
			expected: []string{"Desa", `<option value="transplant" selected>`, "Akadama and pumice.", "Esborra el treball", balconyPomegranate.Name},
		},
		{
			name: "a planned work", path: "/planned-works/" + plannedPruning.ID.String() + "?back=agenda",
			expected: []string{
				"Treball planificat", `value="2027-02-15"`, "L&#39;has fet?", `action="/planned-works/` + plannedPruning.ID.String() + `/done"`,
				"Esborra el treball planificat",
			},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when its form is requested,
		then it renders the expected fields`, func(t *testing.T) {
			t.Parallel()

			resp := newEnv(t, withWorks).get(t, tt.path, true)

			require.Equal(t, http.StatusOK, resp.StatusCode)
			for _, s := range tt.expected {
				require.Contains(t, resp.Body, s)
			}
			for _, s := range tt.notExpected {
				require.NotContains(t, resp.Body, s)
			}
		})
	}

	for _, path := range []string{"/works/" + uuid.NewString(), "/planned-works/" + uuid.NewString(), "/works/not-an-id"} {
		t.Run(`Given an unknown work `+path+`,
		when it is requested,
		then it is not found`, func(t *testing.T) {
			t.Parallel()

			resp := newEnv(t, withWorks).get(t, path, true)

			require.Equal(t, http.StatusNotFound, resp.StatusCode)
		})
	}
}

func TestHandler_WorkCommands(t *testing.T) {
	t.Parallel()
	tree := balconyPomegranate.ID.String()
	form := url.Values{"trees": {tree}, "kind": {"transplant"}, "on": {"2026-12-01"}, "notes": {"Bigger pot"}}
	withBack := func(back string) url.Values {
		f := url.Values{}
		for k, v := range form {
			f[k] = v
		}
		f.Set("back", back)
		return f
	}
	tests := []struct {
		name             string
		path             string
		form             url.Values
		cmdName          string
		expectedLocation string
		check            func(t *testing.T, cmd any)
	}{
		{
			name: "a work logged from the tree page", path: "/works/new", form: withBack("tree:" + tree), cmdName: app.LogWorkCmdName,
			expectedLocation: "/trees/" + tree + "?saved=work_logged#history",
			check: func(t *testing.T, cmd any) {
				t.Helper()
				c, ok := cmd.(app.LogWorkCmd)
				require.True(t, ok)
				require.Equal(t, app.WorkInput{TreeIDs: []uuid.UUID{balconyPomegranate.ID}, Kind: "transplant", On: "2026-12-01", Notes: "Bigger pot"}, c.Input)
			},
		},
		{name: "a work logged from the history", path: "/works/new", form: form, cmdName: app.LogWorkCmdName, expectedLocation: "/applications?saved=work_logged"},
		{
			name: "a work planned from the agenda", path: "/planned-works/new", form: withBack("agenda"), cmdName: app.PlanWorkCmdName,
			expectedLocation: "/schedules?show=works&saved=planned",
		},
		{
			name: "an edited work", path: "/works/" + doneTransplant.ID.String(), form: form, cmdName: app.UpdateWorkCmdName,
			expectedLocation: "/applications?saved=work_updated",
			check: func(t *testing.T, cmd any) {
				t.Helper()
				c, ok := cmd.(app.UpdateWorkCmd)
				require.True(t, ok)
				require.Equal(t, doneTransplant.ID, c.ID)
			},
		},
		{
			name: "a deleted work", path: "/works/" + doneTransplant.ID.String() + "/delete", form: url.Values{"back": {"tree:" + tree}},
			cmdName: app.DeleteWorkCmdName, expectedLocation: "/trees/" + tree + "?saved=work_deleted#history",
		},
		{
			name: "an edited planned work", path: "/planned-works/" + plannedPruning.ID.String(), form: withBack("agenda"),
			cmdName: app.UpdatePlannedWorkCmdName, expectedLocation: "/schedules?show=works&saved=planned_updated",
		},
		{
			name: "a planned work done from the agenda", path: "/planned-works/" + plannedPruning.ID.String() + "/done",
			form: url.Values{"back": {"agenda"}, "done_on": {"2026-12-01"}}, cmdName: app.DoPlannedWorkCmdName, expectedLocation: "/schedules?show=works&saved=work_done",
			check: func(t *testing.T, cmd any) {
				t.Helper()
				c, ok := cmd.(app.DoPlannedWorkCmd)
				require.True(t, ok)
				require.Equal(t, plannedPruning.ID, c.ID)
				require.Equal(t, "2026-12-01", c.DoneOn)
				require.Nil(t, c.TreeIDs)
			},
		},
		{
			name: "a planned work done from its page", path: "/planned-works/" + plannedPruning.ID.String() + "/done",
			form: url.Values{"done_on": {"2026-12-01"}}, cmdName: app.DoPlannedWorkCmdName, expectedLocation: "/trees/" + tree + "?saved=work_done#history",
		},
		{
			name: "a planned work postponed from home", path: "/planned-works/" + plannedPruning.ID.String() + "/postpone",
			form: url.Values{"back": {"home"}, "to": {"2027-02-16"}}, cmdName: app.PostponePlannedWorkCmdName, expectedLocation: "/?saved=work_postponed",
		},
		{
			name: "a deleted planned work", path: "/planned-works/" + plannedPruning.ID.String() + "/delete", form: url.Values{},
			cmdName: app.DeletePlannedWorkCmdName, expectedLocation: "/schedules?show=works&saved=planned_deleted",
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when it is posted,
		then the command runs and it redirects back`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, withWorks)

			resp := e.post(t, tt.path, tt.form, true)

			require.Equal(t, http.StatusSeeOther, resp.StatusCode)
			require.Equal(t, tt.expectedLocation, resp.Header.Get("Location"))
			cmds := e.commandsOf(tt.cmdName)
			require.Len(t, cmds, 1)
			if tt.check != nil {
				tt.check(t, cmds[0])
			}
		})
	}
}

func TestHandler_WorkCommandErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name           string
		path           string
		cmdName        string
		err            error
		expectedStatus int
		expected       string
	}{
		{
			name: "a future date", path: "/works/new", cmdName: app.LogWorkCmdName, err: work.ErrInvalidDoneOn, expectedStatus: http.StatusUnprocessableEntity,
			expected: "que no sigui futura",
		},
		{
			name: "a sold tree", path: "/planned-works/new", cmdName: app.PlanWorkCmdName, err: work.ErrInactiveTree, expectedStatus: http.StatusUnprocessableEntity,
			expected: "arbres actius",
		},
		{
			name: "other work without notes", path: "/works/" + doneTransplant.ID.String(), cmdName: app.UpdateWorkCmdName, err: work.ErrMissingNotes,
			expectedStatus: http.StatusUnprocessableEntity, expected: "explica a les notes",
		},
		{
			name: "a plan deleted meanwhile", path: "/planned-works/" + plannedPruning.ID.String() + "/done", cmdName: app.DoPlannedWorkCmdName,
			err: work.ErrPlannedNotFound, expectedStatus: http.StatusNotFound,
		},
		{name: "an unexpected error", path: "/works/new", cmdName: app.LogWorkCmdName, err: errTest, expectedStatus: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when it is posted,
		then the page answers with the expected status`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withWorks(o)
				o.commandErrs[tt.cmdName] = tt.err
			})

			resp := e.post(t, tt.path, url.Values{"trees": {balconyPomegranate.ID.String()}, "kind": {"other"}, "on": {"2026-12-01"}}, true)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			require.Contains(t, resp.Body, tt.expected)
		})
	}
}

func TestHandler_WorksElsewhere(t *testing.T) {
	t.Parallel()
	t.Run(`Given planned and logged works of a tree,
	when the tree page is requested,
	then it shows the planned ones with their buttons and the logged ones`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withWorks)

		resp := e.get(t, "/trees/"+balconyPomegranate.ID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "Properes feines")
		require.Contains(t, resp.Body, `id="history"`)
		require.Contains(t, resp.Body, "Poda d&#39;estructura")
		require.Contains(t, resp.Body, "Treure filferro")
		require.Contains(t, resp.Body, "Akadama and pumice.")
		require.NotContains(t, resp.Body, "Poda de manteniment")
		require.Contains(t, resp.Body, `href="/planned-works/new?tree=`+balconyPomegranate.ID.String()+`"`)
		require.Contains(t, resp.Body, `action="/planned-works/`+plannedPruning.ID.String()+`/done"`)
		require.Contains(t, resp.Body, `name="back" value="tree:`+balconyPomegranate.ID.String()+`"`)
	})

	t.Run(`Given a dead tree with a logged work,
	when its page is requested,
	then it cannot plan new works`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withWorks).get(t, "/trees/"+deadPine.ID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "Poda de manteniment")
		require.NotContains(t, resp.Body, "/planned-works/new?tree=")
	})

	t.Run(`Given an overdue and an upcoming planned work,
	when the agenda is requested,
	then they appear in their groups with the work chip`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withWorks).get(t, "/schedules?show=works&saved=work_done", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "S&#39;ha registrat el treball a l&#39;historial de l&#39;arbre.")
		require.Contains(t, resp.Body, `<span class="bk-work-chip">`)
		require.Contains(t, resp.Body, "bk-schedule-overdue")
		require.Contains(t, resp.Body, "Treure filferro")
		require.Contains(t, resp.Body, `href="/planned-works/new?back=agenda"`)
	})

	t.Run(`Given a planned work and a product filter,
	when the agenda is requested,
	then the works are left out`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withWorks)

		resp := e.get(t, "/schedules?product="+uuid.NewString(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.NotContains(t, resp.Body, "Treure filferro")
		require.Empty(t, e.queriesOf(app.ListPlannedWorksQueryName))
	})

	t.Run(`Given an overdue planned work,
	when the home page is requested,
	then it counts it as due and lists it in the week`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withWorks).get(t, "/", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "Treure filferro")
		require.NotContains(t, resp.Body, "Poda d&#39;estructura")
		require.Contains(t, resp.Body, `name="back" value="home"`)
	})

	t.Run(`Given works on the calendar,
	when the calendar is requested,
	then they show with the kind, the tree and a link to the work`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withWorks(o)
			o.calendar = []app.CalendarEntry{
				{On: "2026-12-01", Planned: true, WorkID: plannedPruning.ID, WorkKind: "structural_pruning", Tree: pomegranateRef},
				{On: "2026-12-01", WorkID: donePruning.ID, WorkKind: "maintenance_pruning", Tree: donePruning.Trees[0]},
			}
		})

		resp := e.get(t, "/schedules/calendar?month=2026-12", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `href="/planned-works/`+plannedPruning.ID.String()+`"`)
		require.Contains(t, resp.Body, `href="/works/`+donePruning.ID.String()+`"`)
		require.Contains(t, resp.Body, "bk-calendar-work")
		require.Contains(t, resp.Body, "Poda d&#39;estructura · Magraner del balcó")
	})
}

func TestHandler_PlannedWorkOfSeveralTrees(t *testing.T) {
	t.Parallel()
	smallRef := app.NamedRef{ID: smallPomegranate.ID, Name: smallPomegranate.Name}
	both := app.WorkView{ID: uuid.New(), Trees: []app.NamedRef{pomegranateRef, smallRef}, Kind: "transplant", On: "2027-03-10", Planned: true}
	withBoth := func(o *envOptions) {
		withWorks(o)
		o.trees = append(o.trees, smallPomegranate)
		o.planned = append(o.planned, both)
	}
	t.Run(`Given a transplant planned for two trees,
	when the agenda is requested,
	then its card lists both trees and «Fet» opens a dialog to tick them`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withBoth).get(t, "/schedules", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `data-dialog-open="work-done-dialog-`+both.ID.String()+`"`)
		require.Contains(t, resp.Body, `id="work-dialog-`+both.ID.String()+`-tree-`+smallPomegranate.ID.String()+`" value="`+smallPomegranate.ID.String()+`" checked>`)
		require.Contains(t, resp.Body, "Quins arbres has fet?")
	})
	t.Run(`Given a transplant planned for two trees,
	when its page is requested,
	then the trees are ticked in the form and in the done section`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withBoth).get(t, "/planned-works/"+both.ID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `id="work-tree-`+smallPomegranate.ID.String()+`" value="`+smallPomegranate.ID.String()+`" checked>`)
		require.Contains(t, resp.Body, `id="page-tree-`+smallPomegranate.ID.String()+`"`)
		require.Contains(t, resp.Body, `name="trees_listed" value="true"`)
	})
	t.Run(`Given a transplant planned for two trees,
	when it is done for one of them,
	then the command carries that tree and it goes back to the agenda`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withBoth)

		resp := e.post(t, "/planned-works/"+both.ID.String()+"/done", url.Values{
			"trees_listed": {"true"}, "trees": {smallPomegranate.ID.String()}, "done_on": {"2026-12-01"},
		}, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/schedules?show=works&saved=work_done", resp.Header.Get("Location"))
		c, ok := e.commandsOf(app.DoPlannedWorkCmdName)[0].(app.DoPlannedWorkCmd)
		require.True(t, ok)
		require.Equal(t, []uuid.UUID{smallPomegranate.ID}, c.TreeIDs)
	})
	t.Run(`Given a pruning done on two trees,
	when it is logged,
	then the command carries both trees`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withWorks)

		resp := e.post(t, "/works/new", url.Values{
			"trees": {balconyPomegranate.ID.String(), smallPomegranate.ID.String()}, "kind": {"maintenance_pruning"}, "on": {"2026-12-01"},
		}, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		c, ok := e.commandsOf(app.LogWorkCmdName)[0].(app.LogWorkCmd)
		require.True(t, ok)
		require.Equal(t, []uuid.UUID{balconyPomegranate.ID, smallPomegranate.ID}, c.Input.TreeIDs)
	})
}

func TestHandler_TreeTaskTabs(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		tree        app.TreeView
		expected    []string
		notExpected []string
	}{
		{
			name: "an active tree", tree: balconyPomegranate,
			expected: []string{
				`data-tabs`, `<a class="bk-tab bk-tab-agenda" href="#schedules">`, `<a class="bk-tab bk-tab-history" href="#history">`,
				`id="schedules"`, `id="history"`, `aria-label="Feines de l&#39;arbre"`,
			},
		},
		{name: "a dead tree", tree: deadPine, expected: []string{`id="history"`}, notExpected: []string{`data-tabs`, `id="schedules"`}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when its page is requested,
		then the upcoming tasks and the history are tabs only when there are upcoming tasks`, func(t *testing.T) {
			t.Parallel()

			resp := newEnv(t, withWorks).get(t, "/trees/"+tt.tree.ID.String(), true)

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
