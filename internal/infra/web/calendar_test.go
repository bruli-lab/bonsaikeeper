package web_test

import (
	"html"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	copperID      = uuid.MustParse("c0c0c0c0-0000-4000-8000-000000000001")
	doneEntryID   = uuid.MustParse("c0c0c0c0-0000-4000-8000-000000000002")
	copperProduct = app.ProductDoses{{ID: copperID, Name: "Re-cobre", Brand: "Massó", Type: "fungicide", Dose: "3 ml/L"}}
)

func twoProducts(t *testing.T) func(o *envOptions) {
	t.Helper()
	return func(o *envOptions) {
		withApplications(o)
		sulphur := scheduleView(todayID, "Sulfatodyo", dayFrom(t, 0))
		copper := scheduleView(upcomingID, "Re-cobre", dayFrom(t, 7))
		copper.Products = copperProduct
		o.schedules = []app.ScheduleView{sulphur, copper}
	}
}

func TestHandler_AgendaFilter(t *testing.T) {
	t.Parallel()
	t.Run(`Given schedules of two products,
	when the agenda is filtered by one of them,
	then it only lists its schedules and keeps the product on the calendar link`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, twoProducts(t)).get(t, "/schedules?product="+copperID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `<option value="`+copperID.String()+`" selected>Re-cobre (Massó)</option>`)
		require.Contains(t, resp.Body, `<option value="`+duaxo.ID.String()+`">Sulfatodyo (Compo)</option>`)
		require.Contains(t, resp.Body, schedulePath(upcomingID, ""))
		require.NotContains(t, resp.Body, schedulePath(todayID, ""))
		require.Contains(t, resp.Body, `href="/schedules/calendar?product=`+copperID.String()+`"`)
		require.Contains(t, resp.Body, `href="/schedules">Treu els filtres</a>`)
		require.Less(t, strings.Index(resp.Body, "Re-cobre (Massó)"), strings.Index(resp.Body, "Sulfatodyo (Compo)"))
	})

	t.Run(`Given schedules of two products,
	when the agenda is filtered by a product no schedule uses,
	then it says so`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, twoProducts(t)).get(t, "/schedules?product="+uuid.NewString(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "Cap programació porta aquest producte.")
		require.NotContains(t, resp.Body, "bk-schedule-group")
	})

	t.Run(`Given schedules,
	when the agenda is requested without a filter,
	then it lists all of them and links the calendar without a product`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, twoProducts(t)).get(t, "/schedules", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, schedulePath(todayID, ""))
		require.Contains(t, resp.Body, schedulePath(upcomingID, ""))
		require.Contains(t, resp.Body, `<a class="bk-view" href="/schedules/calendar">`)
		require.NotContains(t, resp.Body, "Treu els filtres")
	})
}

