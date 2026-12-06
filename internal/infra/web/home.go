package web

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
)

const weekDays = 7

type homeData struct {
	Due       int
	OpenCases int
	Saved     string
	Week      []scheduleCard
	Works     []workCard
	Memos     []memoCard
	WeekCount int
	Upcoming  []upcomingEntry
	Calendar  *calendarMonthData
	Trees     []treeCare
	Photos    []homePhoto
}

type treeCare struct {
	app.TreeView
	Cover string
	Care  *applicationCard
}

type homePhoto struct {
	app.DashboardPhotoView
	Date string
}

func (a *server) home(w http.ResponseWriter, r *http.Request) {
	views, err := a.listSchedules(r, &app.ListSchedulesQuery{})
	if err != nil {
		a.fail(w, r, "Error listing schedules", err)
		return
	}
	u, _ := currentUser(r.Context())
	locale := localizerFrom(r.Context()).Locale()
	result, err := a.opts.Queries.Handle(r.Context(), app.DashboardQuery{OwnerID: u.ID, Locale: locale, Today: userToday(r)})
	if err != nil {
		a.fail(w, r, "Error building the dashboard", err)
		return
	}
	dashboard, ok := result.(app.DashboardView)
	if !ok {
		a.fail(w, r, "Error building the dashboard", errUnexpectedResult)
		return
	}
	data := a.homeSchedules(r, views)
	planned, err := a.listPlannedWorks(r, uuid.Nil)
	if err != nil {
		a.fail(w, r, "Error listing planned works", err)
		return
	}
	memos, err := a.listMemos(r, uuid.Nil, uuid.Nil)
	if err != nil {
		a.fail(w, r, "Error listing reminders", err)
		return
	}
	a.homeWorks(r, data, planned, memos)
	month := calendarMonth(r.URL.Query().Get("month"), userToday(r))
	if data.Calendar, err = a.calendarMonth(r, month, calendarFilter{}, homeCalendarHref); err != nil {
		a.fail(w, r, "Error building the calendar", err)
		return
	}
	data.Saved = agendaSavedMessage(r)
	for i := range dashboard.Trees {
		c := treeCare{TreeView: dashboard.Trees[i].Tree, Cover: idOrEmpty(dashboard.Trees[i].Tree.CoverID)}
		if last := dashboard.Trees[i].LastCare; last != nil {
			c.Care = &applicationCard{ApplicationView: *last, Date: formatDate(locale, last.AppliedOn)}
		}
		data.Trees = append(data.Trees, c)
	}
	cases, err := a.listCases(r, uuid.Nil)
	if err != nil {
		a.fail(w, r, "Error listing cases", err)
		return
	}
	open, _ := splitCases(cases)
	data.OpenCases = len(open)
	for i := range dashboard.Photos {
		data.Photos = append(data.Photos, homePhoto{DashboardPhotoView: dashboard.Photos[i], Date: formatDate(locale, dashboard.Photos[i].TakenOn)})
	}
	a.render(w, r, http.StatusOK, &view{Template: "home.html", Page: pageHome, TitleKey: "home.title", Data: data})
}

func (a *server) homeSchedules(r *http.Request, views []app.ScheduleView) *homeData {
	today := userToday(r)
	limit := weekLimit(today)
	data := &homeData{}
	week := make([]app.ScheduleView, 0, len(views))
	for i := range views {
		if views[i].Paused || views[i].DueOn > limit {
			continue
		}
		week = append(week, views[i])
		if views[i].DueOn <= today {
			data.Due++
		}
	}
	data.Week = a.scheduleCards(r, week, backHome)
	return data
}

func homeCalendarHref(month string) string {
	return "/?month=" + month + "#calendar"
}

func weekLimit(today string) string {
	if d, err := time.Parse(time.DateOnly, today); err == nil {
		return d.AddDate(0, 0, weekDays-1).Format(time.DateOnly)
	}
	return today
}

func (a *server) homeWorks(r *http.Request, data *homeData, planned []app.WorkView, memos []app.MemoView) {
	today := userToday(r)
	limit := weekLimit(today)
	week := make([]app.WorkView, 0, len(planned))
	for i := range planned {
		if planned[i].On > limit {
			continue
		}
		week = append(week, planned[i])
		if planned[i].On <= today {
			data.Due++
		}
	}
	data.Works = a.workCards(r, week, backHome)
	memoWeek := make([]app.MemoView, 0, len(memos))
	for i := range memos {
		if memos[i].DueOn > limit {
			continue
		}
		memoWeek = append(memoWeek, memos[i])
		if memos[i].DueOn <= today {
			data.Due++
		}
	}
	data.Memos = a.memoCards(r, memoWeek, backHome)
	data.WeekCount = len(data.Week) + len(data.Works) + len(data.Memos)
	data.Upcoming = mergeUpcoming(data.Week, data.Works, data.Memos)
}
