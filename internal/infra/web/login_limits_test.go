package web_test

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/stretchr/testify/require"
)

const (
	tunnelHeader  = "CF-Connecting-IP"
	attackerIP    = "203.0.113.7"
	visitorIP     = "198.51.100.9"
	attemptsLimit = 30
)

func (e *env) logInFrom(t *testing.T, clientIP, email string) int {
	t.Helper()
	req := newRequest(t, http.MethodPost, "/login", url.Values{"email": {email}, "password": {"wrong-but-long-password"}})
	req.Header.Set(tunnelHeader, clientIP)
	return serve(e.handler, req).StatusCode
}

func behindTunnel(o *envOptions) {
	o.clientIPHeader = tunnelHeader
	o.commandErrs[app.LogInCmdName] = user.ErrInvalidCredentials
}

func TestHandler_LoginLimitsBehindTunnel(t *testing.T) {
	t.Parallel()
	attempt := func(i int) string { return fmt.Sprintf("someone-%d@example.com", i) }
	tests := []struct {
		name           string
		header         string
		attacker       func(i int) string
		visitor        string
		expectedStatus int
	}{
		{
			name: "one client that used up its attempts, when another client logs in, then it can", header: tunnelHeader,
			attacker: func(int) string { return attackerIP }, visitor: visitorIP, expectedStatus: http.StatusUnprocessableEntity,
		},
		{
			name: "one client that used up its attempts, when it tries again, then it is rejected", header: tunnelHeader,
			attacker: func(int) string { return attackerIP }, visitor: attackerIP, expectedStatus: http.StatusTooManyRequests,
		},
		{
			name: "a client that changes its address inside an IPv6 network, when it tries again, then it is rejected", header: tunnelHeader,
			attacker: func(i int) string { return fmt.Sprintf("2001:db8:1:2::%x", i+1) }, visitor: "2001:db8:1:2:ffff::1",
			expectedStatus: http.StatusTooManyRequests,
		},
		{
			name: "one IPv6 network that used up its attempts, when another network logs in, then it can", header: tunnelHeader,
			attacker: func(i int) string { return fmt.Sprintf("2001:db8:1:2::%x", i+1) }, visitor: "2001:db8:1:3::1",
			expectedStatus: http.StatusUnprocessableEntity,
		},
		{
			name: "an IPv4 client that used up its attempts, when it comes back mapped to IPv6, then it is rejected", header: tunnelHeader,
			attacker: func(int) string { return attackerIP }, visitor: "::ffff:" + attackerIP, expectedStatus: http.StatusTooManyRequests,
		},
		{
			name: "headers that are not an address, when they change, then they share the direct client", header: tunnelHeader,
			attacker: func(i int) string { return fmt.Sprintf("not-an-address-%d", i) }, visitor: "another", expectedStatus: http.StatusTooManyRequests,
		},
		{
			name:     "no trusted header, when a client forges it, then it does not avoid the limit",
			attacker: func(i int) string { return fmt.Sprintf("203.0.113.%d", i+1) }, visitor: visitorIP, expectedStatus: http.StatusTooManyRequests,
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, func(o *envOptions) {
				behindTunnel(o)
				o.clientIPHeader = tt.header
			})
			for i := range attemptsLimit {
				require.Equal(t, http.StatusUnprocessableEntity, e.logInFrom(t, tt.attacker(i), attempt(i)))
			}

			status := e.logInFrom(t, tt.visitor, "pau@example.com")

			require.Equal(t, tt.expectedStatus, status)
		})
	}

	t.Run(`Given a client that used up the attempts of an email,
	when its owner logs in from another client,
	then the owner can and the first client is still rejected`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, behindTunnel)
		for range 5 {
			require.Equal(t, http.StatusUnprocessableEntity, e.logInFrom(t, attackerIP, "pau@example.com"))
		}

		require.Equal(t, http.StatusTooManyRequests, e.logInFrom(t, attackerIP, "pau@example.com"))
		require.Equal(t, http.StatusUnprocessableEntity, e.logInFrom(t, visitorIP, "pau@example.com"))
	})
}
