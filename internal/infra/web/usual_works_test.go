package web_test

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/work"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	defoliation = app.WorkTemplateView{
		ID: uuid.New(), Name: "Defoliació", Kind: "defoliation", Description: "Només en arbres molt sans.",
		FromMonth: 5, FromDay: 20, ToMonth: 7, ToDay: 31, Suggested: "2027-06-25",
	}
	shoots = app.WorkTemplateView{
		ID: uuid.New(), Name: "Retall de brots", Kind: "pinching", FromMonth: 5, FromDay: 1, ToMonth: 8, ToDay: 31, Suggested: "2027-06-30",
		PlanID: uuid.New(), PlannedOn: "2027-06-30",
	}
	yearlyPruning = app.WorkView{
		ID: uuid.New(), Trees: []app.NamedRef{pomegranateRef}, DoneTrees: []app.NamedRef{{ID: deadPine.ID, Name: deadPine.Name}},
		Kind: "defoliation", On: "2027-06-25", Planned: true, Yearly: true, YearlyOn: "2027-06-25", TemplateID: defoliation.ID,
	}
)

func withUsualWorks(o *envOptions) {
	withTrees(o)
	o.templates = []app.WorkTemplateView{defoliation, shoots}
	o.planned = []app.WorkView{yearlyPruning}
}

func TestHandler_UsualWorks(t *testing.T) {
	t.Parallel()
	tree := "/trees/" + balconyPomegranate.ID.String()
	tests := []struct {
		name        string
		path        string
		locale      string
		expected    []string
		notExpected []string
	}{
		{
			name: "the page of a tree with usual works", path: tree + "?saved=usual_planned",
			expected: []string{
				`id="usual-works"`, "Feines habituals de Magraner del balcó", "20 de maig – 31 de juliol · Defoliació", "Només en arbres molt sans.",
				`<form method="post" action="` + tree + `/usual-works" class="bk-usual-form">`, `name="template" value="` + defoliation.ID.String() + `"`,
				`name="on" value="2027-06-25"`, "Planificada per al 30/06/2027.",
				`href="/planned-works/` + shoots.PlanID.String() + `?back=tree:` + balconyPomegranate.ID.String() + `"`,
				"Feina habitual planificada. Es repetirà cada any.", "bk-yearly-chip",
			},
		},
		{
			name: "the page of a tree with usual works in English", path: tree, locale: "en",
			expected: []string{"Usual works of Magraner del balcó", "May 20 – July 31", "Planned for Jun 30, 2027."},
		},
		{name: "the page of a dead tree", path: "/trees/" + deadPine.ID.String(), notExpected: []string{`id="usual-works"`}},
		{
			name: "a yearly plan from a template", path: "/planned-works/" + yearlyPruning.ID.String(),
			expected: []string{
				`name="yearly" value="true" aria-describedby="yearly-hint" checked`, "Cada any", "Ja fet aquest any: " + deadPine.Name,
				"Feina habitual:", "<strong>Defoliació</strong>", "20 de maig – 31 de juliol",
			},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when it is requested,
		then it shows the expected content`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, withUsualWorks)
			req := newRequest(t, http.MethodGet, tt.path, nil)
			if tt.locale != "" {
				req.AddCookie(&http.Cookie{Name: "locale", Value: tt.locale})
			}
			e.logIn(req)

			resp := serve(e.handler, req)

			require.Equal(t, http.StatusOK, resp.StatusCode)
			for _, want := range tt.expected {
				require.Contains(t, resp.Body, want)
			}
			for _, unwanted := range tt.notExpected {
				require.NotContains(t, resp.Body, unwanted)
			}
		})
	}
}

func TestHandler_PlanUsualWork(t *testing.T) {
	t.Parallel()
	tree := "/trees/" + balconyPomegranate.ID.String()
	tests := []struct {
		name             string
		path             string
		form             url.Values
		err              error
		expectedStatus   int
		expectedLocation string
		expectedBody     string
	}{
		{
			name: "a usual work", path: tree + "/usual-works", form: url.Values{"template": {defoliation.ID.String()}, "on": {"2027-06-25"}},
			expectedStatus: http.StatusSeeOther, expectedLocation: tree + "?saved=usual_planned#usual-works",
		},
		{
			name: "a past date", path: tree + "/usual-works", form: url.Values{"template": {defoliation.ID.String()}, "on": {"2026-01-01"}},
			err: work.ErrInvalidDueOn, expectedStatus: http.StatusUnprocessableEntity, expectedBody: `id="usual-works"`,
		},
		{
			name: "a template of another species", path: tree + "/usual-works", form: url.Values{"template": {defoliation.ID.String()}},
			err: work.ErrTemplateNotForTree, expectedStatus: http.StatusUnprocessableEntity, expectedBody: "no és per a l&#39;espècie de l&#39;arbre",
		},
		{
			name: "an unknown template", path: tree + "/usual-works", form: url.Values{"template": {uuid.NewString()}}, err: work.ErrTemplateNotFound,
			expectedStatus: http.StatusNotFound,
		},
		{name: "an invalid template", path: tree + "/usual-works", form: url.Values{"template": {"nope"}}, expectedStatus: http.StatusNotFound},
		{name: "an unknown tree", path: "/trees/" + uuid.NewString() + "/usual-works", form: url.Values{}, expectedStatus: http.StatusNotFound},
		{
			name: "a failing command", path: tree + "/usual-works", form: url.Values{"template": {defoliation.ID.String()}}, err: errTest,
			expectedStatus: http.StatusInternalServerError,
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when it is posted,
		then it answers the expected status`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withUsualWorks(o)
				o.commandErrs[app.PlanFromTemplateCmdName] = tt.err
			})

			resp := e.post(t, tt.path, tt.form, true)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			require.Equal(t, tt.expectedLocation, resp.Header.Get("Location"))
			require.Contains(t, resp.Body, tt.expectedBody)
			if tt.expectedLocation == "" {
				return
			}
			cmd, ok := e.commandsOf(app.PlanFromTemplateCmdName)[0].(app.PlanFromTemplateCmd)
			require.True(t, ok)
			require.NotEqual(t, uuid.Nil, cmd.ID)
			require.False(t, cmd.At.IsZero())
			cmd.ID, cmd.At = uuid.Nil, time.Time{}
			require.Equal(t, app.PlanFromTemplateCmd{
				OwnerID: e.user.ID, TemplateID: defoliation.ID, TreeIDs: []uuid.UUID{balconyPomegranate.ID}, On: "2027-06-25",
			}, cmd)
		})
	}
}

