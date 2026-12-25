package web

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/alert"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
)

const pageProfile = "profile"

var commonTimezones = []string{
	"Europe/Madrid",
	"Atlantic/Canary",
	"Europe/Andorra",
	"Europe/Lisbon",
	"Europe/London",
	"Europe/Paris",
	"Europe/Berlin",
	"Europe/Rome",
	"UTC",
	"America/New_York",
	"America/Mexico_City",
	"America/Argentina/Buenos_Aires",
	"Asia/Tokyo",
}

var savedMessages = map[string]string{
	"profile":          "profile.saved",
	"password":         "profile.password_changed",
	"reminders":        "profile.reminders_saved",
	"dosing":           "profile.dosing_saved",
	"alerts":           "profile.alerts_saved",
	"backup":           "backup.saved",
	"backup_requested": "backup.request_saved",
	"backup_deleted":   "backup.deleted",
	"recovery":         "recovery.requested_saved",
}

type profileData struct {
	Name          string
	Timezone      string
	Timezones     []string
	Saved         string
	ProfileError  string
	PasswordError string
	PasswordHint  string
	Topic         string
	RemindersAt   string
	Reminders     bool
	ReminderError string
	WaterLitres   string
	MixMl         string
	DosingError   string
	Thresholds    []thresholdField
	AlertsError   string
	Backup        *backupPanel
}

type thresholdField struct {
	Name  string
	Value string
	Min   int
	Max   int
}

type alertsErrorTarget struct{ data *profileData }

func (t alertsErrorTarget) setError(message string) { t.data.AlertsError = message }

type dosingErrorTarget struct{ data *profileData }

func (t dosingErrorTarget) setError(message string) { t.data.DosingError = message }

type profileErrorTarget struct{ data *profileData }

func (t profileErrorTarget) setError(message string) { t.data.ProfileError = message }

type remindersErrorTarget struct{ data *profileData }

func (t remindersErrorTarget) setError(message string) { t.data.ReminderError = message }

func profileOf(u *app.UserView) *profileData {
	th := u.AlertThresholds
	return &profileData{
		Name: u.Name, Timezone: u.Timezone, Topic: u.NtfyTopic, RemindersAt: u.RemindersAt,
		Thresholds: thresholdFields(&app.AlertThresholdsInput{
			Postponements: strconv.Itoa(th.Postponements), WireOnMonths: strconv.Itoa(th.WireOnMonths), CaseQuietDays: strconv.Itoa(th.CaseQuietDays),
			TreeForgottenDays: strconv.Itoa(th.TreeForgottenDays), TreeNoPhotoMonths: strconv.Itoa(th.TreeNoPhotoMonths),
		}),
	}
}

func thresholdFields(in *app.AlertThresholdsInput) []thresholdField {
	return []thresholdField{
		{Name: "postponements", Value: in.Postponements, Min: alert.MinPostponements, Max: alert.MaxPostponements},
		{Name: "case_quiet_days", Value: in.CaseQuietDays, Min: 1, Max: alert.MaxDays},
		{Name: "wire_on_months", Value: in.WireOnMonths, Min: 1, Max: alert.MaxMonths},
		{Name: "tree_forgotten_days", Value: in.TreeForgottenDays, Min: 1, Max: alert.MaxDays},
		{Name: "tree_no_photo_months", Value: in.TreeNoPhotoMonths, Min: 1, Max: alert.MaxMonths},
	}
}

func (a *server) profile(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	data := profileOf(&u)
	if key, ok := savedMessages[r.URL.Query().Get("saved")]; ok {
		data.Saved = localizerFrom(r.Context()).T(key)
	}
	a.renderProfile(w, r, http.StatusOK, data)
}

func (a *server) updateProfile(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	data := profileOf(&u)
	data.Name, data.Timezone = r.PostFormValue("name"), r.PostFormValue("timezone")
	cmd := app.UpdateProfileCmd{UserID: u.ID, UserName: data.Name, Timezone: data.Timezone, At: time.Now()}
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		a.formError(w, r, err, profileErrorTarget{data: data}, func(status int) { a.renderProfile(w, r, status, data) })
		return
	}
	http.Redirect(w, r, "/profile?saved=profile", http.StatusSeeOther)
}

