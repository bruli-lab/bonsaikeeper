package web_test

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/rule"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	smallPomegranateRef = app.NamedRef{ID: smallPomegranate.ID, Name: smallPomegranate.Name}
	afterPruning        = app.RuleView{
		ID: uuid.New(), Trigger: "pruning", Title: "Després de podar el magraner", Species: []app.NamedRef{{ID: nejikan.ID, Name: nejikan.Name}},
		Months: []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}, Method: "spray", Notes: "On the cuts.",
		Products: app.ProductDoses{{ID: duaxo.ID, Name: "Duaxo", Dose: "5 ml/L"}}, Trees: []app.NamedRef{pomegranateRef, smallPomegranateRef},
	}
	afterTransplant = app.RuleView{
		ID: uuid.New(), Trigger: "transplant", AllSpecies: true, Notes: "Two weeks in the shade.", Trees: []app.NamedRef{pomegranateRef, smallPomegranateRef},
	}
	pineRule = app.RuleView{
		ID: uuid.New(), Trigger: "candle_removal", Species: []app.NamedRef{{ID: kotobuki.ID, Name: kotobuki.Name}}, Method: "spray",
		Products: app.ProductDoses{{ID: duaxo.ID, Name: "Duaxo"}},
	}
)

func withRules(o *envOptions) {
	withApplications(o)
	o.species = []app.SpeciesView{nejikan, kotobuki}
	o.rules = []app.RuleView{afterPruning, pineRule, afterTransplant}
	o.planned = []app.WorkView{plannedPruning}
	o.ruleAdvice = app.ApplicationAdviceView{
		Clashes: []app.ClashView{{
			On: "2027-03-10", Rotation: "copper", OtherID: sprayed.ID, Application: true, OtherOn: "2027-03-08", OtherRotation: "sulphur",
			OtherProducts: "Sulfatodyo", Trees: []app.NamedRef{pomegranateRef}, MarginDays: 7,
		}},
		Years: []app.YearCountView{{Tree: pomegranateRef, Product: app.NamedRef{ID: duaxo.ID, Name: "Duaxo"}, Year: 2027, Done: 3, Limit: 4}},
	}
}