func TestHandler_CalendarPage(t *testing.T) {
	t.Parallel()
	t.Run(`Given planned and done entries in November 2027,
	when the calendar of that month is requested with a product,
	then it asks for the whole weeks of the month and shows each entry on its day`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			twoProducts(t)(o)
			o.calendar = []app.CalendarEntry{
				{On: "2027-11-01", ApplicationID: doneEntryID, Products: copperProduct, Species: []app.NamedRef{{ID: nejikan.ID, Name: nejikan.Name}}},
				{On: "2027-11-06", Planned: true, ScheduleID: upcomingID, Products: copperProduct, Species: []app.NamedRef{{ID: nejikan.ID, Name: nejikan.Name}}},
			}
		})

		resp := e.get(t, "/schedules/calendar?month=2027-11&product="+copperID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `<h2 id="calendar-month">Novembre de 2027</h2>`)
		require.Contains(t, resp.Body, `href="/schedules/calendar?month=2027-10&amp;product=`+copperID.String()+`"`)
		require.Contains(t, resp.Body, `href="/schedules/calendar?month=2027-12&amp;product=`+copperID.String()+`"`)
		require.Contains(t, resp.Body, `<a class="bk-view" href="/schedules?product=`+copperID.String()+`">`)
		require.Contains(t, resp.Body, `<input type="hidden" name="month" value="2027-11">`)
		title := `" title="` + html.EscapeString(nejikan.Name) + `">Re-cobre</a>`
		require.Contains(t, resp.Body, `<a class="bk-calendar-entry bk-calendar-done" href="/applications/`+doneEntryID.String()+title)
		require.Contains(t, resp.Body, `<a class="bk-calendar-entry bk-calendar-planned" href="`+schedulePath(upcomingID, "")+title)
		require.Contains(t, resp.Body, `<time datetime="2027-12-05">`)
		require.Contains(t, resp.Body, `<span class="bk-calendar-weekday">dl</span> 1</time>`)
		require.Equal(t, 5, strings.Count(resp.Body, `class="bk-calendar-row" role="row"`))
		require.NotContains(t, resp.Body, "Aquest mes no hi ha res previst ni fet.")
		query, ok := e.queriesOf(app.AgendaCalendarQueryName)[0].(app.AgendaCalendarQuery)
		require.True(t, ok)
		require.Equal(t, app.AgendaCalendarQuery{OwnerID: e.user.ID, Locale: "ca", From: "2027-11-01", To: "2027-12-05", ProductID: copperID}, query)
	})

	t.Run(`Given a planned entry before today,
	when the calendar is requested without a month,
	then it shows the current month and marks the entry as overdue`, func(t *testing.T) {
		t.Parallel()
		yesterday := dayFrom(t, -1)
		e := newEnv(t, func(o *envOptions) {
			twoProducts(t)(o)
			o.calendar = []app.CalendarEntry{{On: yesterday, Planned: true, ScheduleID: todayID, Products: copperProduct}}
		})

		resp := e.get(t, "/schedules/calendar?month=soon", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `bk-calendar-entry bk-calendar-overdue`)
		require.Contains(t, resp.Body, `bk-calendar-today`)
		query, ok := e.queriesOf(app.AgendaCalendarQueryName)[0].(app.AgendaCalendarQuery)
		require.True(t, ok)
		first, err := time.Parse(time.DateOnly, todayIn(t, "Europe/Madrid")[:8]+"01")
		require.NoError(t, err)
		require.Equal(t, first.AddDate(0, 0, -((int(first.Weekday())+6)%7)).Format(time.DateOnly), query.From)
		require.Equal(t, uuid.Nil, query.ProductID)
	})

	t.Run(`Given no entries,
	when the calendar is requested,
	then it says that nothing is planned or done`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, twoProducts(t)).get(t, "/schedules/calendar?month=2027-02", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "Aquest mes no hi ha res previst ni fet.")
		require.Equal(t, 4, strings.Count(resp.Body, `class="bk-calendar-row" role="row"`))
	})

	t.Run(`Given a failing query,
	when the calendar is requested,
	then it answers Internal Server Error`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) { o.queryErr = errTest })

		resp := e.get(t, "/schedules/calendar", true)

		require.Equal(t, http.StatusInternalServerError, resp.StatusCode)
	})

	t.Run(`Given no session,
	when the calendar is requested,
	then it redirects to the login`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, nil).get(t, "/schedules/calendar", false)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	})
}

func TestHandler_ScheduleUpcoming(t *testing.T) {
	t.Parallel()
	t.Run(`Given a schedule with its next dates,
	when its page is requested,
	then it lists them and links the calendar of its month`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withApplications(o)
			v := scheduleView(upcomingID, "Re-cobre", "2027-09-11")
			v.Upcoming = []string{"2027-09-11", "2027-10-09", "2027-11-06", "2028-09-11"}
			o.schedules = []app.ScheduleView{v}
		})

		resp := e.get(t, schedulePath(upcomingID, ""), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "Properes dates")
		require.Contains(t, resp.Body, `<ol class="bk-upcoming-list"><li>11/09/2027</li><li>09/10/2027</li><li>06/11/2027</li><li>11/09/2028</li></ol>`)
		require.Contains(t, resp.Body, `<a class="bk-more" href="/schedules/calendar?month=2027-09">Mira-ho al calendari</a>`)
	})
}

