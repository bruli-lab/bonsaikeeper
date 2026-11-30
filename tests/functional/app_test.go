//go:build functional

package functional_test

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/tests/harness"
	"github.com/stretchr/testify/require"
)

func get(t *testing.T, client *http.Client, target string) (status int, body string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, target, http.NoBody)
	require.NoError(t, err)
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer func() {
		_ = resp.Body.Close()
	}()
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(data)
}

func TestAppStartsAndServesTheWeb(t *testing.T) {
	t.Run(`Given an empty database,
	when the app starts twice and the language is changed,
	then it applies the migrations, serves the pages in both languages and stops cleanly`, func(t *testing.T) {
		app := harness.Start(t, &harness.Options{DatabaseURL: databaseURL})
		jar, err := cookiejar.New(nil)
		require.NoError(t, err)
		client := &http.Client{Jar: jar}

		status, body := get(t, client, app.BaseURL+"/healthz")
		require.Equal(t, http.StatusOK, status)
		require.Equal(t, "ok", body)

		status, body = get(t, client, app.BaseURL+"/")
		require.Equal(t, http.StatusOK, status)
		require.Contains(t, body, "Benvingut a bonsaiKeeper")

		form := url.Values{"locale": {"en"}, "redirect": {"/"}}
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, app.BaseURL+"/locale", strings.NewReader(form.Encode()))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		resp, err := client.Do(req)
		require.NoError(t, err)
		page, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		_ = resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, string(page), "Welcome to bonsaiKeeper")

		require.Zero(t, app.Stop())
		require.Contains(t, app.Logs(), "Database migrations applied")

		restarted := harness.Start(t, &harness.Options{DatabaseURL: databaseURL})
		status, _ = get(t, client, restarted.BaseURL+"/readyz")
		require.Equal(t, http.StatusOK, status)
		require.Contains(t, restarted.Logs(), "Database schema is up to date")
	})
}
