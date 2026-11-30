//go:build functional

package functional_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/tests/harness"
	"github.com/stretchr/testify/require"
)

const (
	ownerEmail    = "pau@example.com"
	ownerPassword = "a-very-long-password"
	newPassword   = "another-long-password"
)

func setUpOwner(t *testing.T, app *harness.App) *harness.Browser {
	t.Helper()
	browser := harness.NewBrowser(t)
	page := browser.Get(t, app.BaseURL+"/")
	require.Equal(t, "/setup", page.Path)
	page = browser.Post(t, app.BaseURL+"/setup", url.Values{"name": {"Pau"}, "email": {ownerEmail}, "password": {ownerPassword}})
	require.Equal(t, http.StatusOK, page.Status)
	require.Equal(t, "/", page.Path)
	require.Contains(t, page.Body, "Hola, Pau!")
	return browser
}

func logIn(t *testing.T, app *harness.App, password string) (*harness.Browser, harness.Page) {
	t.Helper()
	browser := harness.NewBrowser(t)
	page := browser.Post(t, app.BaseURL+"/login", url.Values{"email": {ownerEmail}, "password": {password}, "next": {"/"}})
	return browser, page
}

func TestAppStartsAndServesTheWeb(t *testing.T) {
	t.Parallel()
	t.Run(`Given an empty database,
	when the app starts twice,
	then it applies the migrations once and answers the health checks`, func(t *testing.T) {
		t.Parallel()
		dsn := harness.NewDatabase(t, adminURL)
		app := harness.Start(t, &harness.Options{DatabaseURL: dsn})
		browser := harness.NewBrowser(t)

		require.Equal(t, http.StatusOK, browser.Get(t, app.BaseURL+"/healthz").Status)
		require.Zero(t, app.Stop())
		require.Contains(t, app.Logs(), "Database migrations applied")

		restarted := harness.Start(t, &harness.Options{DatabaseURL: dsn})
		require.Equal(t, http.StatusOK, browser.Get(t, restarted.BaseURL+"/readyz").Status)
		require.Contains(t, restarted.Logs(), "Database schema is up to date")
	})
}

func TestOwnerAccount(t *testing.T) {
	t.Parallel()
	t.Run(`Given an empty database,
	when the owner sets up the account, logs out and logs in again,
	then the setup is closed, wrong passwords are rejected and the session survives a restart`, func(t *testing.T) {
		t.Parallel()
		dsn := harness.NewDatabase(t, adminURL)
		app := harness.Start(t, &harness.Options{DatabaseURL: dsn})
		owner := setUpOwner(t, app)

		visitor := harness.NewBrowser(t)
		require.Equal(t, "/login", visitor.Get(t, app.BaseURL+"/setup").Path)
		page := visitor.Post(t, app.BaseURL+"/setup", url.Values{"name": {"Intrús"}, "email": {"other@example.com"}, "password": {ownerPassword}})
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		require.Contains(t, page.Body, "El registre està tancat.")
		require.Equal(t, http.StatusNotFound, visitor.Get(t, app.BaseURL+"/register").Status)

		_, page = logIn(t, app, "a-wrong-but-long-password")
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		require.Contains(t, page.Body, "El correu o la contrasenya no són correctes.")

		page = owner.Post(t, app.BaseURL+"/logout", url.Values{})
		require.Equal(t, "/login", page.Path)
		require.Equal(t, "/login", owner.Get(t, app.BaseURL+"/").Path)

		page = owner.Post(t, app.BaseURL+"/login", url.Values{"email": {"PAU@example.com"}, "password": {ownerPassword}, "next": {"/profile"}})
		require.Equal(t, "/profile", page.Path)
		require.Contains(t, page.Body, ownerEmail)

		require.Zero(t, app.Stop())
		restarted := harness.Start(t, &harness.Options{DatabaseURL: dsn})
		page = owner.Get(t, restarted.BaseURL+"/")
		require.Equal(t, "/", page.Path)
		require.Contains(t, page.Body, "Hola, Pau!")
	})
}

func TestProfileAndPassword(t *testing.T) {
	t.Parallel()
	t.Run(`Given the owner logged in on two devices,
	when the profile is updated and the password is changed on the first one,
	then the second device is logged out and only the new password works`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL)})
		phone := setUpOwner(t, app)
		laptop, page := logIn(t, app, ownerPassword)
		require.Equal(t, "/", page.Path)

		page = phone.Post(t, app.BaseURL+"/profile", url.Values{"name": {"Pau Bonsai"}, "timezone": {"Atlantic/Canary"}})
		require.Equal(t, "/profile?saved=profile", page.Path)
		require.Contains(t, page.Body, `<option value="Atlantic/Canary" selected>`)
		require.Contains(t, phone.Get(t, app.BaseURL+"/").Body, "Hola, Pau Bonsai!")

		page = phone.Post(t, app.BaseURL+"/profile/password", url.Values{"current_password": {"a-wrong-but-long-password"}, "new_password": {newPassword}})
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		page = phone.Post(t, app.BaseURL+"/profile/password", url.Values{"current_password": {ownerPassword}, "new_password": {newPassword}})
		require.Equal(t, "/profile?saved=password", page.Path)

		require.Equal(t, "/", phone.Get(t, app.BaseURL+"/").Path)
		require.Equal(t, "/login", laptop.Get(t, app.BaseURL+"/").Path)
		_, page = logIn(t, app, ownerPassword)
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		_, page = logIn(t, app, newPassword)
		require.Equal(t, "/", page.Path)
	})
}

func TestLanguage(t *testing.T) {
	t.Parallel()
	t.Run(`Given the owner logged in,
	when the language is changed to English,
	then the pages are rendered in English`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL)})
		owner := setUpOwner(t, app)

		page := owner.Post(t, app.BaseURL+"/locale", url.Values{"locale": {"en"}, "redirect": {"/profile"}})

		require.Equal(t, "/profile", page.Path)
		require.Contains(t, page.Body, "Change password")
		require.Contains(t, owner.Get(t, app.BaseURL+"/").Body, "Welcome to bonsaiKeeper")
	})
}

func TestOpenRegistration(t *testing.T) {
	t.Parallel()
	t.Run(`Given open registration and an owner,
	when another person signs up,
	then a second account is created and the same email is rejected`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL), Registration: true})
		setUpOwner(t, app)
		anna := harness.NewBrowser(t)

		page := anna.Post(t, app.BaseURL+"/register", url.Values{"name": {"Anna"}, "email": {"anna@example.com"}, "password": {ownerPassword}})
		require.Equal(t, "/", page.Path)
		require.Contains(t, page.Body, "Hola, Anna!")

		page = harness.NewBrowser(t).Post(t, app.BaseURL+"/register", url.Values{"name": {"Anna 2"}, "email": {"anna@example.com"}, "password": {ownerPassword}})
		require.Equal(t, http.StatusUnprocessableEntity, page.Status)
		require.Contains(t, page.Body, "Ja hi ha un compte amb aquest correu.")
	})
}
