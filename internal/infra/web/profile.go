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
	"profile":  "profile.saved",
	"password": "profile.password_changed",
}

type profileData struct {
	Name          string
	Timezone      string
	Timezones     []string
	Saved         string
	ProfileError  string
	PasswordError string
	PasswordHint  string
}

type profileErrorTarget struct{ data *profileData }

func (t profileErrorTarget) setError(message string) { t.data.ProfileError = message }

func (a *server) profile(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	data := &profileData{Name: u.Name, Timezone: u.Timezone}
	if key, ok := savedMessages[r.URL.Query().Get("saved")]; ok {
		data.Saved = localizerFrom(r.Context()).T(key)
	}
	a.renderProfile(w, r, http.StatusOK, data)
}

func (a *server) updateProfile(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	data := &profileData{Name: r.PostFormValue("name"), Timezone: r.PostFormValue("timezone")}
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
	data := &profileData{Name: u.Name, Timezone: u.Timezone}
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
	a.render(w, r, status, &view{Template: "profile.html", Page: pageProfile, TitleKey: "profile.title", Data: data})
}