func (a *server) changePassword(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	cmd := app.ChangePasswordCmd{
		UserID:          u.ID,
		CurrentPassword: r.PostFormValue("current_password"),
		NewPassword:     r.PostFormValue("new_password"),
		KeepToken:       currentToken(r.Context()),
		At:              time.Now(),
	}
	_, err := a.opts.Commands.Handle(r.Context(), cmd)
	if err == nil {
		http.Redirect(w, r, "/profile?saved=password", http.StatusSeeOther)
		return
	}
	data := profileOf(&u)
	localizer := localizerFrom(r.Context())
	switch {
	case errors.Is(err, user.ErrInvalidCredentials):
		data.PasswordError = localizer.T("error.wrong_current_password")
	case errors.Is(err, user.ErrInvalidPassword):
		data.PasswordError = passwordError(localizer)
	default:
		a.fail(w, r, "Error changing password", err)
		return
	}
	a.renderProfile(w, r, http.StatusUnprocessableEntity, data)
}

func (a *server) renderProfile(w http.ResponseWriter, r *http.Request, status int, data *profileData) {
	data.Timezones = commonTimezones
	if data.Timezone != "" && !slices.Contains(data.Timezones, data.Timezone) {
		data.Timezones = append([]string{data.Timezone}, data.Timezones...)
	}
	if a.opts.BackupsEnabled && data.Backup == nil {
		panel, err := a.backupPanel(r)
		if err != nil {
			a.fail(w, r, "Error reading the backup settings", err)
			return
		}
		data.Backup = panel
	}
	data.PasswordHint = passwordHint(localizerFrom(r.Context()))
	data.Reminders = a.opts.RemindersEnabled
	if data.WaterLitres == "" && data.MixMl == "" {
		d := defaultDosingInput(r)
		data.WaterLitres, data.MixMl = d.WaterLitres, d.MixMl
	}
	a.render(w, r, status, &view{Template: "profile.html", Page: pageProfile, TitleKey: "profile.title", Data: data})
}

func (a *server) updateDosing(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	data := profileOf(&u)
	data.WaterLitres, data.MixMl = r.PostFormValue("water_litres"), r.PostFormValue("mix_ml")
	cmd := app.UpdateDosingCmd{UserID: u.ID, Dosing: app.DosingInput{WaterLitres: data.WaterLitres, MixMl: data.MixMl}, At: time.Now()}
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		a.formError(w, r, err, dosingErrorTarget{data: data}, func(status int) { a.renderProfile(w, r, status, data) })
		return
	}
	http.Redirect(w, r, "/profile?saved=dosing#dosing", http.StatusSeeOther)
}

func (a *server) updateAlertThresholds(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	data := profileOf(&u)
	input := app.AlertThresholdsInput{
		Postponements: r.PostFormValue("postponements"), WireOnMonths: r.PostFormValue("wire_on_months"), CaseQuietDays: r.PostFormValue("case_quiet_days"),
		TreeForgottenDays: r.PostFormValue("tree_forgotten_days"), TreeNoPhotoMonths: r.PostFormValue("tree_no_photo_months"),
	}
	data.Thresholds = thresholdFields(&input)
	cmd := app.UpdateAlertThresholdsCmd{UserID: u.ID, Thresholds: input, At: time.Now()}
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		a.formError(w, r, err, alertsErrorTarget{data: data}, func(status int) { a.renderProfile(w, r, status, data) })
		return
	}
	http.Redirect(w, r, "/profile?saved=alerts#alerts", http.StatusSeeOther)
}

func (a *server) updateReminders(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	data := profileOf(&u)
	data.Topic, data.RemindersAt = r.PostFormValue("ntfy_topic"), r.PostFormValue("reminders_at")
	cmd := app.UpdateRemindersCmd{
		UserID: u.ID, Topic: data.Topic, ReminderAt: data.RemindersAt, Locale: localizerFrom(r.Context()).Locale(), At: time.Now(),
	}
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		a.formError(w, r, err, remindersErrorTarget{data: data}, func(status int) { a.renderProfile(w, r, status, data) })
		return
	}
	http.Redirect(w, r, "/profile?saved=reminders", http.StatusSeeOther)
}
