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
