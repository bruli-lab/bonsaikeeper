package web_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/alert"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/stretchr/testify/require"
)

func TestHandler_Profile(t *testing.T) {
	t.Parallel()
	t.Run(`Given a logged in user that has just changed the password,
	when the profile page is requested,
	then it shows the user data and the confirmation`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, nil).get(t, "/profile?saved=password", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `value="pau@example.com"`)
		require.Contains(t, resp.Body, `<option value="Europe/Madrid" selected>`)
		require.Contains(t, resp.Body, "S&#39;ha canviat la contrasenya.")
	})

	t.Run(`Given a logged in user,
	when the profile form is submitted,
	then it updates the profile of that user`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, nil)

		resp := e.post(t, "/profile", url.Values{"name": {"Pau Bonsai"}, "timezone": {"Atlantic/Canary"}}, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/profile?saved=profile", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.UpdateProfileCmdName)[0].(app.UpdateProfileCmd)
		require.True(t, ok)
		require.Equal(t, e.user.ID, cmd.UserID)
		require.Equal(t, "Pau Bonsai", cmd.UserName)
		require.Equal(t, "Atlantic/Canary", cmd.Timezone)
	})

	t.Run(`Given an invalid name,
	when the profile form is submitted,
	then it shows the error with the submitted values`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) { o.commandErrs[app.UpdateProfileCmdName] = user.ErrInvalidName })

		resp := e.post(t, "/profile", url.Values{"name": {" "}, "timezone": {"Asia/Kolkata"}}, true)

		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		require.Contains(t, resp.Body, "Escriu un nom d&#39;entre 1 i 80 caràcters.")
		require.Contains(t, resp.Body, `<option value="Asia/Kolkata" selected>`)
	})
}

func TestHandler_ChangePassword(t *testing.T) {
	t.Parallel()
	t.Run(`Given a logged in user,
	when the password form is submitted,
	then it changes the password keeping the current session`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, nil)

		resp := e.post(t, "/profile/password", url.Values{"current_password": {"a-very-long-password"}, "new_password": {"another-long-password"}}, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/profile?saved=password", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.ChangePasswordCmdName)[0].(app.ChangePasswordCmd)
		require.True(t, ok)
		require.Equal(t, e.user.ID, cmd.UserID)
		require.Equal(t, "another-long-password", cmd.NewPassword)
		require.Equal(t, e.token.Value(), cmd.KeepToken.Value())
	})

	tests := []struct {
		name, expectedText string
		err                error
		expectedStatus     int
	}{
		{
			name: "a wrong current password", err: user.ErrInvalidCredentials,
			expectedStatus: http.StatusUnprocessableEntity, expectedText: "La contrasenya actual no és correcta.",
		},
		{name: "a short new password", err: user.ErrInvalidPassword, expectedStatus: http.StatusUnprocessableEntity, expectedText: "entre 8 i 128 caràcters"},
		{name: "an unexpected error", err: user.ErrNotFound, expectedStatus: http.StatusInternalServerError, expectedText: "Alguna cosa ha fallat"},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the password form is submitted,
		then it shows the expected error`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) { o.commandErrs[app.ChangePasswordCmdName] = tt.err })

			resp := e.post(t, "/profile/password", url.Values{"current_password": {"x"}, "new_password": {"y"}}, true)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			require.Contains(t, resp.Body, tt.expectedText)
		})
	}
}

func TestHandler_Reminders(t *testing.T) {
	t.Parallel()
	t.Run(`Given a server without ntfy,
	when the profile page is requested,
	then it shows the reminders with a notice`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, nil).get(t, "/profile?saved=reminders", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "S&#39;han desat els recordatoris.")
		require.Contains(t, resp.Body, `name="ntfy_topic" value="bonsai-pau"`)
		require.Contains(t, resp.Body, `name="reminders_at" value="09:00"`)
		require.Contains(t, resp.Body, "Aquest servidor no té ntfy configurat")
	})

	t.Run(`Given a server with ntfy,
	when the profile page is requested,
	then it shows no notice`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, func(o *envOptions) { o.reminders = true }).get(t, "/profile", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.NotContains(t, resp.Body, "Aquest servidor no té ntfy configurat")
	})

	t.Run(`Given a topic and a time,
	when the reminders form is submitted,
	then it saves them with the current language`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, nil)

		resp := e.post(t, "/profile/reminders", url.Values{"ntfy_topic": {"bonsai-pau"}, "reminders_at": {"08:15"}}, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/profile?saved=reminders", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.UpdateRemindersCmdName)[0].(app.UpdateRemindersCmd)
		require.True(t, ok)
		require.Equal(t, e.user.ID, cmd.UserID)
		require.Equal(t, "bonsai-pau", cmd.Topic)
		require.Equal(t, "08:15", cmd.ReminderAt)
		require.Equal(t, "ca", cmd.Locale)
	})

	tests := []struct {
		name, expectedText string
		err                error
	}{
		{name: "an invalid topic", err: user.ErrInvalidTopic, expectedText: "El topic només pot tenir lletres"},
		{name: "an invalid time", err: user.ErrInvalidReminderTime, expectedText: "Posa una hora vàlida."},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the reminders form is submitted,
		then it shows the error with the submitted values`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) { o.commandErrs[app.UpdateRemindersCmdName] = tt.err })

			resp := e.post(t, "/profile/reminders", url.Values{"ntfy_topic": {"bonsai pau"}, "reminders_at": {"9"}}, true)

			require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
			require.Contains(t, resp.Body, tt.expectedText)
			require.Contains(t, resp.Body, `name="ntfy_topic" value="bonsai pau"`)
		})
	}
}

