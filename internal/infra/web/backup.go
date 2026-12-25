package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/backup"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web/i18n"
)

const (
	backupTestTimeout = 20 * time.Second
	backupPath        = "/profile"
)

type backupPanel struct {
	app.BackupView
	Frequencies []backup.Frequency
	Running     string
	Last        string
	Copied      string
	Failure     string
	Next        string
	Recovering  *recoveryPanel
	Error       string
	Tested      bool
}

func (a *server) backupPanel(r *http.Request) (*backupPanel, error) {
	u, _ := currentUser(r.Context())
	result, err := a.opts.Queries.Handle(r.Context(), app.FindBackupQuery{OwnerID: u.ID})
	if err != nil {
		return nil, err
	}
	v, ok := result.(app.BackupView)
	if !ok {
		return nil, errUnexpectedResult
	}
	localizer := localizerFrom(r.Context())
	panel := &backupPanel{BackupView: v, Frequencies: backup.Frequencies, Recovering: newRecoveryPanel(localizer, &v.Recovery)}
	if !v.StartedAt.IsZero() {
		panel.Running = localizer.T("backup.running", formatMoment(localizer.Locale(), v.StartedAt))
	} else if v.Requested && !v.NoTrees {
		panel.Running = localizer.T("backup.requested")
	}
	if !v.SucceededAt.IsZero() {
		panel.Last = localizer.T("backup.last", formatMoment(localizer.Locale(), v.SucceededAt))
		panel.Copied = localizer.T("backup.copied", v.Photos, localizer.Num(float64(v.Bytes)/(1<<20)))
	}
	if !v.FailedSince.IsZero() {
		panel.Failure = localizer.T("backup.failing", formatMoment(localizer.Locale(), v.FailedSince)) + " " + localizer.T("backup.reason."+v.Reason)
	} else if !v.NextAt.IsZero() && panel.Running == "" && !v.NoTrees {
		next := v.NextAt
		if next.Before(time.Now()) {
			next = time.Now().In(next.Location())
		}
		panel.Next = localizer.T("backup.next", formatMoment(localizer.Locale(), next))
	}
	return panel, nil
}

func formatMoment(locale string, at time.Time) string {
	return formatDate(locale, at.Format(time.DateOnly)) + " " + at.Format("15:04")
}

func postedBackup(r *http.Request) (app.BackupInput, error) {
	secret, err := backup.ParseSecret(r.PostFormValue("backup_secret"))
	return app.BackupInput{
		Endpoint: r.PostFormValue("backup_endpoint"), Region: r.PostFormValue("backup_region"), Bucket: r.PostFormValue("backup_bucket"),
		Folder: r.PostFormValue("backup_folder"), AccessKey: r.PostFormValue("backup_access_key"), Secret: secret,
	}, err
}

func (a *server) saveBackup(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	input, err := postedBackup(r)
	if err == nil {
		_, err = a.opts.Commands.Handle(r.Context(), app.SaveBackupCmd{
			OwnerID: u.ID, Input: input, Frequency: r.PostFormValue("backup_frequency"), RunAt: r.PostFormValue("backup_run_at"), At: time.Now(),
		})
	}
	if err != nil {
		a.backupFormError(w, r, err)
		return
	}
	http.Redirect(w, r, backupPath+"?saved=backup#backup", http.StatusSeeOther)
}

func (a *server) testBackup(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	input, err := postedBackup(r)
	if err == nil {
		ctx, cancel := context.WithTimeout(r.Context(), backupTestTimeout)
		defer cancel()
		_, err = a.opts.Commands.Handle(ctx, app.TestBackupCmd{OwnerID: u.ID, Input: input})
	}
	if r.Header.Get("X-Requested-With") == "fetch" {
		a.answerBackupTest(w, r, err)
		return
	}
	if err != nil {
		a.backupFormError(w, r, err)
		return
	}
	a.renderPostedBackup(w, r, http.StatusOK, func(panel *backupPanel) { panel.Tested = true })
}

func (a *server) answerBackupTest(w http.ResponseWriter, r *http.Request, err error) {
	localizer := localizerFrom(r.Context())
	answer := struct {
		OK      bool   `json:"ok"`
		Message string `json:"message"`
	}{OK: err == nil, Message: localizer.T("backup.tested")}
	if err != nil {
		answer.Message = a.backupMessage(r, localizer, err)
	}
	w.Header().Set("Content-Type", "application/json")
	if err = json.NewEncoder(w).Encode(answer); err != nil {
		a.opts.Log.WarnContext(r.Context(), "Error writing the backup test result", "err", err)
	}
}

func (a *server) backupMessage(r *http.Request, localizer i18n.Localizer, err error) string {
	if message, known := formErrorMessage(localizer, err); known {
		return message
	}
	a.opts.Log.ErrorContext(r.Context(), "Error testing the backup", "err", err)
	return localizer.T("backup.test_failed")
}

func (a *server) backupFormError(w http.ResponseWriter, r *http.Request, err error) {
	message, known := formErrorMessage(localizerFrom(r.Context()), err)
	if !known {
		a.fail(w, r, "Error handling the backup form", err)
		return
	}
	a.renderPostedBackup(w, r, http.StatusUnprocessableEntity, func(panel *backupPanel) { panel.Error = message })
}

func (a *server) renderPostedBackup(w http.ResponseWriter, r *http.Request, status int, change func(*backupPanel)) {
	u, _ := currentUser(r.Context())
	panel, err := a.backupPanel(r)
	if err != nil {
		a.fail(w, r, "Error reading the backup settings", err)
		return
	}
	panel.Endpoint, panel.Region, panel.Bucket = r.PostFormValue("backup_endpoint"), r.PostFormValue("backup_region"), r.PostFormValue("backup_bucket")
	panel.Folder, panel.AccessKey = r.PostFormValue("backup_folder"), r.PostFormValue("backup_access_key")
	panel.Frequency, panel.RunAt = r.PostFormValue("backup_frequency"), r.PostFormValue("backup_run_at")
	change(panel)
	data := profileOf(&u)
	data.Backup = panel
	a.renderProfile(w, r, status, data)
}

func (a *server) requestBackup(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	_, err := a.opts.Commands.Handle(r.Context(), app.RequestBackupCmd{OwnerID: u.ID, At: time.Now()})
	if errors.Is(err, backup.ErrNotFound) {
		http.Redirect(w, r, backupPath+"#backup", http.StatusSeeOther)
		return
	}
	if err != nil {
		a.fail(w, r, "Error requesting the backup", err)
		return
	}
	http.Redirect(w, r, backupPath+"?saved=backup_requested#backup", http.StatusSeeOther)
}

func (a *server) deleteBackup(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	if _, err := a.opts.Commands.Handle(r.Context(), app.DeleteBackupCmd{OwnerID: u.ID}); err != nil {
		a.fail(w, r, "Error deleting the backup settings", err)
		return
	}
	http.Redirect(w, r, backupPath+"?saved=backup_deleted#backup", http.StatusSeeOther)
}
