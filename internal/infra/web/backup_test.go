package web_test

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/backup"
	"github.com/stretchr/testify/require"
)

func backupForm() url.Values {
	return url.Values{
		"backup_endpoint": {"https://s3.example.com"}, "backup_region": {"us-east-1"}, "backup_bucket": {"typed-bucket"}, "backup_folder": {"bonsai"},
		"backup_access_key": {"key"}, "backup_secret": {"hidden-secret"}, "backup_frequency": {"quarterly"}, "backup_run_at": {"04:30"},
	}
}

func TestHandler_BackupPanel(t *testing.T) {
	t.Parallel()
	moment := time.Date(2026, time.December, 24, 18, 5, 0, 0, time.UTC)
	stored := app.BackupView{Saved: true, Bucket: "bonsai-copy", Frequency: "monthly", RunAt: "03:00"}
	tests := []struct {
		name     string
		disabled bool
		change   func(v *app.BackupView)
		expected []string
		absent   []string
	}{
		{name: "backups disabled in the server", disabled: true, absent: []string{`id="backup"`}},
		{
			name: "a copy done", change: func(v *app.BackupView) {
				v.SucceededAt, v.Photos, v.Bytes, v.NextAt = moment, 12, 3<<20, time.Date(2099, time.January, 24, 3, 0, 0, 0, time.UTC)
			},
			expected: []string{"Última còpia: 24/12/2026 18:05 · 12 fotos, 3 MB en total", "Propera còpia: 24/01/2099 03:00", "Fes-la ara", `value="monthly" selected`},
			absent:   []string{"Encara no s&#39;ha fet cap còpia"},
		},
		{
			name: "a copy running", change: func(v *app.BackupView) { v.StartedAt = moment },
			expected: []string{"La còpia s&#39;està fent des del 24/12/2026 18:05."}, absent: []string{"Fes-la ara"},
		},
		{
			name: "a failing copy", change: func(v *app.BackupView) { v.FailedSince, v.Reason = moment, "denied" },
			expected: []string{"La còpia falla des del 24/12/2026 18:05. L&#39;S3 no accepta la clau", "Encara no s&#39;ha fet cap còpia"},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when the profile is requested,
		then it shows the state of the copy`, func(t *testing.T) {
			t.Parallel()
			view := stored
			if tt.change != nil {
				tt.change(&view)
			}
			resp := newEnv(t, func(o *envOptions) { o.backups, o.backup = !tt.disabled, view }).get(t, "/profile", true)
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

func TestHandler_BackupForms(t *testing.T) {
	t.Parallel()
	t.Run(`Given the backup form,
	when it is saved, requested and deleted,
	then each command is for the logged in user`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) { o.backups = true })
		resp := e.post(t, "/profile/backup", backupForm(), true)
		require.Equal(t, "/profile?saved=backup#backup", resp.Header.Get("Location"))
		cmd, ok := e.commandsOf(app.SaveBackupCmdName)[0].(app.SaveBackupCmd)
		require.True(t, ok)
		require.Equal(t, e.user.ID, cmd.OwnerID)
		require.Equal(t, "hidden-secret", cmd.Input.Secret.Value())
		require.Equal(t, "quarterly", cmd.Frequency)

		resp = e.post(t, "/profile/backup/run", nil, true)
		require.Equal(t, "/profile?saved=backup_requested#backup", resp.Header.Get("Location"))
		require.Len(t, e.commandsOf(app.RequestBackupCmdName), 1)
		resp = e.post(t, "/profile/backup/delete", nil, true)
		require.Equal(t, "/profile?saved=backup_deleted#backup", resp.Header.Get("Location"))
		require.Len(t, e.commandsOf(app.DeleteBackupCmdName), 1)
	})

	t.Run(`Given an invalid form,
	when it is saved,
	then it shows the error with the typed values but never the secret`, func(t *testing.T) {
		t.Parallel()
		e := newEnv(t, func(o *envOptions) {
			o.backups = true
			o.commandErrs[app.SaveBackupCmdName] = backup.ErrSamePlace
		})
		resp := e.post(t, "/profile/backup", backupForm(), true)
		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
		require.Contains(t, resp.Body, "Aquest és l&#39;S3 de l&#39;app mateixa")
		require.Contains(t, resp.Body, `value="typed-bucket"`)
		require.NotContains(t, resp.Body, "hidden-secret")
	})

	t.Run(`Given a storage that cannot be reached,
	when the connection is tested with and without JavaScript,
	then neither reveals which internal cause it was`, func(t *testing.T) {
		t.Parallel()
		const generic = "verificar la connexió"
		revealing := []string{"no accepta la clau", "No es pot connectar", "El bucket no existeix", "ha rebutjat la petició"}
		for name, cause := range map[string]error{
			"unreachable": backup.ErrUnreachable, "denied": backup.ErrDenied, "bucket": backup.ErrBucketNotFound, "rejected": backup.ErrRejected,
		} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				e := newEnv(t, func(o *envOptions) {
					o.backups = true
					o.commandErrs[app.TestBackupCmdName] = cause
				})
				resp := e.post(t, "/profile/backup/test", backupForm(), true)
				require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
				require.Contains(t, resp.Body, generic)

				req := newRequest(t, http.MethodPost, "/profile/backup/test", backupForm())
				req.Header.Set("X-Requested-With", "fetch")
				e.logIn(req)
				resp = serve(e.handler, req)
				require.Equal(t, http.StatusOK, resp.StatusCode)
				require.JSONEq(t, `{"ok":false,"message":"No s'ha pogut verificar la connexió amb l'S3. Revisa l'adreça, la regió, el bucket i les claus."}`, resp.Body)
				for _, text := range revealing {
					require.NotContains(t, resp.Body, text)
				}
			})
		}
	})

	t.Run(`Given a storage that works,
	when the connection is tested,
	then it says so`, func(t *testing.T) {
		t.Parallel()
		resp := newEnv(t, func(o *envOptions) { o.backups = true }).post(t, "/profile/backup/test", backupForm(), true)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Contains(t, resp.Body, "La connexió funciona")
	})

	t.Run(`Given a failing copy,
	when the alerts are requested,
	then the alert links to the profile`, func(t *testing.T) {
		t.Parallel()
		resp := newEnv(t, func(o *envOptions) {
			o.alerts = app.AlertsView{Today: "2026-12-24", Active: []app.AlertView{{Kind: "backup_failing", Fingerprint: "b", Name: "bucket", Since: "2026-12-23"}}}
		}).get(t, "/alerts", true)
		require.Contains(t, resp.Body, "La còpia automàtica falla des del 23/12/2026. El bucket no existeix.")
		require.Contains(t, resp.Body, `href="/profile#backup"`)
	})
}
