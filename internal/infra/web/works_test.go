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
	doneTransplant = app.WorkView{ID: uuid.New(), Tree: pomegranateRef, Kind: "transplant", On: "2026-03-20", Notes: "Akadama and pumice."}
	donePruning    = app.WorkView{ID: uuid.New(), Tree: app.NamedRef{ID: deadPine.ID, Name: deadPine.Name}, Kind: "maintenance_pruning", On: "2026-11-02"}
	plannedPruning = app.WorkView{ID: uuid.New(), Tree: pomegranateRef, Kind: "structural_pruning", On: "2027-02-15", Notes: "Before the buds open.", Planned: true}
	overdueWiring  = app.WorkView{ID: uuid.New(), Tree: pomegranateRef, Kind: "wiring_off", On: "2026-01-10", Planned: true}
)

func withWorks(o *envOptions) {
	withTrees(o)
	o.works = []app.WorkView{donePruning, doneTransplant}
	o.planned = []app.WorkView{overdueWiring, plannedPruning}
}

func TestHandler_WorksPage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		path        string
		expected    []string
		notExpected []string
	}{
		{
			name: "every work", path: "/works?saved=logged",
			expected: []string{
				"S&#39;ha registrat el treball.", "2 treballs", "Novembre de 2026", "Març de 2026", "Poda de manteniment", "Trasplantament",
				"Akadama and pumice.", `href="/works/` + doneTransplant.ID.String() + `"`, `class="bk-tab bk-tab-works active"`,
			},
		},
		{
			name: "a kind filter", path: "/works?kind=transplant",
			expected:    []string{"1 treballs", `<option value="transplant" selected>`},
			notExpected: []string{"Poda de manteniment</a>"},
		},
		{name: "an unknown kind", path: "/works?kind=watering", expected: []string{"2 treballs"}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the works page is requested,
		then it lists the works grouped by month`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, withWorks)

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

	t.Run(`Given no works,
	when the works page is requested,
	then it says there are none yet`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withTrees).get(t, "/works", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "Encara no has registrat cap treball.")
	})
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
				"Registra un treball", `<option value="` + balconyPomegranate.ID.String() + `" selected>`, deadPine.Name,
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
	form := url.Values{"tree": {tree}, "kind": {"transplant"}, "on": {"2026-12-01"}, "notes": {"Bigger pot"}}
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
			expectedLocation: "/trees/" + tree + "?saved=logged#works",
			check: func(t *testing.T, cmd any) {
				t.Helper()
				c, ok := cmd.(app.LogWorkCmd)
				require.True(t, ok)
				require.Equal(t, app.WorkInput{TreeID: balconyPomegranate.ID, Kind: "transplant", On: "2026-12-01", Notes: "Bigger pot"}, c.Input)
			},
		},
		{name: "a work logged from the works page", path: "/works/new", form: form, cmdName: app.LogWorkCmdName, expectedLocation: "/works?saved=logged"},
		{
			name: "a work planned from the agenda", path: "/planned-works/new", form: withBack("agenda"), cmdName: app.PlanWorkCmdName,
			expectedLocation: "/schedules?saved=planned",
		},
		{
			name: "an edited work", path: "/works/" + doneTransplant.ID.String(), form: form, cmdName: app.UpdateWorkCmdName,
			expectedLocation: "/works?saved=updated",
			check: func(t *testing.T, cmd any) {
				t.Helper()
				c, ok := cmd.(app.UpdateWorkCmd)
				require.True(t, ok)
				require.Equal(t, doneTransplant.ID, c.ID)
			},
		},
		{
			name: "a deleted work", path: "/works/" + doneTransplant.ID.String() + "/delete", form: url.Values{"back": {"tree:" + tree}},
			cmdName: app.DeleteWorkCmdName, expectedLocation: "/trees/" + tree + "?saved=deleted#works",
		},
		{
			name: "an edited planned work", path: "/planned-works/" + plannedPruning.ID.String(), form: withBack("agenda"),
			cmdName: app.UpdatePlannedWorkCmdName, expectedLocation: "/schedules?saved=planned_updated",
		},
		{
			name: "a planned work done from the agenda", path: "/planned-works/" + plannedPruning.ID.String() + "/done",
			form: url.Values{"back": {"agenda"}, "done_on": {"2026-12-01"}}, cmdName: app.DoPlannedWorkCmdName, expectedLocation: "/schedules?saved=work_done",
			check: func(t *testing.T, cmd any) {
				t.Helper()
				c, ok := cmd.(app.DoPlannedWorkCmd)
				require.True(t, ok)
				require.Equal(t, plannedPruning.ID, c.ID)
				require.Equal(t, "2026-12-01", c.DoneOn)
				require.NotEqual(t, uuid.Nil, c.WorkID)
			},
		},
		{
			name: "a planned work done from its page", path: "/planned-works/" + plannedPruning.ID.String() + "/done",
			form: url.Values{"done_on": {"2026-12-01"}}, cmdName: app.DoPlannedWorkCmdName, expectedLocation: "/trees/" + tree + "?saved=work_done#works",
		},
		{
			name: "a planned work postponed from home", path: "/planned-works/" + plannedPruning.ID.String() + "/postpone",
			form: url.Values{"back": {"home"}, "to": {"2027-02-16"}}, cmdName: app.PostponePlannedWorkCmdName, expectedLocation: "/?saved=work_postponed",
		},
		{
			name: "a deleted planned work", path: "/planned-works/" + plannedPruning.ID.String() + "/delete", form: url.Values{},
			cmdName: app.DeletePlannedWorkCmdName, expectedLocation: "/schedules?saved=planned_deleted",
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

			resp := e.post(t, tt.path, url.Values{"tree": {balconyPomegranate.ID.String()}, "kind": {"other"}, "on": {"2026-12-01"}}, true)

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
		require.Contains(t, resp.Body, `id="works"`)
		require.Contains(t, resp.Body, "Planificats")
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

		resp := newEnv(t, withWorks).get(t, "/schedules?saved=work_done", true)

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
				{On: "2026-12-01", WorkID: donePruning.ID, WorkKind: "maintenance_pruning", Tree: donePruning.Tree},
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