func TestHandler_YearlyPlannedWork(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		form     url.Values
		expected bool
	}{
		{name: "the yearly box ticked", form: url.Values{"yearly": {"true"}}, expected: true},
		{name: "the yearly box not ticked", form: url.Values{}},
	}
	for _, tt := range tests {
		t.Run(`Given a planned work form with `+tt.name+`,
		when it is posted,
		then the command says whether it repeats every year`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, withUsualWorks)
			form := url.Values{"trees": {balconyPomegranate.ID.String()}, "kind": {"defoliation"}, "on": {"2027-06-25"}}
			for k, v := range tt.form {
				form[k] = v
			}

			resp := e.post(t, "/planned-works/"+yearlyPruning.ID.String(), form, true)

			require.Equal(t, http.StatusSeeOther, resp.StatusCode)
			cmd, ok := e.commandsOf(app.UpdatePlannedWorkCmdName)[0].(app.UpdatePlannedWorkCmd)
			require.True(t, ok)
			require.Equal(t, tt.expected, cmd.Input.Yearly)
		})
	}
}

func TestHandler_UsualWorksAlert(t *testing.T) {
	t.Parallel()
	t.Run(`Given an alert of usual works to plan,
	when the alerts page is requested,
	then it links to the usual works page of the tree`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			o.alerts = app.AlertsView{Today: "2026-12-04", Active: []app.AlertView{{
				Kind: "usual_works", Fingerprint: "usual_works:t", SubjectID: balconyPomegranate.ID, Name: "Magraner del balcó", Count: 2, Since: "2026-12-01",
			}}}
		})

		resp := e.get(t, "/alerts", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `href="/trees/`+balconyPomegranate.ID.String()+`/usual-works">Magraner del balcó té feines habituals per planificar (2)</a>`)
		require.Contains(t, resp.Body, "bi-arrow-repeat")
	})
}

