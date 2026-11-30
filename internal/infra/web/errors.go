package web

import (
	"errors"
	"net/http"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web/i18n"
)

var errUnexpectedResult = errors.New("unexpected query result")

type errorTarget interface {
	setError(message string)
}

func (f *authForm) setError(message string) {
	f.Error = message
}

var userErrors = []struct {
	err error
	key string
}{
	{err: user.ErrInvalidEmail, key: "error.invalid_email"},
	{err: user.ErrInvalidName, key: "error.invalid_name"},
	{err: user.ErrInvalidTimezone, key: "error.invalid_timezone"},
	{err: user.ErrInvalidCredentials, key: "error.invalid_credentials"},
	{err: user.ErrEmailInUse, key: "error.email_in_use"},
	{err: user.ErrRegistrationClosed, key: "error.registration_closed"},
}

func userErrorMessage(localizer i18n.Localizer, err error) (string, bool) {
	if errors.Is(err, user.ErrInvalidPassword) {
		return passwordError(localizer), true
	}
	for _, known := range userErrors {
		if errors.Is(err, known.err) {
			return localizer.T(known.key), true
		}
	}
	return "", false
}

func passwordError(localizer i18n.Localizer) string {
	return localizer.T("error.invalid_password", user.MinPasswordLength, user.MaxPasswordLength)
}

func passwordHint(localizer i18n.Localizer) string {
	return localizer.T("field.password_hint", user.MinPasswordLength, user.MaxPasswordLength)
}

func (a *server) formError(w http.ResponseWriter, r *http.Request, err error, target errorTarget, rerender func(status int)) {
	message, ok := userErrorMessage(localizerFrom(r.Context()), err)
	if !ok {
		a.fail(w, r, "Error handling form", err)
		return
	}
	target.setError(message)
	rerender(http.StatusUnprocessableEntity)
}

func (a *server) fail(w http.ResponseWriter, r *http.Request, msg string, err error) {
	a.opts.Log.ErrorContext(r.Context(), msg, "path", r.URL.Path, "err", err)
	a.render(w, r, http.StatusInternalServerError, &view{Template: "error.html", TitleKey: "error.unexpected.title"})
}
