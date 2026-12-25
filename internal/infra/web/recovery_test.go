package web_test

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/backup"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/stretchr/testify/require"
)

func TestHandler_RecoveryPanel(t *testing.T) {
	t.Parallel()
	moment := time.Date(2026, time.December, 25, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name     string
		view     app.BackupView
		expected []string
		absent   []string
	}{
		{
			name: "an empty app without settings", view: app.BackupView{NoTrees: true, Recovery: app.RecoveryView{Possible: true}},
			expected: []string{"omple les dades de l&#39;S3 on la tens"}, absent: []string{`href="/profile/recovery"`},
		},
		{
			name: "an empty app with settings", view: app.BackupView{Saved: true, NoTrees: true, Recovery: app.RecoveryView{Possible: true}},
			expected: []string{`href="/profile/recovery"`, "mentre no hi hagi cap arbre"}, absent: []string{"Fes-la ara"},
		},
		{
			name:     "a recovery of the photos",
			view:     app.BackupView{Saved: true, Recovery: app.RecoveryView{Copy: "2026-12-24", StartedAt: moment, Loaded: true, Photos: 3, Total: 9}},
			expected: []string{"còpia del 24/12/2026 ja hi són", "3 de 9"}, absent: []string{`href="/profile/recovery"`},
		},
		{
			name: "a failure before the data", expected: []string{"no s&#39;ha canviat res. Aquesta còpia no es pot llegir.", `href="/profile/recovery"`},
			view: app.BackupView{Saved: true, NoTrees: true, Recovery: app.RecoveryView{Possible: true, Copy: "2026-12-24", FailedSince: moment, Reason: "invalid"}},
		},
		{
			name: "a failure with the photos", expected: []string{"les fotos s&#39;han aturat: 3 de 9", "Torna-ho a provar"},
			view: app.BackupView{Saved: true, Recovery: app.RecoveryView{Copy: "2026-12-24", Loaded: true, FailedSince: moment, Reason: "denied", Photos: 3, Total: 9}},
		},
		{
			name: "a finished one", expected: []string{"S&#39;ha recuperat la còpia del 24/12/2026: 8 fotos.", "no es podien llegir: 1"},
			view: app.BackupView{Saved: true, Recovery: app.RecoveryView{Copy: "2026-12-24", Loaded: true, FinishedAt: moment, Photos: 8, Missing: 1, Total: 9}},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the profile is requested,
		then it shows the state of the recovery`, func(t *testing.T) {
			t.Parallel()
			resp := newEnv(t, func(o *envOptions) { o.backups, o.backup = true, tt.view }).get(t, "/profile", true)
			require.Equal(t, http.StatusOK, resp.StatusCode)
			for _, text := range tt.expected {
				require.Contains(t, resp.Body, text)
			}
			for _, text := range tt.absent {
				require.NotContains(t, resp.Body, text)
			}
		})
	}
}

func TestHandler_Recovery(t *testing.T) {
	t.Parallel()
	t.Run(`Given two copies,
	when they are listed, one is opened and it is recovered,
	then each page leads to the next one`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			o.backups = true
			o.copies = app.CopiesView{Possible: true, Copies: []app.CopyView{{Day: "2026-12-25", Bytes: 1 << 20}, {Day: "2026-12-24"}}}
			o.copy = app.CopyContentView{Possible: true, Day: "2026-12-25", Trees: 12, Photos: 34}
		})
		list := e.get(t, "/profile/recovery", true)
		require.Contains(t, list.Body, `href="/profile/recovery/2026-12-25"`)
		require.Contains(t, list.Body, "25/12/2026")
		page := e.get(t, "/profile/recovery/2026-12-25", true)
		require.Contains(t, page.Body, "Arbres: 12")
		require.Contains(t, page.Body, `name="copy" value="2026-12-25"`)
		require.Empty(t, e.commandsOf(app.RequestRecoveryCmdName))

		resp := e.post(t, "/profile/recovery", url.Values{"copy": {"2026-12-25"}}, true)
		require.Equal(t, "/profile?saved=recovery#backup", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.RequestRecoveryCmdName)[0].(app.RequestRecoveryCmd)
		require.True(t, ok)
		require.Equal(t, e.user.ID, cmd.OwnerID)
		require.Equal(t, "2026-12-25", cmd.Copy)
	})

	t.Run(`Given an app with data,
	when the copies are listed, one is opened and it is recovered anyway,
	then they can be seen but not recovered`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			o.backups, o.backup = true, app.BackupView{Saved: true}
			o.copies = app.CopiesView{Copies: []app.CopyView{{Day: "2026-12-25"}}}
			o.copy = app.CopyContentView{Day: "2026-12-25", Trees: 12}
			o.commandErrs[app.RequestRecoveryCmdName] = backup.ErrNotEmpty
		})
		require.Contains(t, e.get(t, "/profile/recovery", true).Body, `href="/profile/recovery/2026-12-25"`)
		page := e.get(t, "/profile/recovery/2026-12-25", true)
		require.Contains(t, page.Body, "Arbres: 12")
		require.Contains(t, page.Body, "només pots mirar les còpies")
		require.NotContains(t, page.Body, `action="/profile/recovery"`)
		resp := e.post(t, "/profile/recovery", url.Values{"copy": {"2026-12-25"}}, true)
		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		require.Contains(t, resp.Body, "L&#39;app ja té dades")
	})

	t.Run(`Given a member and then a copy that cannot be read,
	when the recovery is requested,
	then the first goes back to the profile and the second says why`, func(t *testing.T) {
		t.Parallel()
		for expected, err := range map[int]error{http.StatusSeeOther: user.ErrForbidden, http.StatusUnprocessableEntity: backup.ErrNewerCopy} {
			e := newEnv(t, func(o *envOptions) {
				o.backups = true
				o.commandErrs[app.RequestRecoveryCmdName] = err
			})
			require.Equal(t, expected, e.post(t, "/profile/recovery", url.Values{"copy": {"2026-12-25"}}, true).StatusCode)
		}
	})

	t.Run(`Given backups disabled in the server,
	when the recovery is requested,
	then it does not exist`, func(t *testing.T) {
		t.Parallel()
		require.Equal(t, http.StatusNotFound, newEnv(t, func(*envOptions) {}).get(t, "/profile/recovery", true).StatusCode)
	})
}