func TestHandler_RulesPages(t *testing.T) {
	t.Parallel()
	pruning, small := afterPruning.ID.String(), smallPomegranate.ID.String()
	tests := []struct {
		name        string
		path        string
		locale      string
		status      int
		expected    []string
		notExpected []string
	}{
		{
			name: "the rules", path: "/rules?saved=created",
			expected: []string{
				"Regla creada.", `id="rules-pruning"`, `id="rules-transplant"`, "Sense arbres ara", "Descandelat", "Després de podar el magraner",
				"<strong>Duaxo</strong> 5 ml/L", `href="/applications/new?rule=` + pruning + `"`, `href="/rules" aria-current="page"`,
			},
			notExpected: []string{"rule=" + afterTransplant.ID.String(), "rule=" + pineRule.ID.String()},
		},
		{name: "the rules in English", path: "/rules", locale: "en", expected: []string{"What to do when…", "Apply it now", "No trees now"}},
		{name: "the rules of a trigger", path: "/rules?trigger=transplant", expected: []string{"Two weeks in the shade."}, notExpected: []string{"Després de podar"}},
		{name: "the form of a new rule", path: "/rules/new?trigger=hail", expected: []string{`value="hail" selected`, "Altres espècies", `name="months" value="12"`}},
		{
			name: "a rule", path: "/rules/" + pruning,
			expected: []string{
				`value="Després de podar el magraner"`, `value="` + nejikan.ID.String() + `" checked`, `value="5 ml/L"`, `action="/rules/` + pruning + `/delete"`,
			},
		},
		{name: "an unknown rule", path: "/rules/" + uuid.NewString(), status: http.StatusNotFound},
		{name: "a broken rule id", path: "/rules/nope", status: http.StatusNotFound},
		{
			name: "the offer after pruning one tree", path: "/rules/after?kind=structural_pruning&tree=" + small + "&back=tree:" + small,
			expected: []string{
				"Treball registrat: Poda d&#39;estructura.", `href="/applications/new?rule=` + pruning + `&amp;tree=` + small + `"`, `href="/trees/` + small + `#history"`,
			},
			notExpected: []string{"Two weeks in the shade."},
		},
		{name: "the offer without trees", path: "/rules/after?kind=structural_pruning", status: http.StatusNotFound},
		{name: "the offer of an unknown work", path: "/rules/after?kind=dig&tree=" + small, status: http.StatusNotFound},
		{
			name: "the application of a rule", path: "/applications/new?rule=" + pruning,
			expected: []string{
				"Segons la regla:", `name="rule" value="` + pruning + `"`, `value="` + small + `" checked`, `value="` + balconyPomegranate.ID.String() + `" checked`,
				"Xoca amb la rotació", "Coure i Sofre: cal deixar-hi 7 dies.", "amb aquesta, Duaxo: 3 de 4 aplicacions el 2027", "On the cuts.",
			},
			notExpected: []string{`name="species"`, "data-repeat "},
		},
		{
			name: "the application of a rule for one tree", path: "/applications/new?rule=" + pruning + "&tree=" + small,
			expected:    []string{`value="` + small + `" checked`, `value="` + balconyPomegranate.ID.String() + `"`},
			notExpected: []string{`value="` + balconyPomegranate.ID.String() + `" checked`},
		},
		{name: "the application of an unknown rule", path: "/applications/new?rule=" + uuid.NewString(), status: http.StatusNotFound},
		{
			name: "the page of a tree", path: "/trees/" + balconyPomegranate.ID.String(),
			expected: []string{`id="rules"`, "Two weeks in the shade.", `href="/applications/new?rule=` + pruning + `&amp;tree=` + balconyPomegranate.ID.String() + `"`},
		},
		{name: "the page of a dead tree", path: "/trees/" + deadPine.ID.String(), notExpected: []string{`id="rules"`}},
		{
			name: "the agenda", path: "/schedules", expected: []string{"Aquest mes, si cal…", "Després de podar el magraner</a>: Duaxo"},
			notExpected: []string{"Two weeks in the shade."},
		},
		{name: "the agenda of a product", path: "/schedules?product=" + duaxo.ID.String(), notExpected: []string{"Aquest mes, si cal…"}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when it is requested,
		then it shows the expected content`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, withRules)
			req := newRequest(t, http.MethodGet, tt.path, nil)
			if tt.locale != "" {
				req.AddCookie(&http.Cookie{Name: "locale", Value: tt.locale})
			}
			e.logIn(req)

			resp := serve(e.handler, req)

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

func TestHandler_SaveRule(t *testing.T) {
	t.Parallel()
	form := url.Values{
		"trigger": {"hail"}, "title": {"Pedregada"}, "species": {nejikan.ID.String()}, "months": {"4", "5"}, "product": {duaxo.ID.String()}, "dose": {"5 ml/L"},
		"method": {"spray"}, "notes": {"Soon."},
	}
	input := app.RuleInput{
		Trigger: "hail", Title: "Pedregada", SpeciesIDs: []uuid.UUID{nejikan.ID}, Months: []int{4, 5},
		Products: []app.ProductDoseInput{{ProductID: duaxo.ID, Dose: "5 ml/L"}}, Method: "spray", Notes: "Soon.",
	}
	existing := "/rules/" + afterPruning.ID.String()
	tests := []struct {
		name, path, command string
		err                 error
		status              int
		location, body      string
	}{
		{name: "a new rule", path: "/rules/new", command: app.CreateRuleCmdName, status: http.StatusSeeOther, location: "/rules?saved=created"},
		{
			name: "a new rule without a trigger", path: "/rules/new", command: app.CreateRuleCmdName, err: rule.ErrInvalidTrigger,
			status: http.StatusUnprocessableEntity, body: "Tria quan s&#39;aplica la regla.",
		},
		{name: "an edited rule", path: existing, command: app.UpdateRuleCmdName, status: http.StatusSeeOther, location: "/rules?saved=updated"},
		{name: "the rule of someone else", path: existing, command: app.UpdateRuleCmdName, err: rule.ErrNotFound, status: http.StatusNotFound},
		{name: "a broken id", path: "/rules/nope", status: http.StatusNotFound},
		{name: "a deleted rule", path: existing + "/delete", command: app.DeleteRuleCmdName, status: http.StatusSeeOther, location: "/rules?saved=deleted"},
		{name: "deleting an unknown rule", path: existing + "/delete", command: app.DeleteRuleCmdName, err: rule.ErrNotFound, status: http.StatusNotFound},
		{name: "a failing delete", path: existing + "/delete", command: app.DeleteRuleCmdName, err: errTest, status: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when it is posted,
		then it runs the command and answers as expected`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withRules(o)
				o.commandErrs[tt.command] = tt.err
			})

			resp := e.post(t, tt.path, form, true)

			require.Equal(t, tt.status, resp.StatusCode)
			require.Equal(t, tt.location, resp.Header.Get("Location"))
			require.Contains(t, resp.Body, tt.body)
			if tt.command == app.CreateRuleCmdName {
				cmd, ok := e.commandsOf(tt.command)[0].(app.CreateRuleCmd)
				require.True(t, ok)
				require.Equal(t, input, cmd.Input)
				require.Equal(t, e.user.ID, cmd.OwnerID)
			}
		})
	}
}