func TestHandler_DoneTreePicker(t *testing.T) {
	t.Parallel()
	t.Run(`Given a schedule for trees of two species,
	when the agenda is requested,
	then its Fet opens a dialog with the trees ticked and grouped by species`, func(t *testing.T) {
		t.Parallel()
		pine := app.NamedRef{ID: uuid.New(), Name: "Pi negre"}
		v := scheduleView(upcomingID, "Re-cobre", dayFrom(t, 0))
		v.Species = append(v.Species, app.NamedRef{ID: kotobuki.ID, Name: kotobuki.Name})
		v.Trees = append(v.Trees, pine)
		v.TreeGroups = append(v.TreeGroups, app.TreeGroup{Species: app.NamedRef{ID: kotobuki.ID, Name: kotobuki.Name}, Trees: []app.NamedRef{pine}})
		e := newEnv(t, func(o *envOptions) {
			withApplications(o)
			o.schedules = []app.ScheduleView{v}
		})

		resp := e.get(t, "/schedules", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		dialog := "done-dialog-" + upcomingID.String()
		require.Contains(t, resp.Body, `href="`+schedulePath(upcomingID, "")+`#actions-title" data-dialog-open="`+dialog+`"`)
		require.Contains(t, resp.Body, `<dialog class="bk-dialog" id="`+dialog+`"`)
		require.Contains(t, resp.Body, "Quins arbres l&#39;han rebut?")
		require.Contains(t, resp.Body, `<input type="hidden" name="trees_listed" value="true">`)
		prefix := "dialog-" + upcomingID.String()
		require.Contains(t, resp.Body, `id="`+prefix+`-species-`+kotobuki.ID.String()+`" data-check-group checked>`)
		for _, tr := range v.Trees {
			require.Contains(t, resp.Body, `name="trees" id="`+prefix+`-tree-`+tr.ID.String()+`" value="`+tr.ID.String()+`" checked>`)
		}
		require.Less(t, strings.Index(resp.Body, html.EscapeString(nejikan.Name)+"</label>"), strings.Index(resp.Body, "Pi negre</label>"))
	})

	t.Run(`Given a schedule for a single tree,
	when the agenda is requested,
	then its Fet posts straight away without a dialog`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withApplications(o)
			o.schedules = []app.ScheduleView{scheduleView(upcomingID, "Re-cobre", dayFrom(t, 0))}
		})

		resp := e.get(t, "/schedules", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `<form method="post" action="`+schedulePath(upcomingID, "/done")+`">`)
		require.NotContains(t, resp.Body, `id="done-dialog-`)
		require.NotContains(t, resp.Body, "data-dialog-open")
	})
}

func TestHandler_TreeCalendar(t *testing.T) {
	t.Parallel()
	t.Run(`Given an active tree with a planned work in November 2027,
	when its page is requested for that month,
	then it shows a calendar tab with the entries of the tree and month links that come back to it`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			withTrees(o)
			o.calendar = []app.CalendarEntry{
				{On: "2027-11-06", Planned: true, WorkID: upcomingID, WorkKind: "transplant", Tree: app.NamedRef{ID: balconyPomegranate.ID, Name: balconyPomegranate.Name}},
			}
		})

		resp := e.get(t, treePath("?month=2027-11"), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `<a class="bk-tab bk-tab-calendar" href="#calendar">`)
		require.Contains(t, resp.Body, `id="calendar"`)
		require.Contains(t, resp.Body, `<h2 id="calendar-month">Novembre de 2027</h2>`)
		require.Contains(t, resp.Body, `href="`+treePath("?month=2027-10#calendar")+`"`)
		require.Contains(t, resp.Body, `href="`+treePath("?month=2027-12#calendar")+`"`)
		require.Contains(t, resp.Body, `bk-calendar-work" href="/planned-works/`+upcomingID.String()+`" title="">`)
		require.NotContains(t, resp.Body, `· `+balconyPomegranate.Name+`</a>`)
		query, ok := e.queriesOf(app.AgendaCalendarQueryName)[0].(app.AgendaCalendarQuery)
		require.True(t, ok)
		require.Equal(t, app.AgendaCalendarQuery{OwnerID: e.user.ID, Locale: "ca", From: "2027-11-01", To: "2027-12-05", TreeID: balconyPomegranate.ID}, query)
	})

	t.Run(`Given a dead tree,
	when its page is requested,
	then it shows no calendar`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, withTrees)

		resp := e.get(t, "/trees/"+deadPine.ID.String(), true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.NotContains(t, resp.Body, `href="#calendar"`)
		require.Empty(t, e.queriesOf(app.AgendaCalendarQueryName))
	})
}
