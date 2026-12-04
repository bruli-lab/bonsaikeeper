package web

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
)

const (
	presetOnce           = "once"
	presetWeekly         = "weekly"
	presetBiweekly       = "biweekly"
	presetMonthlyDay     = "monthly_day"
	presetMonthlyWeekday = "monthly_weekday"
	presetMonthlyLast    = "monthly_last"
	presetYearly         = "yearly"
	presetCustom         = "custom"

	endsNever  = "never"
	endsOn     = "on"
	endsAfter  = "after"
	endsSeason = "season"
)

var (
	repeatPresets = []string{
		presetOnce, presetWeekly, presetBiweekly, presetMonthlyDay, presetMonthlyWeekday, presetMonthlyLast, presetYearly, presetCustom,
	}
	weekOrder = []int{1, 2, 3, 4, 5, 6, 0}
	repeatEnd = []string{endsNever, endsOn, endsAfter, endsSeason}
)

type repeatFormInput struct {
	Preset    string
	Every     string
	Unit      string
	Weekdays  []string
	MonthBy   string
	Ends      string
	EndsOn    string
	Count     string
	SeasonEnd string
}

func repeatFormInputFrom(r *http.Request) repeatFormInput {
	return repeatFormInput{
		Preset:    r.PostFormValue("repeat"),
		Every:     r.PostFormValue("every"),
		Unit:      r.PostFormValue("unit"),
		Weekdays:  r.PostForm["weekdays"],
		MonthBy:   r.PostFormValue("month_by"),
		Ends:      r.PostFormValue("ends"),
		EndsOn:    r.PostFormValue("ends_on"),
		Count:     r.PostFormValue("count"),
		SeasonEnd: r.PostFormValue("season_end"),
	}
}

func defaultRepeatInput(preset string) repeatFormInput {
	return repeatFormInput{Preset: preset, Every: "1", Unit: care.Weeks.String(), MonthBy: care.ByDay.String(), Ends: endsNever}
}

func (in *repeatFormInput) repeats() bool {
	return in.Preset != "" && in.Preset != presetOnce
}

func parseEvery(value string) int {
	every, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return 0
	}
	return every
}

func weekdayOf(date string) (time.Weekday, bool) {
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return time.Sunday, false
	}
	return d.Weekday(), true
}

func (in *repeatFormInput) appInput(date string) app.RepeatInput {
	weekly := func(every int) app.RepeatInput {
		out := app.RepeatInput{Unit: care.Weeks.String(), Every: every}
		if wd, ok := weekdayOf(date); ok {
			out.Weekdays = []int{int(wd)}
		}
		return out
	}
	month := func(by care.MonthBy) app.RepeatInput {
		return app.RepeatInput{Unit: care.Months.String(), Every: 1, MonthBy: by.String()}
	}
	switch in.Preset {
	case presetOnce:
		return app.RepeatInput{Unit: care.Once.String()}
	case presetWeekly:
		return weekly(1)
	case presetBiweekly:
		return weekly(2)
	case presetMonthlyDay:
		return month(care.ByDay)
	case presetMonthlyWeekday:
		return month(care.ByWeekday)
	case presetMonthlyLast:
		return month(care.ByLastWeekday)
	case presetYearly:
		return app.RepeatInput{Unit: care.Years.String(), Every: 1}
	case presetCustom:
		return in.customInput(date)
	}
	return app.RepeatInput{}
}

func (in *repeatFormInput) customInput(date string) app.RepeatInput {
	out := app.RepeatInput{Unit: in.Unit, Every: parseEvery(in.Every)}
	switch in.Unit {
	case care.Weeks.String():
		if in.Ends == endsSeason {
			break
		}
		for _, value := range in.Weekdays {
			if wd, err := strconv.Atoi(value); err == nil {
				out.Weekdays = append(out.Weekdays, wd)
			}
		}
		if len(out.Weekdays) == 0 {
			if wd, ok := weekdayOf(date); ok {
				out.Weekdays = []int{int(wd)}
			}
		}
	case care.Months.String():
		out.MonthBy = in.MonthBy
	}
	switch in.Ends {
	case endsOn:
		out.EndsOn = in.EndsOn
		if out.EndsOn == "" {
			out.EndsOn = "-"
		}
	case endsAfter:
		out.Count = parseEvery(in.Count)
		if out.Count < 1 {
			out.Count = -1
		}
	case endsSeason:
		out.SeasonEnd = in.SeasonEnd
		if out.SeasonEnd == "" {
			out.SeasonEnd = "-"
		}
	}
	return out
}

