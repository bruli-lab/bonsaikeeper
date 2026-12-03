package web_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func withDashboard(t *testing.T) func(o *envOptions) {
	t.Helper()
	overdue, today, upcoming, paused := agenda(t)
	thisWeek := scheduleView(uuid.New(), "Aliette", dayFrom(t, 6))
	nextWeek := scheduleView(uuid.New(), "Topas", dayFrom(t, 7))
	coverID := uuid.New()
	covered := balconyPomegranate
	covered.CoverID = coverID
	return func(o *envOptions) {
		withApplications(o)
		o.schedules = []app.ScheduleView{overdue, today, thisWeek, nextWeek, upcoming, paused}
		o.dashboard = app.DashboardView{
			Trees: []app.TreeCareView{{Tree: smallPomegranate}, {Tree: covered, LastCare: &sprayed}},
			Photos: []app.DashboardPhotoView{{
				PhotoView: app.PhotoView{ID: coverID, TreeID: balconyPomegranate.ID, TakenOn: "2026-05-10", ThumbWidth: 400, ThumbHeight: 300},
				Tree:      balconyPomegranate.Name,
			}},
		}
	}
}

func coverOf(t *testing.T, body string) string {
	t.Helper()
	_, photos, found := strings.Cut(body, `id="latest-photos"`)
	require.True(t, found)
	_, rest, found := strings.Cut(photos, `<img src="/photos/`)
	require.True(t, found)
	id, _, _ := strings.Cut(rest, "/")
	return id
}

func TestHandler_Home(t *testing.T) {
	t.Parallel()
	t.Run(`Given schedules, trees and photos,
	when the home page is requested,
	then it shows the week, the last care of each tree and the latest photos`, func(t *testing.T) {
		t.Parallel()
		overdue, today, upcoming, paused := agenda(t)
		e := newEnv(t, withDashboard(t))

		resp := e.get(t, "/?saved=postponed", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		body := resp.Body
		require.Contains(t, body, "S&#39;ha ajornat")
		require.Contains(t, body, "Aplicacions pendents per avui: 2")
		require.Contains(t, body, `<h2 id="week-title">Aquesta setmana <span class="bk-count">3</span></h2>`)
		require.Contains(t, body, schedulePath(overdue.ID, ""))
		require.Contains(t, body, schedulePath(today.ID, "/done"))
		require.Contains(t, body, "Aliette")
		require.NotContains(t, body, "Topas")
		require.NotContains(t, body, schedulePath(upcoming.ID, ""))
		require.NotContains(t, body, schedulePath(paused.ID, ""))
		require.Equal(t, 6, strings.Count(body, `<input type="hidden" name="back" value="home">`))
		require.Contains(t, body, "Última cura de cada arbre")
		_, lastCare, found := strings.Cut(body, `id="last-care"`)
		require.True(t, found)
		require.Less(t, strings.Index(lastCare, smallPomegranate.Name), strings.Index(lastCare, balconyPomegranate.Name))
		require.Contains(t, body, "Cap cura registrada")
		require.Contains(t, body, `<time datetime="2026-11-28">28/11/2026</time> · Duaxo`)
		require.Contains(t, body, `<img class="bk-tree-thumb" src="/photos/`+coverOf(t, body)+`/thumb"`)
		require.Equal(t, 1, strings.Count(lastCare, `bk-tree-thumb`))
		require.Contains(t, body, "Últimes fotos")
		require.Contains(t, body, `<a class="bk-photo" href="/trees/`+balconyPomegranate.ID.String()+`/photos/`)
		require.Contains(t, body, `<span>Magraner del balcó</span><span>10/05/2026</span>`)
		query, ok := e.queriesOf(app.DashboardQueryName)[0].(app.DashboardQuery)
		require.True(t, ok)
		require.Equal(t, app.DashboardQuery{OwnerID: e.user.ID, Locale: "ca", Today: todayIn(t, e.user.Timezone)}, query)
	})

	t.Run(`Given an empty collection,
	when the home page is requested in English,
	then it says there is nothing this week and hides the trees and photos`, func(t *testing.T) {
		t.Parallel()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
		require.NoError(t, err)
		req.Header.Set("Accept-Language", "en")
		e := newEnv(t, nil)
		e.logIn(req)

		resp := serve(e.handler, req)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "Nothing scheduled for the next seven days.")
		require.NotContains(t, resp.Body, "Last care of each tree")
		require.NotContains(t, resp.Body, "Latest photos")
		require.NotContains(t, resp.Body, "bk-due")
	})

	t.Run(`Given a failing dashboard query,
	when the home page is requested,
	then it fails`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) { o.queryErr = errTest })

		resp := e.get(t, "/", true)

		require.Equal(t, http.StatusInternalServerError, resp.StatusCode)
	})
}

func TestHandler_HomeWeekOrder(t *testing.T) {
	t.Parallel()
	t.Run(`Given an application due in five days and a work planned for tomorrow,
	when the home page is requested,
	then the week shows the work first, in date order`, func(t *testing.T) {
		t.Parallel()
		later := scheduleView(uuid.New(), "Aliette", dayFrom(t, 5))
		pinching := app.WorkView{ID: uuid.New(), Trees: []app.NamedRef{pomegranateRef}, Kind: "pinching", On: dayFrom(t, 1), Planned: true}
		e := newEnv(t, func(o *envOptions) {
			withApplications(o)
			o.schedules = []app.ScheduleView{later}
			o.planned = []app.WorkView{pinching}
		})

		resp := e.get(t, "/", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		work := strings.Index(resp.Body, `/planned-works/`+pinching.ID.String())
		application := strings.Index(resp.Body, schedulePath(later.ID, ""))
		require.Positive(t, work)
		require.Positive(t, application)
		require.Less(t, work, application)
	})
}
