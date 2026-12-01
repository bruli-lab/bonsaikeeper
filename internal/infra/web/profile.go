package web

import (
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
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
	"profile":   "profile.saved",
	"password":  "profile.password_changed",
	"reminders": "profile.reminders_saved",
	"dosing":    "profile.dosing_saved",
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
}

type dosingErrorTarget struct{ data *profileData }

func (t dosingErrorTarget) setError(message string) { t.data.DosingError = message }

type profileErrorTarget struct{ data *profileData }

func (t profileErrorTarget) setError(message string) { t.data.ProfileError = message }

type remindersErrorTarget struct{ data *profileData }

func (t remindersErrorTarget) setError(message string) { t.data.ReminderError = message }

func profileOf(u *app.UserView) *profileData {
	return &profileData{Name: u.Name, Timezone: u.Timezone, Topic: u.NtfyTopic, RemindersAt: u.RemindersAt}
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
