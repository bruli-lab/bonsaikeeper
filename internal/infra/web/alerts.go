package web

import (
	"errors"
	"net/http"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web/i18n"
)

const (
	pageAlerts = "alerts"
	alertsPath = "/alerts"
	backAlerts = "alerts"
)

var alertSavedMessages = map[string]string{
	"done":             "alerts.saved.done",
	"finished":         "alerts.saved.done",
	"work_done":        "alerts.saved.done",
	"postponed":        "alerts.saved.postponed",
	"work_postponed":   "alerts.saved.postponed",
	savedMemoDone:      "memos.saved.done",
	savedMemoPostponed: "memos.saved.postponed",
	"dismissed":        "alerts.saved.dismissed",
	"restored":         "alerts.saved.restored",
}

var alertIcons = map[string]string{
	"reminders_failing": "bi-bell-slash",
	"backup_failing":    "bi-cloud-slash",
	"task_due":          "bi-calendar2-check",
	"task_postponed":    "bi-calendar2-x",
	"case_quiet":        "bi-journal-text",
	"case_idle":         "bi-bandaid",
	"wire_on":           "bi-bezier2",
	"tree_forgotten":    "bi-hourglass-split",
	"tree_no_photo":     "bi-camera",
	"usual_works":       "bi-arrow-repeat",
}

type alertCard struct {
	app.AlertView
	Text     string
	Href     string
	Icon     string
	Task     bool
	Action   string
	Today    string
	Tomorrow string
}

type alertsPageData struct {
	Active    []alertCard
	Dismissed []alertCard
	Saved     string
}

func (a *server) alertsPage(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	localizer := localizerFrom(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.ListAlertsQuery{OwnerID: u.ID, Locale: localizer.Locale(), At: time.Now()})
	if err != nil {
		a.fail(w, r, "Error listing alerts", err)
		return
	}
	list, ok := result.(app.AlertsView)
	if !ok {
		a.fail(w, r, "Error listing alerts", errUnexpectedResult)
		return
	}
	data := &alertsPageData{Saved: savedMessage(r, alertSavedMessages)}
	for i := range list.Active {
		data.Active = append(data.Active, alertCardOf(localizer, &list.Active[i], list.Today))
	}
	for i := range list.Dismissed {
		data.Dismissed = append(data.Dismissed, alertCardOf(localizer, &list.Dismissed[i], list.Today))
	}
	a.render(w, r, http.StatusOK, &view{Template: "alerts.html", Page: pageAlerts, TitleKey: "alerts.title", Data: data})
}

func alertCardOf(localizer i18n.Localizer, v *app.AlertView, today string) alertCard {
	card := alertCard{AlertView: *v, Icon: alertIcons[v.Kind], Today: today, Tomorrow: tomorrowOf(today)}
	since := formatDate(localizer.Locale(), v.Since)
	name := v.Name
	switch v.Kind {
	case "task_due", "task_postponed":
		card.Task = true
		card.Href, card.Action = schedulesPath+"/"+v.SubjectID.String(), schedulesPath+"/"+v.SubjectID.String()
		if v.Work {
			name = localizer.T("works.kind." + v.Name)
			card.Href, card.Action = "/planned-works/"+v.SubjectID.String(), "/planned-works/"+v.SubjectID.String()
		}
		if v.Memo {
			card.Href, card.Action = memosPath+"/"+v.SubjectID.String(), memosPath+"/"+v.SubjectID.String()
		}
		card.Text = localizer.T("alerts.task_late", since, name)
		if v.Since == today {
			card.Text = localizer.T("alerts.task_today", name)
		}
		if v.Count > 0 {
			card.Text += " " + localizer.T("alerts.task_times", v.Count)
		}
		if v.Kind == "task_postponed" {
			card.Text = localizer.T("alerts.task_postponed", name, v.Count, since)
		}
	case "case_quiet", "case_idle":
		if name == "" {
			name = localizer.T("health.unknown_problem")
		}
		card.Text = localizer.T("alerts."+v.Kind, name, since)
		card.Href = casePath(v.SubjectID)
		if v.Kind == "case_quiet" {
			card.Href += "#observations"
		}
	case "reminders_failing":
		card.Text = localizer.T("alerts.reminders_failing."+v.Name, since)
		card.Href = "/profile#reminders"
	case "backup_failing":
		card.Text = localizer.T("alerts.backup_failing", since) + " " + localizer.T("backup.reason."+v.Name)
		card.Href = "/profile#backup"
	case "usual_works":
		card.Text = localizer.T("alerts.usual_works", name, v.Count)
		card.Href = treesPath + "/" + v.SubjectID.String() + "/usual-works"
	case "wire_on":
		card.Text = localizer.T("alerts.wire_on", name, since)
		card.Href = "/works/new?tree=" + v.SubjectID.String() + "&kind=wiring_off"
	default:
		card.Text = localizer.T("alerts."+v.Kind, name, since)
		card.Href = treesPath + "/" + v.SubjectID.String()
		if v.Kind == "tree_no_photo" {
			card.Href += "#photos"
		}
	}
	return card
}

func (a *server) dismissAlert(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	cmd := app.DismissAlertCmd{OwnerID: u.ID, Fingerprint: r.PostFormValue("fingerprint"), At: time.Now()}
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil && !errors.Is(err, app.ErrAlertNotFound) {
		a.fail(w, r, "Error dismissing alert", err)
		return
	}
	http.Redirect(w, r, withSaved(alertsPath, "dismissed"), http.StatusSeeOther)
}

func (a *server) restoreAlert(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	cmd := app.RestoreAlertCmd{OwnerID: u.ID, Fingerprint: r.PostFormValue("fingerprint")}
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		a.fail(w, r, "Error restoring alert", err)
		return
	}
	http.Redirect(w, r, withSaved(alertsPath, "restored"), http.StatusSeeOther)
}

func (a *server) alertCount(r *http.Request) int {
	u, ok := currentUser(r.Context())
	if !ok {
		return 0
	}
	result, err := a.opts.Queries.Handle(r.Context(), app.CountAlertsQuery{OwnerID: u.ID, At: time.Now()})
	if err != nil {
		a.opts.Log.WarnContext(r.Context(), "Error counting alerts", "err", err)
		return 0
	}
	count, _ := result.(int)
	return count
}
