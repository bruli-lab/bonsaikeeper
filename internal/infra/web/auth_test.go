package web_test

import (
	"errors"
	"net/http"
	"net/url"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/stretchr/testify/require"
)

func TestHandler_AccessControl(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name             string
		path             string
		cookie           string
		setupRequired    bool
		queryErr         error
		expectedStatus   int
		expectedLocation string
	}{
		{name: "no users and the home page", path: "/", setupRequired: true, expectedStatus: http.StatusSeeOther, expectedLocation: "/setup"},
		{name: "a visitor and the home page", path: "/", expectedStatus: http.StatusSeeOther, expectedLocation: "/login"},
		{name: "a visitor and the profile page", path: "/profile", expectedStatus: http.StatusSeeOther, expectedLocation: "/login?next=%2Fprofile"},
		{name: "a malformed session cookie", path: "/", cookie: "nope", expectedStatus: http.StatusSeeOther, expectedLocation: "/login"},
		{name: "a broken session store", path: "/", cookie: "valid", queryErr: errors.New("db down"), expectedStatus: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the page is requested,
		then it answers with the expected status and location`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				o.setupRequired = tt.setupRequired
				o.queryErr = tt.queryErr
			})
			req := newRequest(t, http.MethodGet, tt.path, nil)
			switch tt.cookie {
			case "valid":
				e.logIn(req)
			case "":
			default:
				req.AddCookie(&http.Cookie{Name: "session", Value: tt.cookie})
			}

			resp := serve(e.handler, req)

			require.Equal(t, tt.expectedStatus, resp.StatusCode)
			require.Equal(t, tt.expectedLocation, resp.Header.Get("Location"))
		})
	}
}

func TestHandler_Setup(t *testing.T) {
	t.Parallel()
	t.Run(`Given no users,
	when the setup form is requested,
	then it renders the account form`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) { o.setupRequired = true })

		resp := e.get(t, "/setup", false)

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "Crea el teu compte")
		require.Contains(t, resp.Body, `action="/setup"`)
	})

	t.Run(`Given an existing user,
	when the setup form is requested,
	then it redirects to the login`, func(t *testing.T) {
		t.Parallel()

		resp := newEnv(t, nil).get(t, "/setup", false)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/login", resp.Header.Get("Location"))
	})

	t.Run(`Given no users and a valid account,
	when the setup form is submitted,
	then it creates the user with the default timezone, logs in and sets a secure session cookie`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) { o.setupRequired = true })
		form := url.Values{"name": {"Pau"}, "email": {"pau@example.com"}, "password": {"a-very-long-password"}}

		resp := e.post(t, "/setup", form, false)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/", resp.Header.Get("Location"))
		created := e.commandsOf(app.CreateUserCmdName)
		require.Len(t, created, 1)
		cmd, ok := created[0].(app.CreateUserCmd)
		require.True(t, ok)
		require.Equal(t, "pau@example.com", cmd.Email)
		require.Equal(t, "Pau", cmd.UserName)
		require.Equal(t, "Europe/Madrid", cmd.Timezone)
		login, ok := e.commandsOf(app.LogInCmdName)[0].(app.LogInCmd)
		require.True(t, ok)
		cookie := resp.sessionCookie()
		require.NotNil(t, cookie)
		require.Equal(t, login.Token.Value(), cookie.Value)
		require.True(t, cookie.HttpOnly)
		require.True(t, cookie.Secure)
		require.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
		require.Equal(t, 86400, cookie.MaxAge)
	})

	tests := []struct {
		name, expectedText string
		err                error
	}{
		{name: "a short password", err: user.ErrInvalidPassword, expectedText: "entre 8 i 128 caràcters"},
		{name: "a user created meanwhile", err: user.ErrRegistrationClosed, expectedText: "El registre està tancat."},
		{name: "an invalid email", err: user.ErrInvalidEmail, expectedText: "Escriu un correu electrònic vàlid."},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the setup form is submitted,
		then it shows the error, keeps the values and does not log in`, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				o.setupRequired = true
				o.commandErrs[app.CreateUserCmdName] = tt.err
			})

			resp := e.post(t, "/setup", url.Values{"name": {"Pau"}, "email": {"pau@example.com"}, "password": {"short"}}, false)

			require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
			require.Contains(t, resp.Body, tt.expectedText)
			require.Contains(t, resp.Body, `value="pau@example.com"`)
			require.NotContains(t, resp.Body, `value="short"`)
			require.Empty(t, e.commandsOf(app.LogInCmdName))
			require.Nil(t, resp.sessionCookie())
		})
	}

	t.Run(`Given an unexpected error,
	when the setup form is submitted,
	then it shows the error page`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			o.setupRequired = true
			o.commandErrs[app.CreateUserCmdName] = errors.New("db down")
		})

		resp := e.post(t, "/setup", url.Values{"name": {"Pau"}}, false)

		require.Equal(t, http.StatusInternalServerError, resp.StatusCode)
		require.Contains(t, resp.Body, "Alguna cosa ha fallat")
		require.NotContains(t, resp.Body, "db down")
	})
}