func TestHandler_ApplyRule(t *testing.T) {
	t.Parallel()
	form := func(change func(f url.Values)) url.Values {
		f := url.Values{
			"rule": {afterPruning.ID.String()}, "applied_on": {"2027-03-10"}, "method": {"spray"}, "product": {duaxo.ID.String()}, "dose": {"5 ml/L"},
			"trees": {smallPomegranate.ID.String()},
		}
		change(f)
		return f
	}
	tests := []struct {
		name          string
		form          url.Values
		err           error
		status        int
		expectedTrees []uuid.UUID
		body          string
	}{
		{name: "one tree", form: form(func(url.Values) {}), status: http.StatusSeeOther, expectedTrees: []uuid.UUID{smallPomegranate.ID}},
		{
			name: "no trees", form: form(func(f url.Values) { f.Del("trees") }), err: care.ErrInvalidTrees, status: http.StatusUnprocessableEntity,
			expectedTrees: []uuid.UUID{}, body: "Segons la regla:",
		},
		{name: "a rule that is gone", form: form(func(f url.Values) { f.Set("rule", uuid.NewString()) }), status: http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(`Given the application of a rule for `+tt.name+`,
		when it is posted,
		then it logs it only for the ticked trees or shows the form again`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withRules(o)
				o.commandErrs[app.LogApplicationCmdName] = tt.err
			})

			resp := e.post(t, "/applications/new", tt.form, true)

			require.Equal(t, tt.status, resp.StatusCode)
			require.Contains(t, resp.Body, tt.body)
			cmds := e.commandsOf(app.LogApplicationCmdName)
			if tt.expectedTrees == nil {
				require.Empty(t, cmds)
				return
			}
			cmd, ok := cmds[0].(app.LogApplicationCmd)
			require.True(t, ok)
			require.Equal(t, tt.expectedTrees, cmd.TreeIDs)
		})
	}
}

func TestHandler_RulesAfterWork(t *testing.T) {
	t.Parallel()
	today := todayIn(t, "Europe/Madrid")
	day, err := time.Parse(time.DateOnly, today)
	require.NoError(t, err)
	balcony, small := balconyPomegranate.ID.String(), smallPomegranate.ID.String()
	log := func(kind, on string) url.Values {
		return url.Values{"trees": {small}, "kind": {kind}, "on": {on}, "back": {"tree:" + small}}
	}
	offer := "/rules/after?back=tree%3A" + small + "&kind=maintenance_pruning&tree=" + small
	plan := "/planned-works/" + plannedPruning.ID.String() + "/done"
	tests := []struct {
		name, path string
		form       url.Values
		location   string
	}{
		{name: "a pruning", path: "/works/new", form: log("maintenance_pruning", today), location: offer},
		{name: "a pruning a week ago", path: "/works/new", form: log("maintenance_pruning", day.AddDate(0, 0, -7).Format(time.DateOnly)), location: offer},
		{
			name: "a pruning eight days ago", path: "/works/new", form: log("maintenance_pruning", day.AddDate(0, 0, -8).Format(time.DateOnly)),
			location: "/trees/" + small + "?saved=work_logged#history",
		},
		{name: "a wiring", path: "/works/new", form: log("wiring_on", today), location: "/trees/" + small + "?saved=work_logged#history"},
		{
			name: "a planned pruning done from the agenda", path: plan, form: url.Values{"back": {"agenda"}},
			location: "/rules/after?back=agenda&kind=structural_pruning&tree=" + balcony,
		},
		{
			name: "a planned pruning done from its page", path: plan, form: url.Values{"done_on": {today}},
			location: "/rules/after?back=tree%3A" + balcony + "&kind=structural_pruning&tree=" + balcony,
		},
	}
	for _, tt := range tests {
		t.Run(`Given rules for pruning and `+tt.name+`,
		when it is logged,
		then it offers the rules only when one applies`, func(t *testing.T) {
			t.Parallel()

			resp := newEnv(t, withRules).post(t, tt.path, tt.form, true)

			require.Equal(t, http.StatusSeeOther, resp.StatusCode)
			require.Equal(t, tt.location, resp.Header.Get("Location"))
		})
	}
}
