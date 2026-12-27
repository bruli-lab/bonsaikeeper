package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/session"
	"github.com/google/uuid"
)

const sessionCookie = "session"

type userKey struct{}

type tokenKey struct{}

type authForm struct {
	Email        string
	Name         string
	Next         string
	Error        string
	CanRegister  bool
	PasswordHint string
}

func currentUser(ctx context.Context) (app.UserView, bool) {
	u, ok := ctx.Value(userKey{}).(app.UserView)
	return u, ok
}

func currentToken(ctx context.Context) session.Token {
	token, _ := ctx.Value(tokenKey{}).(session.Token)
	return token
}

func (a *server) authenticate(r *http.Request) (*http.Request, error) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return r, app.ErrUnauthenticated
	}
	token, err := session.ParseToken(cookie.Value)
	if err != nil {
		return r, app.ErrUnauthenticated
	}
	result, err := a.opts.Queries.Handle(r.Context(), app.FindSessionUserQuery{Token: token, Now: time.Now()})
	if err != nil {
		return r, err
	}
	u, ok := result.(app.UserView)
	if !ok {
		return r, errUnexpectedResult
	}
	ctx := context.WithValue(context.WithValue(r.Context(), userKey{}, u), tokenKey{}, token)
	return r.WithContext(ctx), nil
}

func (a *server) requireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authenticated, err := a.authenticate(r)
		switch {
		case errors.Is(err, app.ErrUnauthenticated):
			a.clearSessionCookie(w)
			a.redirectToLogin(w, r)
		case err != nil:
			a.fail(w, r, "Error authenticating request", err)
		default:
			next.ServeHTTP(w, authenticated)
		}
	})
}

func (a *server) optionalUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if authenticated, err := a.authenticate(r); err == nil {
			r = authenticated
		}
		next.ServeHTTP(w, r)
	})
}

func (a *server) redirectToLogin(w http.ResponseWriter, r *http.Request) {
	required, err := a.setupRequired(r.Context())
	if err != nil {
		a.fail(w, r, "Error checking setup", err)
		return
	}
	if required {
		http.Redirect(w, r, "/setup", http.StatusSeeOther)
		return
	}
	target := "/login"
	if r.Method == http.MethodGet && r.URL.RequestURI() != "/" {
		target += "?" + url.Values{"next": {r.URL.RequestURI()}}.Encode()
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (a *server) setupRequired(ctx context.Context) (bool, error) {
	result, err := a.opts.Queries.Handle(ctx, app.SetupRequiredQuery{})
	if err != nil {
		return false, err
	}
	required, ok := result.(bool)
	if !ok {
		return false, errUnexpectedResult
	}
	return required, nil
}

func (a *server) redirectIfLoggedIn(w http.ResponseWriter, r *http.Request) bool {
	if _, err := a.authenticate(r); err == nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return true
	}
	return false
}

func (a *server) setupForm(w http.ResponseWriter, r *http.Request) {
	required, err := a.setupRequired(r.Context())
	if err != nil {
		a.fail(w, r, "Error checking setup", err)
		return
	}
	if !required {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	a.renderAuth(w, r, http.StatusOK, "setup.html", "auth.setup.title", &authForm{})
}

func (a *server) setup(w http.ResponseWriter, r *http.Request) {
	a.createAccount(w, r, "setup.html", "auth.setup.title")
}

func (a *server) registerForm(w http.ResponseWriter, r *http.Request) {
	if !a.opts.RegistrationEnabled {
		a.notFound(w, r)
		return
	}
	if a.redirectIfLoggedIn(w, r) {
		return
	}
	a.renderAuth(w, r, http.StatusOK, "register.html", "auth.register.title", &authForm{})
}

func (a *server) register(w http.ResponseWriter, r *http.Request) {
	if !a.opts.RegistrationEnabled {
		a.notFound(w, r)
		return
	}
	a.createAccount(w, r, "register.html", "auth.register.title")
}

func (a *server) createAccount(w http.ResponseWriter, r *http.Request, template, titleKey string) {
	form := &authForm{Email: r.PostFormValue("email"), Name: r.PostFormValue("name")}
	if !a.clientLimits.Allow(a.clientKey(r)) {
		form.Error = localizerFrom(r.Context()).T("error.too_many_attempts")
		a.renderAuth(w, r, http.StatusTooManyRequests, template, titleKey, form)
		return
	}
	password := r.PostFormValue("password")
	cmd := app.CreateUserCmd{
		ID: uuid.New(), Email: form.Email, UserName: form.Name, Password: password, Timezone: a.opts.DefaultTimezone, At: time.Now(),
	}
	if _, err := a.opts.Commands.Handle(r.Context(), cmd); err != nil {
		a.formError(w, r, err, form, func(status int) { a.renderAuth(w, r, status, template, titleKey, form) })
		return
	}
	if err := a.startSession(w, r, form.Email, password); err != nil {
		a.fail(w, r, "Error starting the first session", err)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *server) loginForm(w http.ResponseWriter, r *http.Request) {
	if a.redirectIfLoggedIn(w, r) {
		return
	}
	required, err := a.setupRequired(r.Context())
	if err != nil {
		a.fail(w, r, "Error checking setup", err)
		return
	}
	if required {
		http.Redirect(w, r, "/setup", http.StatusSeeOther)
		return
	}
	a.renderAuth(w, r, http.StatusOK, "login.html", "auth.login.title", &authForm{Next: localPath(r.URL.Query().Get("next"))})
}

func (a *server) login(w http.ResponseWriter, r *http.Request) {
	form := &authForm{Email: r.PostFormValue("email"), Next: localPath(r.PostFormValue("next"))}
	client := a.clientKey(r)
	emailKey := client + " " + strings.ToLower(strings.TrimSpace(form.Email))
	if !a.clientLimits.Allow(client) || !a.loginLimits.Allow(emailKey) {
		form.Error = localizerFrom(r.Context()).T("error.too_many_attempts")
		a.renderAuth(w, r, http.StatusTooManyRequests, "login.html", "auth.login.title", form)
		return
	}
	if err := a.startSession(w, r, form.Email, r.PostFormValue("password")); err != nil {
		a.formError(w, r, err, form, func(status int) { a.renderAuth(w, r, status, "login.html", "auth.login.title", form) })
		return
	}
	http.Redirect(w, r, form.Next, http.StatusSeeOther)
}

func (a *server) startSession(w http.ResponseWriter, r *http.Request, email, password string) error {
	token, err := session.GenerateToken()
	if err != nil {
		return err
	}
	if _, err = a.opts.Commands.Handle(r.Context(), app.LogInCmd{Email: email, Password: password, Token: token, At: time.Now()}); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token.Value(),
		Path:     "/",
		MaxAge:   int(a.opts.SessionTTL.Seconds()),
		HttpOnly: true,
		Secure:   a.opts.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	return nil
}

func (a *server) logout(w http.ResponseWriter, r *http.Request) {
	if _, err := a.opts.Commands.Handle(r.Context(), app.LogOutCmd{Token: currentToken(r.Context())}); err != nil {
		a.fail(w, r, "Error logging out", err)
		return
	}
	a.clearSessionCookie(w)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (a *server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   a.opts.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (a *server) renderAuth(w http.ResponseWriter, r *http.Request, status int, template, titleKey string, form *authForm) {
	form.CanRegister = a.opts.RegistrationEnabled
	form.PasswordHint = passwordHint(localizerFrom(r.Context()))
	a.render(w, r, status, &view{Template: template, Root: "auth", TitleKey: titleKey, Data: form})
}
