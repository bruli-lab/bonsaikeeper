//go:build functional

package functional_test

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/tests/harness"
	"github.com/stretchr/testify/require"
)

func TestLoginLimitsBehindTunnel(t *testing.T) {
	t.Parallel()
	t.Run(`Given an app behind a tunnel and a stranger that used up its login attempts,
	when the owner logs in from another address,
	then the stranger is rejected and the owner gets in`, func(t *testing.T) {
		t.Parallel()
		app := harness.Start(t, &harness.Options{DatabaseURL: harness.NewDatabase(t, adminURL), Env: []string{"CLIENT_IP_HEADER=CF-Connecting-IP"}})
		setUpOwner(t, app)
		client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		logIn := func(clientIP, email, password string) int {
			form := url.Values{"email": {email}, "password": {password}}
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, app.BaseURL+"/login", strings.NewReader(form.Encode()))
			require.NoError(t, err)
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("CF-Connecting-IP", clientIP)
			resp, err := client.Do(req)
			require.NoError(t, err)
			require.NoError(t, resp.Body.Close())
			return resp.StatusCode
		}

		rejected := 0
		for i := range 45 {
			if logIn("203.0.113.7", fmt.Sprintf("stranger-%d@example.com", i), "wrong-but-long-password") == http.StatusTooManyRequests {
				rejected++
			}
		}

		require.Positive(t, rejected)
		require.Equal(t, http.StatusSeeOther, logIn("198.51.100.9", ownerEmail, ownerPassword))
	})
}
