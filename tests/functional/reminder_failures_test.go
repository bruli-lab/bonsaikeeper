//go:build functional

package functional_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/tests/harness"
	"github.com/stretchr/testify/require"
)

func TestReminderFailures(t *testing.T) {
	t.Parallel()
	t.Run(`Given the owner with a pinching due today and ntfy failing,
	when the reminder time comes, ntfy starts to reject it and then works again,
	then the alerts say that the reminders are not sent and why, and the alert goes away once the reminder is sent`, func(t *testing.T) {
		t.Parallel()
		var status, sent atomic.Int32
		status.Store(http.StatusBadGateway)
		ntfy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			code := int(status.Load())
			if code == http.StatusOK {
				sent.Add(1)
			}
			w.WriteHeader(code)
		}))
		t.Cleanup(ntfy.Close)
		app := harness.Start(t, &harness.Options{
			DatabaseURL: harness.NewDatabase(t, adminURL),
			Env:         []string{"NTFY_URL=" + ntfy.URL, "NTFY_USER=bonsai", "NTFY_PASSWORD=secret", "REMINDER_TICK=200ms"},
		})
		owner := setUpOwner(t, app)
		juniper := speciesOption(t, owner.Get(t, app.BaseURL+"/trees/new").Body, "Savina pudenta")
		bigJuniper := addTree(t, owner, app, "Savina gran", juniper, "active")
		day := today(t)
		owner.Post(t, app.BaseURL+"/planned-works/new", url.Values{"trees": {bigJuniper}, "kind": {"pinching"}, "on": {day.Format(time.DateOnly)}})
		require.NotContains(t, owner.Get(t, app.BaseURL+"/alerts").Body, "Els recordatoris no s&#39;envien")
		owner.Post(t, app.BaseURL+"/profile/reminders", url.Values{"ntfy_topic": {harness.Topic()}, "reminders_at": {"00:00"}})
		alerts := func() string { return owner.Get(t, app.BaseURL+"/alerts").Body }
		shows := func(text string) func() bool {
			return func() bool { return strings.Contains(alerts(), text) }
		}
		since := "Els recordatoris no s&#39;envien des del " + day.Format("02/01/2006")

		require.Eventually(t, shows(since+": no es pot connectar amb ntfy"), 10*time.Second, 100*time.Millisecond)

		status.Store(http.StatusForbidden)
		require.Eventually(t, shows(since+": ntfy els rebutja. Revisa el topic del perfil"), 10*time.Second, 100*time.Millisecond)

		status.Store(http.StatusOK)
		require.Eventually(t, func() bool { return !strings.Contains(alerts(), since) }, 10*time.Second, 100*time.Millisecond)
		require.Contains(t, alerts(), "Avui toca: Pinçat")
		require.Equal(t, int32(1), sent.Load())
	})
}
