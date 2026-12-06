package web_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	feedingPlanID = uuid.New()
	calciumBottle = uuid.New()
	feedBottle    = uuid.New()
	feedApplied   = uuid.New()
)

func feedingPlan(t *testing.T) app.FeedingPlanView {
	t.Helper()
	calcium := app.ProductDoses{{ID: bioRend.ID, Name: "Bio-Rend", Dose: "43 ml"}}
	feed := app.ProductDoses{{ID: duaxo.ID, Name: "Duaxo", Dose: "8 ml"}, {ID: nettle.ID, Name: "Purí d'ortiga", Dose: "5,4 g"}}
	trees := []app.NamedRef{{ID: balconyPomegranate.ID, Name: balconyPomegranate.Name}, {ID: smallPomegranate.ID, Name: smallPomegranate.Name}}
	species := []app.NamedRef{{ID: nejikan.ID, Name: nejikan.Name}}
	return app.FeedingPlanView{
		ID: feedingPlanID, Name: "Adob", PrepDay: 1, BottleMl: 450, Year: 2027, PrevYear: 2026, NextYear: 2028,
		Bottles: []app.FeedingBottleView{
			{ID: feedBottle, Products: feed, Weeks: []int{1, 3}, WeeksText: "1, 3", Recipe: &app.RecipeView{BottleMl: 450, WaterMl: 442, Items: []app.RecipeItemView{
				{Name: "Duaxo", Amount: 8, Unit: "ml"}, {Name: "Purí d'ortiga", Amount: 5.4, Unit: "g"},
			}}},
			{ID: calciumBottle, Products: calcium, Weeks: []int{2, 4}, WeeksText: "2, 4", Notes: "Alone, without fertiliser."},
		},
		Weeks: []app.PlanWeekView{
			{Year: 2027, Week: 1, From: dayFrom(t, -14), To: dayFrom(t, -8), On: dayFrom(t, -14), BottleID: feedBottle, Products: feed, State: "done", ApplicationID: feedApplied},
			{Year: 2027, Week: 2, From: dayFrom(t, -7), To: dayFrom(t, -1), On: dayFrom(t, -7), BottleID: calciumBottle, Products: calcium, State: "skipped"},
			{Year: 2027, Week: 3, From: dayFrom(t, 0), To: dayFrom(t, 6), On: dayFrom(t, 0), BottleID: feedBottle, Products: feed, State: "pending", Current: true},
			{Year: 2027, Week: 4, From: dayFrom(t, 7), To: dayFrom(t, 13), On: dayFrom(t, 7), BottleID: calciumBottle, Products: calcium, State: "pending"},
		},
		Agenda: &app.ScheduleView{
			ID: feedingPlanID, Products: feed, Method: "bottle", Species: species, Trees: trees,
			TreeGroups: []app.TreeGroup{{Species: species[0], Trees: trees}}, Unit: app.UnitPlan, NextOn: dayFrom(t, 0), DueOn: dayFrom(t, 0),
			Recipe: &app.RecipeView{BottleMl: 450, WaterMl: 442}, Plan: &app.PlanRef{ID: feedingPlanID, Name: "Adob", Year: 2027, Week: 3},
		},
		DoneWeeks: 2, TotalWeeks: 4,
	}
}

func withPlan(t *testing.T) func(o *envOptions) {
	t.Helper()
	plan := feedingPlan(t)
	return func(o *envOptions) {
		withApplications(o)
		o.plans = []app.FeedingPlanView{plan}
	}
}

func planPath(suffix string) string { return "/plans/" + feedingPlanID.String() + suffix }

