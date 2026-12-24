package web_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/rule"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	sulphurRef = app.NamedRef{ID: uuid.New(), Name: "Sulfatodyo"}
	heatRule   = app.RuleView{
		ID: uuid.New(), Trigger: "heat", Title: "Més de 30 °C", AllSpecies: true, Method: "spray", Products: app.ProductDoses{{ID: duaxo.ID, Name: "Duaxo", Dose: "5 g/L"}},
		Trees: []app.NamedRef{pomegranateRef, smallPomegranateRef}, Replaces: sulphurRef,
	}
	mildewRule = app.RuleView{
		ID: uuid.New(), Trigger: "disease", Title: "Oïdi al magraner", AllSpecies: true, Method: "spray", Notes: "Repeat in two weeks.",
		Products: app.ProductDoses{{ID: duaxo.ID, Name: "Duaxo", Dose: "5 ml/L"}}, Trees: []app.NamedRef{pomegranateRef, smallPomegranateRef},
		Problem: app.NamedRef{ID: powderyMildew.ID, Name: powderyMildew.Name},
	}
	replacedPlan = app.ReplacedScheduleView{
		ID: uuid.New(), Products: app.ProductDoses{{ID: sulphurRef.ID, Name: sulphurRef.Name}}, DueOn: "2027-07-12",
		Trees: []app.NamedRef{pomegranateRef, smallPomegranateRef},
	}
)

func withRuleActions(o *envOptions) {
	withRules(o)
	o.rules = []app.RuleView{heatRule, mildewRule}
	o.cases = []app.CaseView{openCase, closedCase}
	o.problems = []app.ProblemView{powderyMildew, ownProblem}
	o.replaced = []app.ReplacedScheduleView{replacedPlan}
	o.ruleAdvice = app.ApplicationAdviceView{Clashes: []app.ClashView{{
		On: "2027-07-10", Rotation: "copper", OtherID: replacedPlan.ID, OtherOn: "2027-07-12", OtherRotation: "sulphur", OtherProducts: "Sulfatodyo",
		Trees: []app.NamedRef{pomegranateRef}, MarginDays: 7,
	}}}
}

