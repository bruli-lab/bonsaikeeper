package alert

import (
	"cmp"
	"errors"
	"slices"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/google/uuid"
)

const (
	RemindersFailing Kind = "reminders_failing"
	BackupFailing    Kind = "backup_failing"
	TaskDue          Kind = "task_due"
	TaskPostponed    Kind = "task_postponed"
	CaseQuiet        Kind = "case_quiet"
	CaseIdle         Kind = "case_idle"
	WireOn           Kind = "wire_on"
	TreeForgotten    Kind = "tree_forgotten"
	TreeNoPhoto      Kind = "tree_no_photo"
	UsualWorks       Kind = "usual_works"
)

const (
	MinPostponements = 2
	MaxPostponements = 20
	MaxMonths        = 24
	MaxDays          = 365
)

const (
	Unreachable FailureReason = "unreachable"
	Rejected    FailureReason = "rejected"
)

var order = []Kind{RemindersFailing, BackupFailing, TaskDue, TaskPostponed, CaseQuiet, CaseIdle, WireOn, TreeForgotten, TreeNoPhoto, UsualWorks}

var ErrInvalidThresholds = errors.New("invalid alert thresholds")

type Kind string

type FailureReason string

type Task struct {
	ID            uuid.UUID
	Work          bool
	Memo          bool
	Label         string
	Trees         string
	DueOn         care.Date
	Postponements int
}

type Wiring struct {
	TreeID uuid.UUID
	Tree   string
	On     care.Date
}

type OpenCase struct {
	ID            uuid.UUID
	Name          string
	Trees         string
	LastNews      care.Date
	Pending       bool
	LastTreatment care.Date
}

type TreeActivity struct {
	ID        uuid.UUID
	Name      string
	Since     care.Date
	LastCare  care.Date
	LastPhoto care.Date
}

type UsualWorksToPlan struct {
	TreeID uuid.UUID
	Tree   string
	Since  care.Date
	Count  int
}

type ReminderFailure struct {
	OwnerID uuid.UUID
	Reason  FailureReason
	Since   care.Date
}

type BackupFailure struct {
	OwnerID uuid.UUID
	Reason  string
	Since   care.Date
}

type Facts struct {
	Backups    []BackupFailure
	Failures   []ReminderFailure
	Tasks      []Task
	Wirings    []Wiring
	Cases      []OpenCase
	Trees      []TreeActivity
	UsualWorks []UsualWorksToPlan
}

type Thresholds struct {
	Postponements     int
	WireOnMonths      int
	CaseQuietDays     int
	TreeForgottenDays int
	TreeNoPhotoMonths int
}

func DefaultThresholds() Thresholds {
	return Thresholds{Postponements: 3, WireOnMonths: 3, CaseQuietDays: 14, TreeForgottenDays: 60, TreeNoPhotoMonths: 6}
}

func (t Thresholds) Validate() error {
	within := func(value, highest int) bool { return value >= 1 && value <= highest }
	if t.Postponements < MinPostponements || t.Postponements > MaxPostponements || !within(t.WireOnMonths, MaxMonths) || !within(t.CaseQuietDays, MaxDays) ||
		!within(t.TreeForgottenDays, MaxDays) || !within(t.TreeNoPhotoMonths, MaxMonths) {
		return ErrInvalidThresholds
	}
	return nil
}

type Alert struct {
	Kind      Kind
	SubjectID uuid.UUID
	Work      bool
	Memo      bool
	Name      string
	Detail    string
	Count     int
	Since     care.Date
}

func (a *Alert) Fingerprint() string {
	return string(a.Kind) + ":" + a.SubjectID.String() + ":" + a.Since.String()
}

func Find(f *Facts, today care.Date, th Thresholds) []Alert {
	var out []Alert
	for _, r := range f.Failures {
		out = append(out, Alert{Kind: RemindersFailing, SubjectID: r.OwnerID, Name: string(r.Reason), Since: r.Since})
	}
	for _, b := range f.Backups {
		out = append(out, Alert{Kind: BackupFailing, SubjectID: b.OwnerID, Name: b.Reason, Since: b.Since})
	}
	out = append(out, tasks(f.Tasks, today, th.Postponements)...)
	for _, c := range f.Cases {
		if reached(c.LastNews.AddDays(th.CaseQuietDays), today) {
			out = append(out, Alert{Kind: CaseQuiet, SubjectID: c.ID, Name: c.Name, Detail: c.Trees, Since: c.LastNews})
		}
		if !c.Pending && !c.LastTreatment.IsZero() {
			out = append(out, Alert{Kind: CaseIdle, SubjectID: c.ID, Name: c.Name, Detail: c.Trees, Since: c.LastTreatment})
		}
	}
	for _, w := range f.Wirings {
		if reached(addMonths(w.On, th.WireOnMonths), today) {
			out = append(out, Alert{Kind: WireOn, SubjectID: w.TreeID, Name: w.Tree, Since: w.On})
		}
	}
	for _, t := range f.Trees {
		if since := latest(t.Since, t.LastCare); reached(since.AddDays(th.TreeForgottenDays), today) {
			out = append(out, Alert{Kind: TreeForgotten, SubjectID: t.ID, Name: t.Name, Since: since})
		}
		if since := latest(t.Since, t.LastPhoto); reached(addMonths(since, th.TreeNoPhotoMonths), today) {
			out = append(out, Alert{Kind: TreeNoPhoto, SubjectID: t.ID, Name: t.Name, Since: since})
		}
	}
	out = append(out, usualWorks(f.UsualWorks)...)
	slices.SortStableFunc(out, func(a, b Alert) int {
		if c := cmp.Compare(slices.Index(order, a.Kind), slices.Index(order, b.Kind)); c != 0 {
			return c
		}
		return a.Since.Time().Compare(b.Since.Time())
	})
	return out
}

func tasks(tasks []Task, today care.Date, postponements int) []Alert {
	var out []Alert
	for _, t := range tasks {
		a := Alert{Kind: TaskDue, SubjectID: t.ID, Work: t.Work, Memo: t.Memo, Name: t.Label, Detail: t.Trees, Since: t.DueOn}
		if t.Postponements >= postponements {
			a.Count = t.Postponements
		}
		if t.DueOn.After(today) {
			if a.Count == 0 {
				continue
			}
			a.Kind = TaskPostponed
		}
		out = append(out, a)
	}
	return out
}

func usualWorks(works []UsualWorksToPlan) []Alert {
	var out []Alert
	for _, u := range works {
		if u.Count > 0 {
			out = append(out, Alert{Kind: UsualWorks, SubjectID: u.TreeID, Name: u.Tree, Count: u.Count, Since: u.Since})
		}
	}
	return out
}

func reached(limit, today care.Date) bool {
	return !today.Before(limit)
}

func latest(a, b care.Date) care.Date {
	if b.After(a) {
		return b
	}
	return a
}

func addMonths(d care.Date, months int) care.Date {
	return care.DateOf(d.Time().AddDate(0, months, 0))
}
