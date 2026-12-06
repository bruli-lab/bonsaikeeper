package web

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/google/uuid"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

const (
	calendarPath = schedulesPath + "/calendar"
	monthLayout  = "2006-01"
)

type productOption struct {
	ID       string
	Name     string
	Selected bool
}

type agendaFilter struct {
	Action    string
	Month     string
	ProductID string
	Products  []productOption
}

type calendarEntry struct {
	Href      string
	Label     string
	Species   string
	Planned   bool
	Overdue   bool
	Treatment bool
	Work      bool
	Memo      bool
}

type calendarDay struct {
	Date    string
	Day     int
	Weekday string
	InMonth bool
	Today   bool
	Entries []calendarEntry
}

type calendarMonthData struct {
	Label    string
	Prev     string
	Next     string
	Current  string
	Weekdays []string
	Weeks    [][]calendarDay
	Empty    bool
}

type calendarPageData struct {
	calendarMonthData
	Filter   agendaFilter
	ListHref string
}

func productOptions(locale string, views []app.ScheduleView, selected uuid.UUID) []productOption {
	seen := map[uuid.UUID]bool{}
	var out []productOption
	for i := range views {
		for _, p := range views[i].Products {
			if seen[p.ID] {
				continue
			}
			seen[p.ID] = true
			name := p.Name
			if p.Brand != "" {
				name += " (" + p.Brand + ")"
			}
			out = append(out, productOption{ID: p.ID.String(), Name: name, Selected: p.ID == selected})
		}
	}
	collator := collate.New(language.Make(locale), collate.IgnoreCase)
	slices.SortFunc(out, func(a, b productOption) int { return collator.CompareString(a.Name, b.Name) })
	return out
}

func withProduct(views []app.ScheduleView, productID uuid.UUID) []app.ScheduleView {
	if productID == uuid.Nil {
		return views
	}
	out := make([]app.ScheduleView, 0, len(views))
	for i := range views {
		for _, p := range views[i].Products {
			if p.ID == productID {
				out = append(out, views[i])
				break
			}
		}
	}
	return out
}

func agendaHref(path, month string, productID uuid.UUID) string {
	values := url.Values{}
	if month != "" {
		values.Set("month", month)
	}
	if productID != uuid.Nil {
		values.Set("product", productID.String())
	}
	if len(values) == 0 {
		return path
	}
	return path + "?" + values.Encode()
}