func TestHandler_RuleActionPages(t *testing.T) {
	t.Parallel()
	heat, mildew, small := heatRule.ID.String(), mildewRule.ID.String(), smallPomegranate.ID.String()
	schedule, caseID := replacedPlan.ID.String(), openCase.ID.String()
	partly := func(o *envOptions) {
		v := replacedPlan
		v.Left = []app.NamedRef{smallPomegranateRef}
		o.replaced = []app.ReplacedScheduleView{v}
	}
	tests := []struct {
		name        string
		path        string
		change      func(o *envOptions)
		status      int
		expected    []string
		notExpected []string
	}{
		{
			name: "the rules", path: "/rules",
			expected: []string{"En lloc de Sulfatodyo", `href="/problems/` + powderyMildew.ID.String() + `"`, `href="/health/new?rule=` + mildew + `"`},
			notExpected: []string{
				`href="/health/new?rule=` + heat,
			},
		},
		{name: "a rule that replaces a product", path: "/rules/" + heat, expected: []string{`id="replaces"`, "data-rule-problem"}},
		{name: "a disease rule", path: "/rules/" + mildew, expected: []string{`<option value="` + powderyMildew.ID.String() + `" selected>Oïdi`}},
		{
			name: "an application that covers the scheduled one", path: "/applications/new?rule=" + heat,
			expected:    []string{"Omet Sulfatodyo del 12/07/2027", `name="skip" id="skip-` + schedule + `" value="` + schedule + `" checked aria`, `data-replaced-left hidden`},
			notExpected: []string{"Xoca amb la rotació"},
		},
		{
			name: "an application that covers it only partly", path: "/applications/new?rule=" + heat, change: partly,
			expected: []string{
				`data-replaced-skip hidden`, "No s&#39;omet Sulfatodyo del 12/07/2027", `href="/schedules/` + schedule + `?tree=` + small + `#actions-title"`,
				"Xoca amb la rotació",
			},
		},
		{name: "an application that replaces nothing", path: "/applications/new?rule=" + mildew, notExpected: []string{"data-replaced"}},
		{
			name: "a case from a rule", path: "/health/new?rule=" + mildew + "&tree=" + small,
			expected: []string{
				"Segons la regla:", `name="rule" value="` + mildew + `"`, `id="case-tree-` + small + `" value="` + small + `" checked`,
				`<option value="` + powderyMildew.ID.String() + `" selected>`,
			},
			notExpected: []string{`value="` + balconyPomegranate.ID.String() + `" checked`},
		},
		{name: "a case from an unknown rule", path: "/health/new?rule=" + uuid.NewString(), status: http.StatusNotFound},
		{
			name: "a step from a rule", path: "/schedules/new?case=" + caseID + "&rule=" + mildew + "&saved=opened",
			expected: []string{
				"S&#39;ha obert el cas.", "Pas omplert segons la regla.", `value="5 ml/L"`, "Repeat in two weeks.", `<option value="once" data-template="No es repeteix" selected>`,
			},
		},
		{name: "a step from an unknown rule", path: "/schedules/new?case=" + caseID + "&rule=" + uuid.NewString(), status: http.StatusNotFound},
		{
			name: "a case with the problem of a rule", path: "/health/" + caseID,
			expected:    []string{"Segons les teves regles", `href="/schedules/new?case=` + caseID + `&amp;rule=` + mildew + `"`},
			notExpected: []string{"rule=" + heat},
		},
		{
			name: "a case that already has the step", path: "/health/" + caseID,
			change: func(o *envOptions) {
				step := scheduleView(uuid.New(), "Duaxo", dayFrom(t, 1))
				step.CaseID = openCase.ID
				o.schedules = []app.ScheduleView{step}
			},
			notExpected: []string{"Segons les teves regles"},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when it is requested,
		then it shows the expected content`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withRuleActions(o)
				if tt.change != nil {
					tt.change(o)
				}
			})

			resp := e.get(t, tt.path, true)

			require.Equal(t, max(tt.status, http.StatusOK), resp.StatusCode)
			for _, want := range tt.expected {
				require.Contains(t, resp.Body, want)
			}
			for _, unwanted := range tt.notExpected {
				require.NotContains(t, resp.Body, unwanted)
			}
		})
	}
}

func TestHandler_ApplyReplacingRule(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		skip     []string
		err      error
		status   int
		location string
		expected []uuid.UUID
		body     string
	}{
		{
			name: "skipping it", skip: []string{replacedPlan.ID.String()}, status: http.StatusSeeOther, location: "/applications?saved=logged_skipped",
			expected: []uuid.UUID{replacedPlan.ID},
		},
		{name: "keeping it", status: http.StatusSeeOther, location: "/applications?saved=logged", expected: []uuid.UUID{}},
		{
			name: "skipping one that is no longer covered", skip: []string{replacedPlan.ID.String()}, err: care.ErrCannotSkip, status: http.StatusUnprocessableEntity,
			expected: []uuid.UUID{replacedPlan.ID}, body: "ja no es pot ometre",
		},
	}
	for _, tt := range tests {
		t.Run(`Given the application of a rule instead of a scheduled one, `+tt.name+`,
		when it is posted,
		then it logs it with the chosen skips or shows the form again`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withRuleActions(o)
				o.commandErrs[app.LogApplicationCmdName] = tt.err
			})

			resp := e.post(t, "/applications/new", url.Values{
				"rule": {heatRule.ID.String()}, "applied_on": {"2027-07-10"}, "method": {"spray"}, "product": {duaxo.ID.String()}, "dose": {"5 g/L"},
				"trees": {balconyPomegranate.ID.String(), smallPomegranate.ID.String()}, "skip": tt.skip,
			}, true)

			require.Equal(t, tt.status, resp.StatusCode)
			require.Equal(t, tt.location, resp.Header.Get("Location"))
			require.Contains(t, resp.Body, tt.body)
			cmd, ok := e.commandsOf(app.LogApplicationCmdName)[0].(app.LogApplicationCmd)
			require.True(t, ok)
			require.Equal(t, tt.expected, cmd.SkipIDs)
			require.Equal(t, sulphurRef.ID, cmd.ReplacesID)
		})
	}
}

func TestHandler_OpenCaseFromRule(t *testing.T) {
	t.Parallel()
	bare := mildewRule
	bare.ID, bare.Products = uuid.New(), nil
	tests := []struct {
		name, rule string
		status     int
		location   string
	}{
		{
			name: "with products", rule: mildewRule.ID.String(), status: http.StatusSeeOther,
			location: `^/schedules/new\?case=[0-9a-f-]{36}&rule=` + mildewRule.ID.String() + `&saved=opened$`,
		},
		{name: "without products", rule: bare.ID.String(), status: http.StatusSeeOther, location: `^/health/[0-9a-f-]{36}\?saved=opened$`},
		{name: "that is gone", rule: uuid.NewString(), status: http.StatusNotFound, location: `^$`},
	}
	for _, tt := range tests {
		t.Run(`Given a disease rule `+tt.name+`,
		when a case is opened from it,
		then it goes on to the first step only if there is something to apply`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withRuleActions(o)
				o.rules = append(o.rules, bare)
			})

			resp := e.post(t, "/health/new", url.Values{
				"rule": {tt.rule}, "trees": {balconyPomegranate.ID.String()}, "noticed_on": {"2026-12-01"}, "problem": {powderyMildew.ID.String()}, "certainty": {"suspected"},
			}, true)

			require.Equal(t, tt.status, resp.StatusCode)
			require.Regexp(t, tt.location, resp.Header.Get("Location"))
		})
	}
}

func TestHandler_SkipSchedule(t *testing.T) {
	t.Parallel()
	due := dayFrom(t, -1)
	weekly := scheduleView(uuid.New(), "Sulfatodyo", due)
	once := scheduleView(uuid.New(), "Duaxo", due)
	once.Unit = "once"
	step := scheduleView(uuid.New(), "Duaxo", due)
	step.CaseID = openCase.ID
	schedules := []app.ScheduleView{weekly, once, step}
	tests := []struct {
		name     string
		id       uuid.UUID
		back     string
		err      error
		status   int
		location string
	}{
		{name: "from the agenda", id: weekly.ID, back: "agenda", status: http.StatusSeeOther, location: "/schedules?saved=skipped"},
		{name: "from the home page", id: weekly.ID, back: "home", status: http.StatusSeeOther, location: "/?saved=skipped"},
		{name: "from its case", id: step.ID, back: "case", status: http.StatusSeeOther, location: "/health/" + openCase.ID.String() + "?saved=skipped#treatment"},
		{name: "twice", id: weekly.ID, back: "agenda", err: care.ErrReminderOutdated, status: http.StatusSeeOther, location: "/schedules"},
		{name: "that is unknown", id: uuid.New(), status: http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(`Given a schedule skipped `+tt.name+`,
		when it is posted,
		then it runs the command for the date it showed and goes back`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withRuleActions(o)
				o.schedules = schedules
				o.commandErrs[app.SkipScheduleCmdName] = tt.err
			})

			resp := e.post(t, schedulePath(tt.id, "/skip"), url.Values{"back": {tt.back}, "due": {due}}, true)

			require.Equal(t, tt.status, resp.StatusCode)
			require.Equal(t, tt.location, resp.Header.Get("Location"))
			if tt.status == http.StatusNotFound {
				return
			}
			cmd, ok := e.commandsOf(app.SkipScheduleCmdName)[0].(app.SkipScheduleCmd)
			require.True(t, ok)
			require.Equal(t, due, cmd.ExpectedDueOn)
		})
	}

	t.Run(`Given a repeating schedule and a one-off,
	when the agenda is requested,
	then both can be skipped and only the one-off asks first`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withApplications(o)
			o.schedules = schedules
		})

		body := e.get(t, "/schedules?saved=skipped", true).Body

		require.Contains(t, body, "S&#39;ha omès aquesta vegada.")
		require.Contains(t, body, `action="`+schedulePath(weekly.ID, "/skip")+`">`)
		require.Contains(t, body, `action="`+schedulePath(once.ID, "/skip")+`" data-confirm="No es repeteix`)
	})
	t.Run(`Given a link with some trees of a schedule,
	when its page is requested,
	then only those are ticked`, func(t *testing.T) {
		t.Parallel()
		both := weekly
		both.Trees = []app.NamedRef{pomegranateRef, smallPomegranateRef}
		both.TreeGroups = []app.TreeGroup{{Species: weekly.TreeGroups[0].Species, Trees: both.Trees}}
		e := newEnv(t, func(o *envOptions) {
			withApplications(o)
			o.schedules = []app.ScheduleView{both}
		})
		small, balcony := smallPomegranate.ID.String(), balconyPomegranate.ID.String()

		body := e.get(t, schedulePath(both.ID, "?tree="+small), true).Body

		require.Contains(t, body, `id="done-tree-`+small+`" value="`+small+`" checked`)
		require.NotContains(t, body, `id="done-tree-`+balcony+`" value="`+balcony+`" checked`)
	})
	t.Run(`Given a rule that replaces its own product,
	when it is posted,
	then the form explains it`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withRuleActions(o)
			o.commandErrs[app.CreateRuleCmdName] = rule.ErrInvalidReplaced
		})

		resp := e.post(t, "/rules/new", url.Values{"trigger": {"disease"}, "replaces": {duaxo.ID.String()}, "problem": {powderyMildew.ID.String()}}, true)

		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		require.Contains(t, resp.Body, "del que substitueix.")
		cmd, ok := e.commandsOf(app.CreateRuleCmdName)[0].(app.CreateRuleCmd)
		require.True(t, ok)
		require.Equal(t, duaxo.ID, cmd.Input.ReplacesID)
		require.Equal(t, powderyMildew.ID, cmd.Input.ProblemID)
	})
}