func TestHandler_PlanOnAgenda(t *testing.T) {
	t.Parallel()
	t.Run(`Given a feeding plan whose third week is due today,
	when the agenda, the home page, the calendar and the tree are requested,
	then the bottle shows like a planned application whose buttons act on the plan week`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withPlan(t))

		body := e.get(t, "/schedules", true).Body
		require.Contains(t, body, `href="/plans"`)
		require.Contains(t, body, `<a class="bk-application-title" href="`+planPath("")+`">Duaxo + Purí d&#39;ortiga</a>`)
		require.Contains(t, body, "Adob · setmana 3")
		require.Contains(t, body, `action="`+planPath("/postpone")+`"`)
		require.Contains(t, body, `<input type="hidden" name="year" value="2027"><input type="hidden" name="week" value="3">`)
		require.Contains(t, body, `href="`+planPath("#actions-title")+`" data-dialog-open="done-dialog-`+feedingPlanID.String()+`"`)
		require.Contains(t, body, "Ampolla de 450 ml")
		require.Contains(t, body, "Ampolla setmanal")
		require.Contains(t, e.get(t, "/", true).Body, planPath("/postpone"))
		require.Equal(t, http.StatusOK, e.get(t, "/schedules/calendar", true).StatusCode)
		require.Contains(t, e.get(t, "/trees/"+balconyPomegranate.ID.String(), true).Body, planPath("/postpone"))
		require.NotContains(t, e.get(t, "/trees/"+deadPine.ID.String(), true).Body, planPath("/postpone"))
	})
}

func TestHandler_PlansPages(t *testing.T) {
	t.Parallel()
	t.Run(`Given a feeding plan,
	when the plans and the plan are requested,
	then they show its progress, its weeks and its bottles with the actions`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withPlan(t))

		list := e.get(t, "/plans", true)
		plan := e.get(t, planPath("?saved=done"), true)

		require.Equal(t, http.StatusOK, list.StatusCode)
		require.Contains(t, list.Body, `<a class="bk-application-title" href="`+planPath("")+`">Adob</a>`)
		require.Contains(t, list.Body, "Es prepara el dilluns · 2 ampolles")
		require.Equal(t, http.StatusOK, plan.StatusCode)
		require.Contains(t, plan.Body, "Ampolla apuntada a l&#39;historial.")
		require.Contains(t, plan.Body, `<h2 id="actions-title">Setmana 3</h2>`)
		require.Contains(t, plan.Body, "Es prepara cada dilluns.")
		require.Contains(t, plan.Body, "Setmanes del 2027")
		require.Contains(t, plan.Body, "2 de 4 setmanes fetes")
		require.Contains(t, plan.Body, `href="`+planPath("?year=2026#weeks-title")+`"`)
		require.Contains(t, plan.Body, `href="`+planPath("?year=2028#weeks-title")+`"`)
		require.Contains(t, plan.Body, `<input type="hidden" name="paused" value="true">`)
		require.Contains(t, plan.Body, `<option value="1" selected>dilluns</option>`)
		require.Contains(t, plan.Body, `<a href="/applications/`+feedApplied.String()+`">`)
		require.Contains(t, plan.Body, `action="`+planPath("/weeks/2027/2/restore")+`"`)
		require.Contains(t, plan.Body, `action="`+planPath("/weeks/2027/4/skip")+`"`)
		require.Contains(t, plan.Body, "bk-plan-week-current")
		require.Contains(t, plan.Body, `href="`+planPath("/bottles/new?from="+calciumBottle.String())+`"`)
		require.Contains(t, plan.Body, "Setmanes 2, 4")
		require.Contains(t, plan.Body, "Alone, without fertiliser.")
		require.Contains(t, plan.Body, "Aigua: <strong>442 ml</strong>")
		require.Contains(t, plan.Body, `name="name" value="Adob"`)
		require.Contains(t, plan.Body, `name="bottle_ml" value="450"`)
		require.Contains(t, plan.Body, "L&#39;ampolla va a tots els arbres actius (ara 2).")
		require.NotContains(t, plan.Body, `name="species"`)
		require.Equal(t, http.StatusNotFound, e.get(t, "/plans/"+uuid.NewString(), true).StatusCode)
		require.Equal(t, http.StatusNotFound, e.get(t, "/plans/nope", true).StatusCode)
		query, ok := e.queriesOf(app.FindFeedingPlanQueryName)[0].(app.FindFeedingPlanQuery)
		require.True(t, ok)
		require.Zero(t, query.Year)
		e.get(t, planPath("?year=2028"), true)
		query, ok = e.queriesOf(app.FindFeedingPlanQueryName)[2].(app.FindFeedingPlanQuery)
		require.True(t, ok)
		require.Equal(t, 2028, query.Year)
	})

	t.Run(`Given no feeding plans,
	when the new plan form is requested,
	then it proposes a name, Monday and a bottle of 450 ml for every active tree`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withApplications)

		list := e.get(t, "/plans", true)
		form := e.get(t, "/plans/new", true)

		require.Contains(t, list.Body, "Encara no tens cap pla d&#39;adob.")
		require.Equal(t, http.StatusOK, form.StatusCode)
		require.Contains(t, form.Body, `name="name" value="Adob"`)
		require.Contains(t, form.Body, `<option value="1" selected>dilluns</option>`)
		require.Contains(t, form.Body, `<option value="0">diumenge</option>`)
		require.Contains(t, form.Body, `name="bottle_ml" value="450"`)
		require.Contains(t, form.Body, "L&#39;ampolla va a tots els arbres actius (ara 2).")
		require.Contains(t, form.Body, `action="/plans/new"`)
	})
}