func calendarMonth(value, today string) time.Time {
	if m, err := time.Parse(monthLayout, value); err == nil {
		return m
	}
	d, err := time.Parse(time.DateOnly, today)
	if err != nil {
		d = time.Now()
	}
	return time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func calendarGrid(month time.Time) (start, end time.Time) {
	start = month.AddDate(0, 0, -((int(month.Weekday()) + 6) % 7))
	last := month.AddDate(0, 1, -1)
	end = last.AddDate(0, 0, (7-int(last.Weekday()))%7)
	return start, end
}

type calendarFilter struct {
	ProductID uuid.UUID
	TreeID    uuid.UUID
}

func (a *server) calendarEntries(r *http.Request, from, to time.Time, filter calendarFilter) ([]app.CalendarEntry, error) {
	u, _ := currentUser(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.AgendaCalendarQuery{
		OwnerID: u.ID, Locale: localizerFrom(r.Context()).Locale(), From: from.Format(time.DateOnly), To: to.Format(time.DateOnly),
		ProductID: filter.ProductID, TreeID: filter.TreeID,
	})
	if err != nil {
		return nil, err
	}
	entries, ok := result.([]app.CalendarEntry)
	if !ok {
		return nil, errUnexpectedResult
	}
	return entries, nil
}

func calendarEntryOf(localize func(key string, args ...any) string, e *app.CalendarEntry, today string) calendarEntry {
	if e.MemoID != uuid.Nil {
		entry := calendarEntry{
			Label: e.MemoTitle, Species: e.Tree.Name, Planned: e.Planned, Overdue: e.Planned && e.On < today, Memo: true,
			Href: agendaMemosPath + "#done-reminders",
		}
		if e.Planned {
			entry.Href = memosPath + "/" + e.MemoID.String()
		}
		return entry
	}
	if e.WorkKind != "" {
		entry := calendarEntry{
			Label: localize("works.kind." + e.WorkKind), Species: e.Tree.Name, Planned: e.Planned, Overdue: e.Planned && e.On < today, Work: true,
			Href: worksPath + "/" + e.WorkID.String(),
		}
		if e.Planned {
			entry.Href = plannedWorksPath + "/" + e.WorkID.String()
		}
		return entry
	}
	names := make([]string, 0, len(e.Species))
	for _, s := range e.Species {
		names = append(names, s.Name)
	}
	entry := calendarEntry{Label: e.Products.Names(), Species: strings.Join(names, ", "), Planned: e.Planned, Overdue: e.Planned && e.On < today}
	entry.Treatment = e.CaseID != uuid.Nil
	entry.Href = "/applications/" + e.ApplicationID.String()
	switch {
	case e.PlanID != uuid.Nil:
		entry.Href = plansPath + "/" + e.PlanID.String() + "?year=" + strconv.Itoa(e.PlanYear)
	case e.Planned:
		entry.Href = schedulesPath + "/" + e.ScheduleID.String()
	}
	return entry
}

func (a *server) calendarMonth(r *http.Request, month time.Time, filter calendarFilter, href func(month string) string) (*calendarMonthData, error) {
	localizer := localizerFrom(r.Context())
	today := userToday(r)
	start, end := calendarGrid(month)
	entries, err := a.calendarEntries(r, start, end, filter)
	if err != nil {
		return nil, err
	}
	byDay := map[string][]calendarEntry{}
	for i := range entries {
		entry := calendarEntryOf(localizer.T, &entries[i], today)
		if filter.TreeID != uuid.Nil && (entry.Work || entry.Memo) {
			entry.Species = ""
		}
		byDay[entries[i].On] = append(byDay[entries[i].On], entry)
	}
	data := &calendarMonthData{
		Label: localizer.T("month."+month.Format("01"), month.Format("2006")), Current: month.Format(monthLayout),
		Prev: href(month.AddDate(0, -1, 0).Format(monthLayout)), Next: href(month.AddDate(0, 1, 0).Format(monthLayout)), Empty: len(entries) == 0,
	}
	for _, wd := range []int{1, 2, 3, 4, 5, 6, 0} {
		data.Weekdays = append(data.Weekdays, localizer.T("date.weekday_short."+strconv.Itoa(wd)))
	}
	var week []calendarDay
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		key := d.Format(time.DateOnly)
		week = append(week, calendarDay{
			Date: key, Day: d.Day(), Weekday: localizer.T("date.weekday_short." + strconv.Itoa(int(d.Weekday()))),
			InMonth: d.Month() == month.Month(), Today: key == today, Entries: byDay[key],
		})
		if len(week) == 7 {
			data.Weeks = append(data.Weeks, week)
			week = nil
		}
	}
	return data, nil
}

func (a *server) calendarPage(w http.ResponseWriter, r *http.Request) {
	localizer := localizerFrom(r.Context())
	q := r.URL.Query()
	productID := optionalID(q.Get("product"))
	month := calendarMonth(q.Get("month"), userToday(r))
	cal, err := a.calendarMonth(r, month, calendarFilter{ProductID: productID}, func(m string) string { return agendaHref(calendarPath, m, productID) })
	if err != nil {
		a.fail(w, r, "Error building the calendar", err)
		return
	}
	views, err := a.agendaViews(r)
	if err != nil {
		a.fail(w, r, "Error listing schedules", err)
		return
	}
	data := &calendarPageData{
		calendarMonthData: *cal,
		Filter: agendaFilter{
			Action: calendarPath, Month: cal.Current, ProductID: optionalString(productID), Products: productOptions(localizer.Locale(), views, productID),
		},
		ListHref: agendaHref(schedulesPath, "", productID),
	}
	a.render(w, r, http.StatusOK, &view{Template: "schedules_calendar.html", Page: pageApplications, TitleKey: "schedules.calendar.title", Data: data})
}

func optionalString(id uuid.UUID) string {
	if id == uuid.Nil {
		return ""
	}
	return id.String()
}