func TestHandler_Register(t *testing.T) {
	t.Parallel()
	t.Run(`Given closed registration,
	when the register page is requested or submitted,
	then it is not found and no user is created`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, nil)

		require.Equal(t, http.StatusNotFound, e.get(t, "/register", false).StatusCode)
		require.Equal(t, http.StatusNotFound, e.post(t, "/register", url.Values{"email": {"x@example.com"}}, false).StatusCode)
		require.Empty(t, e.commandsOf(app.CreateUserCmdName))
	})

	t.Run(`Given open registration,
	when a visitor registers,
	then the user is created and logged in`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) { o.registration = true })

		form := e.get(t, "/register", false)
		resp := e.post(t, "/register", url.Values{"name": {"Anna"}, "email": {"anna@example.com"}, "password": {"a-very-long-password"}}, false)

		require.Equal(t, http.StatusOK, form.StatusCode)
		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Len(t, e.commandsOf(app.CreateUserCmdName), 1)
		require.NotNil(t, resp.sessionCookie())
	})
}

func TestHandler_Login(t *testing.T) {
	t.Parallel()
	t.Run(`Given a visitor with a pending page,
	when the login form is requested,
	then it keeps only local next pages`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, nil)

		local := e.get(t, "/login?next=%2Fprofile", false)
		external := e.get(t, "/login?next=https%3A%2F%2Fevil.example", false)

		require.Equal(t, http.StatusOK, local.StatusCode)
		require.Contains(t, local.Body, `name="next" value="/profile"`)
		require.Contains(t, external.Body, `name="next" value="/"`)
	})

	t.Run(`Given a logged in user or no users,
	when the login form is requested,
	then it redirects to the home or the setup`, func(t *testing.T) {
		t.Parallel()

		loggedIn := newEnv(t, nil).get(t, "/login", true)
		noUsers := newEnv(t, func(o *envOptions) { o.setupRequired = true }).get(t, "/login", false)

		require.Equal(t, "/", loggedIn.Header.Get("Location"))
		require.Equal(t, "/setup", noUsers.Header.Get("Location"))
	})

	t.Run(`Given valid credentials,
	when the login form is submitted,
	then it sets the session cookie and goes to the pending page`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, nil)

		resp := e.post(t, "/login", url.Values{"email": {"pau@example.com"}, "password": {"a-very-long-password"}, "next": {"/profile"}}, false)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/profile", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.LogInCmdName)[0].(app.LogInCmd)
		require.True(t, ok)
		require.Equal(t, "pau@example.com", cmd.Email)
		require.Equal(t, cmd.Token.Value(), resp.sessionCookie().Value)
	})

	t.Run(`Given wrong credentials,
	when the login form is submitted,
	then it shows a generic error without a cookie`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) { o.commandErrs[app.LogInCmdName] = user.ErrInvalidCredentials })

		resp := e.post(t, "/login", url.Values{"email": {"pau@example.com"}, "password": {"wrong-but-long-password"}}, false)

		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		require.Contains(t, resp.Body, "El correu o la contrasenya no són correctes.")
		require.Nil(t, resp.sessionCookie())
	})

	t.Run(`Given five failed attempts for the same email,
	when the sixth attempt is submitted,
	then it is rejected without checking the credentials`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) { o.commandErrs[app.LogInCmdName] = user.ErrInvalidCredentials })
		form := url.Values{"email": {" Pau@Example.com"}, "password": {"wrong-but-long-password"}}
		for range 5 {
			require.Equal(t, http.StatusUnprocessableEntity, e.post(t, "/login", form, false).StatusCode)
		}

		resp := e.post(t, "/login", url.Values{"email": {"pau@example.com"}, "password": {"wrong-but-long-password"}}, false)
		other := e.post(t, "/login", url.Values{"email": {"anna@example.com"}, "password": {"wrong-but-long-password"}}, false)

		require.Equal(t, http.StatusTooManyRequests, resp.StatusCode)
		require.Contains(t, resp.Body, "Massa intents")
		require.Equal(t, http.StatusUnprocessableEntity, other.StatusCode)
		require.Len(t, e.commandsOf(app.LogInCmdName), 6)
	})
}

func TestHandler_Logout(t *testing.T) {
	t.Parallel()
	t.Run(`Given a logged in user,
	when the logout form is submitted,
	then it deletes the session, clears the cookie and goes to the login`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, nil)

		resp := e.post(t, "/logout", nil, true)

		require.Equal(t, http.StatusSeeOther, resp.StatusCode)
		require.Equal(t, "/login", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.LogOutCmdName)[0].(app.LogOutCmd)
		require.True(t, ok)
		require.Equal(t, e.token.Value(), cmd.Token.Value())
		require.Negative(t, resp.sessionCookie().MaxAge)
	})

	t.Run(`Given a logged in user,
	when another site submits the logout form,
	then it is forbidden`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, nil)
		req := newRequest(t, http.MethodPost, "/logout", url.Values{})
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		e.logIn(req)

		resp := serve(e.handler, req)

		require.Equal(t, http.StatusForbidden, resp.StatusCode)
		require.Empty(t, e.commandsOf(app.LogOutCmdName))
	})
}