func TestHandler_UsualWorksPage(t *testing.T) {
	t.Parallel()
	declined := app.WorkTemplateView{ID: uuid.New(), Name: "Mekiri", Kind: "candle_removal", FromMonth: 6, FromDay: 15, ToMonth: 7, ToDay: 15, Declined: true}
	joining := app.WorkTemplateView{
		ID: uuid.New(), Name: "Mekaki", Kind: "pinching", FromMonth: 9, FromDay: 1, ToMonth: 10, ToDay: 31, Suggested: "2027-09-30", JoinOn: "2027-09-15",
	}
	tests := []struct {
		name        string
		templates   []app.WorkTemplateView
		path        string
		status      int
		expected    []string
		notExpected []string
	}{
		{
			name: "templates to plan, planned and declined", templates: []app.WorkTemplateView{defoliation, shoots, declined, joining},
			path: "/trees/" + balconyPomegranate.ID.String() + "/usual-works", status: http.StatusOK,
			expected: []string{
				"Feines habituals de Magraner del balcó", `<form method="post" action="/trees/` + balconyPomegranate.ID.String() + `/usual-works/answer"`,
				`name="plan" value="` + defoliation.ID.String() + `" id="plan-` + defoliation.ID.String() + `" checked>`,
				`name="on-` + defoliation.ID.String() + `" value="2027-06-25">`, `<input type="hidden" name="on-` + joining.ID.String() + `" value="2027-09-30">`,
				"Ja la tens planificada per a altres arbres el 15/09/2027", "Planifica les marcades", "No, gràcies",
			},
			notExpected: []string{"Retall de brots", "Mekiri"},
		},
		{
			name: "nothing left to plan", templates: []app.WorkTemplateView{shoots, declined},
			path: "/trees/" + balconyPomegranate.ID.String() + "/usual-works", status: http.StatusOK,
			expected: []string{"No queda cap feina habitual per planificar"}, notExpected: []string{"usual-works/answer"},
		},
		{name: "a dead tree", path: "/trees/" + deadPine.ID.String() + "/usual-works", status: http.StatusSeeOther},
		{name: "an unknown tree", path: "/trees/" + uuid.NewString() + "/usual-works", status: http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the usual works page is requested,
		then it shows the expected content`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withTrees(o)
				o.templates = tt.templates
			})

			resp := e.get(t, tt.path, true)

			require.Equal(t, tt.status, resp.StatusCode)
			for _, want := range tt.expected {
				require.Contains(t, resp.Body, want)
			}
			for _, unwanted := range tt.notExpected {
				require.NotContains(t, resp.Body, unwanted)
			}
		})
	}
}

func TestHandler_AnswerUsualWorks(t *testing.T) {
	t.Parallel()
	tree := "/trees/" + balconyPomegranate.ID.String()
	other := uuid.New()
	offered := url.Values{"offered": {defoliation.ID.String(), other.String()}, "on-" + defoliation.ID.String(): {"2027-06-25"}}
	with := func(extra url.Values) url.Values {
		form := url.Values{}
		for k, v := range offered {
			form[k] = v
		}
		for k, v := range extra {
			form[k] = v
		}
		return form
	}
	tests := []struct {
		name             string
		form             url.Values
		err              error
		expectedStatus   int
		expectedLocation string
		expectedCmd      *app.AnswerUsualWorksCmd
	}{
		{
			name: "one ticked and one not", form: with(url.Values{"plan": {defoliation.ID.String()}, "answer": {"plan"}}),
			expectedStatus: http.StatusSeeOther, expectedLocation: tree + "?saved=usual_answered#usual-works",
			expectedCmd: &app.AnswerUsualWorksCmd{
				TreeID: balconyPomegranate.ID, Plan: []app.UsualWorkChoice{{TemplateID: defoliation.ID, On: "2027-06-25"}}, Decline: []uuid.UUID{other},
			},
		},
		{
			name: "no, thanks with a ticked one", form: with(url.Values{"plan": {defoliation.ID.String()}, "answer": {"decline"}}),
			expectedStatus: http.StatusSeeOther, expectedLocation: tree + "?saved=usual_declined#usual-works",
			expectedCmd: &app.AnswerUsualWorksCmd{TreeID: balconyPomegranate.ID, Decline: []uuid.UUID{defoliation.ID, other}},
		},
		{
			name: "a past date", form: with(url.Values{"plan": {defoliation.ID.String()}, "answer": {"plan"}}), err: work.ErrInvalidDueOn,
			expectedStatus: http.StatusUnprocessableEntity,
		},
		{name: "an unknown template", form: with(url.Values{"answer": {"plan"}}), err: work.ErrTemplateNotFound, expectedStatus: http.StatusNotFound},
		{name: "an invalid template", form: url.Values{"offered": {"nope"}}, expectedStatus: http.StatusNotFound},
		{name: "a failing command", form: with(url.Values{"answer": {"decline"}}), err: errTest, expectedStatus: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the answer is posted,
		then it answers the expected status`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withUsualWorks(o)
				o.commandErrs[app.AnswerUsualWorksCmdName] = tt.err
			})

			resp := e.post(t, tree+"/usual-works/answer", tt.form, true)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			require.Equal(t, tt.expectedLocation, resp.Header.Get("Location"))
			if tt.expectedCmd == nil {
				return
			}
			cmd, ok := e.commandsOf(app.AnswerUsualWorksCmdName)[0].(app.AnswerUsualWorksCmd)
			require.True(t, ok)
			require.False(t, cmd.At.IsZero())
			tt.expectedCmd.OwnerID, tt.expectedCmd.At = e.user.ID, cmd.At
			require.Equal(t, *tt.expectedCmd, cmd)
		})
	}
}