func (in *repeatFormInput) validate(date string) error {
	if !in.repeats() {
		return nil
	}
	input := in.appInput(date)
	spec := care.RepeatSpec{Unit: input.Unit, Every: input.Every, MonthBy: input.MonthBy, Count: input.Count}
	for _, wd := range input.Weekdays {
		spec.Weekdays = append(spec.Weekdays, time.Weekday(wd))
	}
	if input.EndsOn != "" {
		d, err := care.ParseDate(input.EndsOn)
		if err != nil {
			return care.ErrInvalidRepeatEnd
		}
		spec.EndsOn = d
	}
	if input.SeasonEnd != "" {
		d, err := care.ParseDate(input.SeasonEnd)
		if err != nil {
			return care.ErrInvalidRepeatEnd
		}
		spec.SeasonEnd = care.MonthDayOf(d)
	}
	rep, err := care.NewRepeat(&spec)
	if err != nil {
		return err
	}
	start, err := care.ParseDate(date)
	if err != nil {
		return care.ErrInvalidAppliedOn
	}
	return rep.Validate(start)
}

type repeatView struct {
	Unit      string
	Every     int
	Weekdays  []int
	MonthBy   string
	EndsOn    string
	Count     int
	SeasonEnd string
	StartOn   string
	DueOn     string
}

func scheduleRepeat(v *app.ScheduleView) *repeatView {
	return &repeatView{
		Unit: v.Unit, Every: v.Every, Weekdays: v.Weekdays, MonthBy: v.MonthBy, EndsOn: v.EndsOn, Count: v.Count, SeasonEnd: v.SeasonEnd,
		StartOn: v.StartOn, DueOn: v.DueOn,
	}
}

func memoRepeat(v *app.MemoView) *repeatView {
	return &repeatView{
		Unit: v.Unit, Every: v.Every, Weekdays: v.Weekdays, MonthBy: v.MonthBy, EndsOn: v.EndsOn, Count: v.Count, SeasonEnd: v.SeasonEnd,
		StartOn: v.StartOn, DueOn: v.DueOn,
	}
}

func repeatFormOf(v *repeatView) repeatFormInput {
	in := defaultRepeatInput(presetCustom)
	in.Unit, in.Every = v.Unit, strconv.Itoa(max(v.Every, 1))
	for _, wd := range v.Weekdays {
		in.Weekdays = append(in.Weekdays, strconv.Itoa(wd))
	}
	if v.MonthBy != "" {
		in.MonthBy = v.MonthBy
	}
	switch {
	case v.SeasonEnd != "":
		in.Ends, in.SeasonEnd = endsSeason, v.SeasonEnd
	case v.EndsOn != "":
		in.Ends, in.EndsOn = endsOn, v.EndsOn
	case v.Count > 0:
		in.Ends, in.Count = endsAfter, strconv.Itoa(v.Count)
	}
	if preset := presetOf(v); preset != "" {
		in.Preset = preset
	}
	return in
}

func presetOf(v *repeatView) string {
	if v.Unit == care.Once.String() {
		return presetOnce
	}
	if v.EndsOn != "" || v.Count > 0 || v.SeasonEnd != "" || v.Every != 1 && (v.Unit != care.Weeks.String() || v.Every != 2) {
		return ""
	}
	switch v.Unit {
	case care.Weeks.String():
		wd, ok := weekdayOf(v.DueOn)
		if !ok || !slices.Equal(v.Weekdays, []int{int(wd)}) {
			return ""
		}
		if v.Every == 2 {
			return presetBiweekly
		}
		return presetWeekly
	case care.Months.String():
		return map[string]string{
			care.ByDay.String(): presetMonthlyDay, care.ByWeekday.String(): presetMonthlyWeekday, care.ByLastWeekday.String(): presetMonthlyLast,
		}[v.MonthBy]
	case care.Years.String():
		return presetYearly
	}
	return ""
}

type repeatChoice struct {
	Value    string
	Label    string
	Template string
	Hidden   bool
	Selected bool
}

type weekdayChoice struct {
	Value   int
	Short   string
	Name    string
	Checked bool
}

type repeatFields struct {
	Input      repeatFormInput
	Date       string
	DateField  string
	DateLabel  string
	Presets    []repeatChoice
	Units      []repeatChoice
	Weekdays   []weekdayChoice
	MonthModes []repeatChoice
	Ends       []repeatChoice
	Names      string
	Ordinals   string
	Months     string
	MaxEvery   int
	MaxCount   int
}

type dateParts struct {
	weekday string
	ordinal string
	day     int
	date    string
	nth     bool
	last    bool
}

func datePartsOf(localize func(key string, args ...any) string, date string) dateParts {
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return dateParts{}
	}
	nth := (d.Day()-1)/7 + 1
	return dateParts{
		weekday: localize("date.weekday." + strconv.Itoa(int(d.Weekday()))),
		ordinal: localize("date.ordinal." + strconv.Itoa(min(nth, 4))),
		day:     d.Day(),
		date:    localize("date.day_month", d.Day(), localize("date.month."+strconv.Itoa(int(d.Month())))),
		nth:     d.Day() <= 28,
		last:    d.AddDate(0, 0, 7).Month() != d.Month(),
	}
}

func presetLabel(localize func(key string, args ...any) string, preset string, p *dateParts) string {
	key := "schedules.preset." + preset
	switch preset {
	case presetWeekly, presetBiweekly, presetMonthlyLast:
		return localize(key, p.weekday)
	case presetMonthlyDay:
		return localize(key, p.day)
	case presetMonthlyWeekday:
		return localize(key, p.ordinal, p.weekday)
	case presetYearly:
		return localize(key, p.date)
	}
	return localize(key)
}