func TestHandler_PlanCommands(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		path     string
		form     url.Values
		errs     map[string]error
		status   int
		location string
		body     string
		check    func(t *testing.T, e *env)
	}{
		{
			name: "a new plan", path: "/plans/new", status: http.StatusSeeOther,
			form: url.Values{"name": {"Adob"}, "prep_day": {"6"}, "bottle_ml": {"450"}},
			check: func(t *testing.T, e *env) {
				t.Helper()
				cmd, ok := e.commandsOf(app.CreateFeedingPlanCmdName)[0].(app.CreateFeedingPlanCmd)
				require.True(t, ok)
				require.Equal(t, app.PlanInput{Name: "Adob", PrepDay: "6", BottleMl: "450"}, cmd.Input)
			},
		},
		{
			name: "a plan without name", path: "/plans/new", form: url.Values{"bottle_ml": {"450"}}, status: http.StatusUnprocessableEntity,
			errs: map[string]error{app.CreateFeedingPlanCmdName: care.ErrInvalidPlanName}, body: "Posa un nom al pla",
		},
		{
			name: "a plan update", path: planPath(""), form: url.Values{"name": {"Adob"}, "prep_day": {"0"}, "bottle_ml": {"500"}},
			status: http.StatusSeeOther, location: planPath("?saved=updated"),
		},
		{
			name: "a bottle too small for its products", path: planPath(""), form: url.Values{"name": {"Adob"}, "bottle_ml": {"40"}},
			errs:   map[string]error{app.UpdateFeedingPlanCmdName: care.BottleOverflowError{LiquidMl: 43, BottleMl: 40}},
			status: http.StatusUnprocessableEntity, body: "els productes líquids sumen 43 ml i l&#39;ampolla és de 40 ml",
		},
		{name: "a deleted plan", path: planPath("/delete"), status: http.StatusSeeOther, location: "/plans?saved=deleted"},
		{
			name: "the week done from the agenda", path: planPath("/done"), status: http.StatusSeeOther, location: "/schedules?saved=done",
			form: url.Values{"back": {"agenda"}, "year": {"2027"}, "week": {"3"}, "done_on": {"2027-05-03"}, "trees_listed": {"true"}, "trees": {balconyPomegranate.ID.String()}},
			check: func(t *testing.T, e *env) {
				t.Helper()
				cmd, ok := e.commandsOf(app.DoFeedingWeekCmdName)[0].(app.DoFeedingWeekCmd)
				require.True(t, ok)
				require.Equal(t, 2027, cmd.Year)
				require.Equal(t, 3, cmd.Week)
				require.Equal(t, "2027-05-03", cmd.DoneOn)
				require.Equal(t, []uuid.UUID{balconyPomegranate.ID}, cmd.TreeIDs)
			},
		},
		{
			name: "the week done from the tree", path: planPath("/done"), status: http.StatusSeeOther,
			form: url.Values{"back": {"tree:" + balconyPomegranate.ID.String()}, "week": {"3"}}, location: "/trees/" + balconyPomegranate.ID.String() + "?saved=done",
		},
		{
			name: "a week done twice", path: planPath("/done"), form: url.Values{"week": {"3"}}, errs: map[string]error{app.DoFeedingWeekCmdName: care.ErrWeekNotPending},
			status: http.StatusUnprocessableEntity, body: "Aquesta setmana ja no està pendent.",
		},
		{
			name: "the week postponed", path: planPath("/postpone"), form: url.Values{"year": {"2027"}, "week": {"3"}, "to": {"2027-05-04"}}, status: http.StatusSeeOther,
			location: planPath("?saved=postponed"),
			check: func(t *testing.T, e *env) {
				t.Helper()
				cmd, ok := e.commandsOf(app.PostponeFeedingWeekCmdName)[0].(app.PostponeFeedingWeekCmd)
				require.True(t, ok)
				require.Equal(t, "2027-05-04", cmd.To)
				require.Equal(t, 2027, cmd.Year)
			},
		},
		{
			name: "a week skipped", path: planPath("/weeks/2027/4/skip"), status: http.StatusSeeOther, location: planPath("?saved=skipped"),
			check: func(t *testing.T, e *env) {
				t.Helper()
				cmd, ok := e.commandsOf(app.SkipFeedingWeekCmdName)[0].(app.SkipFeedingWeekCmd)
				require.True(t, ok)
				require.Equal(t, app.SkipFeedingWeekCmd{PlanID: feedingPlanID, OwnerID: cmd.OwnerID, Year: 2027, Week: 4, Skip: true, At: cmd.At}, cmd)
			},
		},
		{name: "a week restored", path: planPath("/weeks/2027/2/restore"), status: http.StatusSeeOther, location: planPath("?saved=restored")},
		{
			name: "the plan paused", path: planPath("/pause"), form: url.Values{"paused": {"true"}}, status: http.StatusSeeOther, location: planPath("?saved=paused"),
			check: func(t *testing.T, e *env) {
				t.Helper()
				cmd, ok := e.commandsOf(app.PauseFeedingPlanCmdName)[0].(app.PauseFeedingPlanCmd)
				require.True(t, ok)
				require.True(t, cmd.Paused)
			},
		},
		{name: "the plan resumed", path: planPath("/pause"), form: url.Values{"paused": {"false"}}, status: http.StatusSeeOther, location: planPath("?saved=resumed")},
		{name: "a year out of the plan", path: planPath("/done"), form: url.Values{"year": {"1990"}, "week": {"3"}}, status: http.StatusNotFound},
		{name: "a bottle deleted", path: planPath("/bottles/" + calciumBottle.String() + "/delete"), status: http.StatusSeeOther, location: planPath("?saved=bottle_deleted")},
		{name: "an invalid bottle deleted", path: planPath("/bottles/nope/delete"), status: http.StatusNotFound},
		{
			name: "a missing bottle deleted", path: planPath("/bottles/" + uuid.NewString() + "/delete"), status: http.StatusNotFound,
			errs: map[string]error{app.DeleteFeedingBottleCmdName: care.ErrBottleNotFound},
		},
		{name: "a missing plan", path: "/plans/" + uuid.NewString() + "/done", status: http.StatusNotFound},
		{
			name: "a new bottle", path: planPath("/bottles/new"), status: http.StatusSeeOther, location: planPath("?saved=bottle_saved#bottles"),
			form: url.Values{"product": {bioRend.ID.String()}, "dose": {"43 ml"}, "weeks": {"5", "8", "9"}, "notes": {"Alone."}},
			check: func(t *testing.T, e *env) {
				t.Helper()
				cmd, ok := e.commandsOf(app.SaveFeedingBottleCmdName)[0].(app.SaveFeedingBottleCmd)
				require.True(t, ok)
				require.NotEqual(t, uuid.Nil, cmd.BottleID)
				require.Equal(t, app.BottleInput{Products: []app.ProductDoseInput{{ProductID: bioRend.ID, Dose: "43 ml"}}, Weeks: "5, 8, 9", Notes: "Alone."}, cmd.Input)
			},
		},
		{
			name: "a bottle edited", path: planPath("/bottles/" + calciumBottle.String()), status: http.StatusSeeOther,
			form: url.Values{"product": {bioRend.ID.String()}, "dose": {"43 ml"}, "weeks": {"2"}},
			check: func(t *testing.T, e *env) {
				t.Helper()
				cmd, ok := e.commandsOf(app.SaveFeedingBottleCmdName)[0].(app.SaveFeedingBottleCmd)
				require.True(t, ok)
				require.Equal(t, calciumBottle, cmd.BottleID)
			},
		},
		{name: "a missing bottle edited", path: planPath("/bottles/" + uuid.NewString()), status: http.StatusNotFound},
		{
			name: "a bottle on a taken week", path: planPath("/bottles/new"), form: url.Values{"product": {bioRend.ID.String()}, "dose": {"43 ml"}, "weeks": {"3"}},
			errs:   map[string]error{app.SaveFeedingBottleCmdName: care.WeekTakenError{Week: 3}},
			status: http.StatusUnprocessableEntity, body: "La setmana 3 ja té una altra ampolla.",
		},
		{
			name: "a bottle with a dose per litre", path: planPath("/bottles/new"),
			form:   url.Values{"product": {bioRend.ID.String()}, "dose": {"4 ml/L"}, "weeks": {"5"}, "year": {"2027"}},
			errs:   map[string]error{app.SaveFeedingBottleCmdName: care.ErrInvalidAmount},
			status: http.StatusUnprocessableEntity, body: `value="5" checked`,
		},
	}
	for _, tt := range tests {
		t.Run(`Given a feeding plan and `+tt.name+`,
		when the form is posted,
		then it answers as expected`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withPlan(t)(o)
				for name, err := range tt.errs {
					o.commandErrs[name] = err
				}
			})
			form := tt.form
			if form == nil {
				form = url.Values{}
			}

			resp := e.post(t, tt.path, form, true)

			require.Equal(t, tt.status, resp.StatusCode, resp.Body)
			if tt.location != "" {
				require.Equal(t, tt.location, resp.Header.Get("Location"))
			}
			if tt.body != "" {
				require.Contains(t, resp.Body, tt.body)
			}
			if tt.check != nil {
				tt.check(t, e)
			}
		})
	}
}