func TestHandler_UpdateDosing(t *testing.T) {
	t.Parallel()
	t.Run(`Given the profile,
	when it is shown,
	then the automated watering has the defaults of the user`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, nil).get(t, "/profile", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `id="profile-water_litres" name="water_litres" value="10"`)
		require.Contains(t, resp.Body, `id="profile-mix_ml" name="mix_ml" value="60"`)
	})

	t.Run(`Given water and mix volumes,
	when the automated watering form is submitted,
	then it saves them`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, nil)

		resp := e.post(t, "/profile/dosing", url.Values{"water_litres": {"9,5"}, "mix_ml": {"45"}}, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/profile?saved=dosing#dosing", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.UpdateDosingCmdName)[0].(app.UpdateDosingCmd)
		require.True(t, ok)
		require.Equal(t, e.user.ID, cmd.UserID)
		require.Equal(t, app.DosingInput{WaterLitres: "9,5", MixMl: "45"}, cmd.Dosing)
		require.Contains(t, e.get(t, "/profile?saved=dosing", true).Body, "S&#39;ha desat el rec automatitzat.")
	})

	t.Run(`Given invalid volumes,
	when the automated watering form is submitted,
	then it shows the error with the submitted values`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) { o.commandErrs[app.UpdateDosingCmdName] = care.ErrInvalidDosing })

		resp := e.post(t, "/profile/dosing", url.Values{"water_litres": {"molta"}, "mix_ml": {"0"}}, true)

		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		require.Contains(t, resp.Body, "Posa els litres d&#39;aigua del rec")
		require.Contains(t, resp.Body, `name="water_litres" value="molta"`)
	})
}

func TestHandler_UpdateAlertThresholds(t *testing.T) {
	t.Parallel()
	form := url.Values{"postponements": {"5"}, "wire_on_months": {"4"}, "case_quiet_days": {"21"}, "tree_forgotten_days": {"90"}, "tree_no_photo_months": {"12"}}
	t.Run(`Given the profile,
	when it is shown,
	then the alerts have the thresholds of the user`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, nil).get(t, "/profile", true)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, `name="postponements" value="3" min="2" max="20"`)
		require.Contains(t, resp.Body, `name="wire_on_months" value="3" min="1" max="24"`)
		require.Contains(t, resp.Body, `name="case_quiet_days" value="14" min="1" max="365"`)
		require.Contains(t, resp.Body, `name="tree_forgotten_days" value="60" min="1" max="365"`)
		require.Contains(t, resp.Body, `name="tree_no_photo_months" value="6" min="1" max="24"`)
	})

	t.Run(`Given new thresholds,
	when the alerts form is submitted,
	then it saves them`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, nil)

		resp := e.post(t, "/profile/alerts", form, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/profile?saved=alerts#alerts", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.UpdateAlertThresholdsCmdName)[0].(app.UpdateAlertThresholdsCmd)
		require.True(t, ok)
		require.Equal(t, e.user.ID, cmd.UserID)
		require.Equal(t, app.AlertThresholdsInput{
			Postponements: "5", WireOnMonths: "4", CaseQuietDays: "21", TreeForgottenDays: "90", TreeNoPhotoMonths: "12",
		}, cmd.Thresholds)
		require.Contains(t, e.get(t, "/profile?saved=alerts", true).Body, "S&#39;han desat els avisos.")
	})

	t.Run(`Given invalid thresholds,
	when the alerts form is submitted,
	then it shows the error with the submitted values`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) { o.commandErrs[app.UpdateAlertThresholdsCmdName] = alert.ErrInvalidThresholds })

		resp := e.post(t, "/profile/alerts", url.Values{"postponements": {"molts"}}, true)

		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		require.Contains(t, resp.Body, "Posa números enters")
		require.Contains(t, resp.Body, `name="postponements" value="molts"`)
		require.Contains(t, resp.Body, `name="case_quiet_days" value=""`)
	})
}