func joinNames(localize func(key string, args ...any) string, prefix string, keys []string) string {
	names := make([]string, 0, len(keys))
	for _, key := range keys {
		names = append(names, localize(prefix+key))
	}
	return strings.Join(names, "|")
}

func newRepeatFields(localize func(key string, args ...any) string, in *repeatFormInput, date, dateField string) repeatFields {
	p := datePartsOf(localize, date)
	f := repeatFields{
		Input: *in, Date: date, DateField: dateField, MaxEvery: care.MaxEvery, MaxCount: care.MaxCount,
		Names:    joinNames(localize, "date.weekday.", []string{"0", "1", "2", "3", "4", "5", "6"}),
		Ordinals: joinNames(localize, "date.ordinal.", []string{"1", "2", "3", "4"}),
		Months:   joinNames(localize, "date.month.", []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12"}),
	}
	for _, preset := range repeatPresets {
		f.Presets = append(f.Presets, repeatChoice{
			Value: preset, Label: presetLabel(localize, preset, &p), Template: localize("schedules.preset." + preset), Selected: preset == in.Preset,
			Hidden: (preset == presetMonthlyWeekday && !p.nth) || (preset == presetMonthlyLast && !p.last),
		})
	}
	for _, unit := range care.Units {
		f.Units = append(f.Units, repeatChoice{Value: unit.String(), Label: localize("schedules.unit." + unit.String()), Selected: unit.String() == in.Unit})
	}
	checked := in.Weekdays
	if len(checked) == 0 {
		if wd, ok := weekdayOf(date); ok {
			checked = []string{strconv.Itoa(int(wd))}
		}
	}
	for _, wd := range weekOrder {
		value := strconv.Itoa(wd)
		f.Weekdays = append(f.Weekdays, weekdayChoice{
			Value: wd, Short: localize("date.weekday_short." + value), Name: localize("date.weekday." + value), Checked: slices.Contains(checked, value),
		})
	}
	f.MonthModes = monthModeChoices(localize, in, &p)
	for _, end := range repeatEnd {
		f.Ends = append(f.Ends, repeatChoice{Value: end, Label: localize("schedules.ends." + end), Selected: end == in.Ends})
	}
	return f
}

func repeatLabel(locale string, localize func(key string, args ...any) string, v *repeatView) string {
	if v.Unit == care.Once.String() || v.Unit == "" {
		return localize("schedules.repeat.once")
	}
	label := localize("schedules.repeat."+v.Unit, v.Every)
	if v.Every == 1 {
		label = localize("schedules.repeat." + v.Unit + ".one")
	}
	p := datePartsOf(localize, v.StartOn)
	switch v.Unit {
	case care.Weeks.String():
		if v.SeasonEnd != "" {
			break
		}
		names := make([]string, 0, len(v.Weekdays))
		for _, wd := range v.Weekdays {
			names = append(names, localize("date.weekday."+strconv.Itoa(wd)))
		}
		label = localize("schedules.repeat.detail", label, localize("schedules.repeat.on_weekdays", strings.Join(names, ", ")))
	case care.Months.String():
		key := "schedules.month_by." + v.MonthBy
		detail := localize(key, p.day)
		switch v.MonthBy {
		case care.ByWeekday.String():
			detail = localize(key, p.ordinal, p.weekday)
		case care.ByLastWeekday.String():
			detail = localize(key, p.weekday)
		}
		label = localize("schedules.repeat.detail", label, detail)
	case care.Years.String():
		label = localize("schedules.repeat.detail", label, localize("schedules.repeat.on_date", p.date))
	}
	switch {
	case v.SeasonEnd != "":
		label = localize("schedules.repeat.detail", label, localize("schedules.repeat.season", p.date, datePartsOf(localize, v.SeasonEnd).date))
	case v.EndsOn != "":
		label = localize("schedules.repeat.detail", label, localize("schedules.repeat.until", formatDate(locale, v.EndsOn)))
	case v.Count > 0:
		label = localize("schedules.repeat.detail", label, localize("schedules.repeat.times", v.Count))
	}
	return label
}

func monthModeChoices(localize func(key string, args ...any) string, in *repeatFormInput, p *dateParts) []repeatChoice {
	out := make([]repeatChoice, 0, len(care.MonthModes))
	for _, mode := range care.MonthModes {
		key := "schedules.month_by." + mode.String()
		label := localize(key, p.day)
		if mode != care.ByDay {
			label = localize(key, p.ordinal, p.weekday)
			if mode == care.ByLastWeekday {
				label = localize(key, p.weekday)
			}
		}
		out = append(out, repeatChoice{
			Value: mode.String(), Label: label, Template: localize(key), Selected: mode.String() == in.MonthBy,
			Hidden: (mode == care.ByWeekday && !p.nth) || (mode == care.ByLastWeekday && !p.last),
		})
	}
	return out
}