func TestHandler_BottleForm(t *testing.T) {
	t.Parallel()
	t.Run(`Given a feeding plan with a calcium bottle,
	when a new bottle is cloned from it and the calcium bottle is opened,
	then both show the weeks of 2027 by month, the clone has the products and no weeks, and the weeks of the other bottle are taken`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withPlan(t))

		clone := e.get(t, planPath("/bottles/new?from="+calciumBottle.String()), true)
		edit := e.get(t, planPath("/bottles/"+calciumBottle.String()), true)

		require.Equal(t, http.StatusOK, clone.StatusCode)
		require.Contains(t, clone.Body, `value="43 ml"`)
		require.NotContains(t, clone.Body, ` checked`)
		require.Contains(t, clone.Body, `action="`+planPath("/bottles/new")+`"`)
		require.Contains(t, clone.Body, `name="bottle_ml" value="450" data-bottle-ml`)
		require.Contains(t, clone.Body, `<h3 class="bk-week-month-name">Gener de 2027</h3>`)
		require.Contains(t, clone.Body, `<span class="bk-week-number">S1</span>
                        <span class="bk-week-dates">28/12 – 03/01</span>`)
		require.Contains(t, clone.Body, `<span class="bk-week-number">S25</span>
                        <span class="bk-week-dates">14/06 – 20/06</span>`)
		require.Contains(t, clone.Body, `<span class="bk-week-dates">Només els anys de 53 setmanes</span>`)
		require.Contains(t, clone.Body, `value="1" disabled>`)
		require.Contains(t, clone.Body, `<span class="bk-week-owner">Duaxo &#43; Purí d&#39;ortiga</span>`)
		require.Contains(t, clone.Body, `href="?year=2028&amp;from=`+calciumBottle.String()+`"`)
		require.Contains(t, edit.Body, `value="2" checked>`)
		require.Contains(t, edit.Body, `value="4" checked>`)
		require.Contains(t, edit.Body, `value="3" disabled>`)
		require.NotContains(t, edit.Body, `<span class="bk-week-owner">Bio-Rend</span>`)
		require.Equal(t, http.StatusNotFound, e.get(t, planPath("/bottles/new?from="+uuid.NewString()), true).StatusCode)
		require.Equal(t, http.StatusNotFound, e.get(t, planPath("/bottles/"+uuid.NewString()), true).StatusCode)
	})

	t.Run(`Given the application form,
	when it is requested,
	then the weekly bottle is a method with its own volume and recipe`, func(t *testing.T) {
		t.Parallel()

		body := newEnv(t, withApplications).get(t, "/applications/new", true).Body

		require.Contains(t, body, `<option value="bottle">Ampolla setmanal</option>`)
		require.Contains(t, body, `name="bottle_ml" value="450"`)
		require.Contains(t, body, `data-bottle hidden`)
	})
}
