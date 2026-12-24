package web_test

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/health"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func withAdvice(t *testing.T) func(o *envOptions) {
	t.Helper()
	return func(o *envOptions) {
		withTreatment(t)(o)
		trees := []app.NamedRef{{ID: balconyPomegranate.ID, Name: balconyPomegranate.Name}}
		o.advice = app.CaseAdviceView{
			Check: app.SpeciesCheckView{Trees: []app.NamedRef{{ID: deadPine.ID, Name: "Pi del costat"}}},
			Clashes: []app.ClashView{
				{
					StepID: stepID, On: "2026-12-08", Rotation: "copper", OtherID: overdueID, OtherOn: "2026-12-05", OtherRotation: "sulphur",
					OtherProducts: "Sulfatodyo", Trees: trees, MarginDays: 7,
				},
				{StepID: stepID, On: "2026-12-08", Rotation: "copper", OtherID: stepID, Mixed: true, OtherOn: "2026-12-08", OtherRotation: "oil", Trees: trees},
			},
			Years: []app.YearCountView{{Tree: trees[0], Product: app.NamedRef{Name: "Duaxo"}, Year: 2026, Done: 3, Planned: 2, Limit: 4, Over: true}},
		}
	}
}

func TestHandler_CaseAdvice(t *testing.T) {
	t.Parallel()
	t.Run(`Given an open case with trees to check, clashes and a yearly count,
	when its page is requested,
	then it shows the three suggestions`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withAdvice(t)).get(t, "/health/"+openCase.ID.String()+"?saved=check", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "T&#39;ho recordarem a l&#39;agenda.")
		require.Contains(t, resp.Body, `<a href="/trees/`+deadPine.ID.String()+`">Pi del costat</a>`)
		require.Contains(t, resp.Body, `action="/health/`+openCase.ID.String()+`/species-check"`)
		require.Contains(t, resp.Body, `<a href="/schedules/`+overdueID.String()+`">Sulfatodyo (05/12/2026)</a>`)
		require.Contains(t, resp.Body, "Coure i Sofre: cal deixar-hi 7 dies.")
		require.Contains(t, resp.Body, "Coure i Oli van barrejats a la mateixa aplicació.")
		require.Contains(t, resp.Body, "Duaxo, 3 de 4 aplicacions el 2026 i 2 de programades · <strong>Passa del límit</strong>")
	})

	t.Run(`Given the reminder of the check pending or done,
	when the page of the case is requested,
	then it tells the date and does not offer it again`, func(t *testing.T) {
		t.Parallel()
		memo := uuid.New()
		pending := newEnv(t, func(o *envOptions) {
			withAdvice(t)(o)
			o.advice.Check.MemoID, o.advice.Check.DueOn = memo, "2026-12-31"
		}).get(t, "/health/"+openCase.ID.String(), true)
		done := newEnv(t, func(o *envOptions) {
			withAdvice(t)(o)
			o.advice.Check.DoneOn = "2026-12-30"
		}).get(t, "/health/"+openCase.ID.String(), true)

		require.Contains(t, pending.Body, `<a href="/reminders/`+memo.String()+`">T&#39;ho recordarem el 31/12/2026</a>`)
		require.NotContains(t, pending.Body, "/species-check\"")
		require.Contains(t, done.Body, "Ho vas mirar el 30/12/2026")
		require.NotContains(t, done.Body, "/species-check\"")
	})

	t.Run(`Given a closed case,
	when its page is requested,
	then no advice is asked for`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withAdvice(t))

		resp := e.get(t, "/health/"+closedCase.ID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Empty(t, e.queriesOf(app.CaseAdviceQueryName))
	})

	t.Run(`Given a step that clashes,
	when the page of the step is requested,
	then it shows its clashes`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withAdvice(t)).get(t, "/schedules/"+stepID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "Xoca amb la rotació")
	})
}

func openedCaseQueries(answer func(context.Context, cqs.Query) (any, error)) func(context.Context, cqs.Query) (any, error) {
	return func(ctx context.Context, query cqs.Query) (any, error) {
		if _, ok := query.(app.FindCaseQuery); ok {
			return openCase, nil
		}
		return answer(ctx, query)
	}
}

func TestHandler_SpeciesCheck(t *testing.T) {
	t.Parallel()
	form := func(values url.Values) url.Values {
		values.Set("trees", balconyPomegranate.ID.String())
		values.Set("noticed_on", "2026-11-28")
		values.Set("certainty", "suspected")
		values.Set("kind", "unknown")
		return values
	}
	t.Run(`Given the new case form,
	when it is requested,
	then the reminder to check the other trees is ticked`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, withHealth).get(t, "/health/new", true)

		require.Contains(t, resp.Body, `name="check_species" id="check-species" value="true" checked`)
	})

	t.Run(`Given the box ticked, unticked or a reminder that fails,
	when the case is opened,
	then the case is always opened and the reminder is planned only when ticked`, func(t *testing.T) {
		t.Parallel()
		answer := func(commandErrs map[string]error) *env {
			e := newEnv(t, func(o *envOptions) {
				withHealth(o)
				o.commandErrs = commandErrs
			})
			handle := e.queries.HandleFunc
			e.queries.HandleFunc = openedCaseQueries(handle)
			return e
		}
		ticked, unticked, failing := answer(map[string]error{}), answer(map[string]error{}), answer(map[string]error{app.PlanSpeciesCheckCmdName: errTest})

		for _, e := range []*env{ticked, failing} {
			resp := e.post(t, "/health/new", form(url.Values{"check_species": {"true"}}), true)
			require.Equal(t, http.StatusSeeOther, resp.StatusCode)
			require.Contains(t, resp.Header.Get("Location"), "?saved=opened")
			require.Len(t, e.commandsOf(app.PlanSpeciesCheckCmdName), 1)
			cmd, ok := e.commandsOf(app.PlanSpeciesCheckCmdName)[0].(app.PlanSpeciesCheckCmd)
			require.True(t, ok)
			require.Equal(t, "Mira si altres arbres tenen: Oïdi", cmd.Title)
			require.Equal(t, e.user.ID, cmd.OwnerID)
		}
		resp := unticked.post(t, "/health/new", form(url.Values{}), true)
		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Empty(t, unticked.commandsOf(app.PlanSpeciesCheckCmdName))
	})

	tests := []struct {
		name             string
		id               string
		err              error
		expectedStatus   int
		expectedLocation string
	}{
		{
			name: "an open case", id: openCase.ID.String(), expectedStatus: http.StatusSeeOther,
			expectedLocation: "/health/" + openCase.ID.String() + "?saved=check#species-check",
		},
		{
			name: "a closed case", id: closedCase.ID.String(), err: health.ErrCaseClosed, expectedStatus: http.StatusSeeOther,
			expectedLocation: "/health/" + closedCase.ID.String(),
		},
		{name: "an unknown case", id: uuid.NewString(), expectedStatus: http.StatusNotFound},
		{name: "a broken id", id: "nope", expectedStatus: http.StatusNotFound},
		{name: "a failing command", id: openCase.ID.String(), err: errTest, expectedStatus: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the reminder is asked for,
		then it goes back to the case or answers with the error`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				withHealth(o)
				o.commandErrs = map[string]error{app.PlanSpeciesCheckCmdName: tt.err}
			})

			resp := e.post(t, "/health/"+tt.id+"/species-check", url.Values{}, true)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			require.Equal(t, tt.expectedLocation, resp.Header.Get("Location"))
		})
	}
}
