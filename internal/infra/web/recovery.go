package web

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/backup"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web/i18n"
)

type recoveryPanel struct {
	Possible bool
	Active   bool
	Failed   bool
	Loaded   bool
	Copy     string
	State    string
	Missing  string
}

func newRecoveryPanel(localizer i18n.Localizer, v *app.RecoveryView) *recoveryPanel {
	panel := &recoveryPanel{Possible: v.Possible, Copy: v.Copy, Loaded: v.Loaded}
	if v.Copy == "" {
		return panel
	}
	day := formatDate(localizer.Locale(), v.Copy)
	panel.Active = v.FinishedAt.IsZero() && (v.Waiting || !v.StartedAt.IsZero())
	switch {
	case !v.FinishedAt.IsZero():
		panel.State = localizer.T("recovery.finished", day, v.Photos)
		if v.Missing > 0 {
			panel.Missing = localizer.T("recovery.missing", v.Missing)
		}
	case v.Waiting:
		panel.State = localizer.T("recovery.waiting", day)
	case !v.StartedAt.IsZero() && v.Loaded:
		panel.State = localizer.T("recovery.running", day, v.Photos, v.Total)
	case !v.StartedAt.IsZero():
		panel.State = localizer.T("recovery.loading", day)
	case v.Loaded:
		panel.Failed = true
		panel.State = localizer.T("recovery.failed_photos", day, v.Photos, v.Total) + " " + localizer.T("backup.reason."+v.Reason)
	default:
		panel.Failed = true
		panel.State = localizer.T("recovery.failed", day) + " " + localizer.T("backup.reason."+v.Reason)
	}
	return panel
}

type copyOption struct {
	Day  string
	Date string
	Size string
}

type recoveryData struct {
	Error    string
	Possible bool
	Copies   []copyOption
	Copy     *app.CopyContentView
	Date     string
}

func (a *server) recoveryCopies(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	ctx, cancel := context.WithTimeout(r.Context(), backupTestTimeout)
	defer cancel()
	result, err := a.opts.Queries.Handle(ctx, app.ListCopiesQuery{OwnerID: u.ID})
	if err != nil {
		a.recoveryError(w, r, err)
		return
	}
	found, ok := result.(app.CopiesView)
	if !ok {
		a.fail(w, r, "Error listing the copies", errUnexpectedResult)
		return
	}
	localizer := localizerFrom(r.Context())
	data := &recoveryData{Possible: found.Possible, Copies: make([]copyOption, 0, len(found.Copies))}
	for _, c := range found.Copies {
		data.Copies = append(data.Copies, copyOption{
			Day: c.Day, Date: formatDate(localizer.Locale(), c.Day), Size: localizer.Num(float64(c.Bytes) / (1 << 20)),
		})
	}
	a.renderRecovery(w, r, http.StatusOK, data)
}

func (a *server) recoveryCopy(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	ctx, cancel := context.WithTimeout(r.Context(), backupTestTimeout)
	defer cancel()
	result, err := a.opts.Queries.Handle(ctx, app.FindCopyQuery{OwnerID: u.ID, Copy: r.PathValue("copy")})
	if err != nil {
		a.recoveryError(w, r, err)
		return
	}
	found, ok := result.(app.CopyContentView)
	if !ok {
		a.fail(w, r, "Error reading the copy", errUnexpectedResult)
		return
	}
	a.renderRecovery(w, r, http.StatusOK, &recoveryData{
		Possible: found.Possible, Copy: &found, Date: formatDate(localizerFrom(r.Context()).Locale(), found.Day),
	})
}

func (a *server) requestRecovery(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	_, err := a.opts.Commands.Handle(r.Context(), app.RequestRecoveryCmd{OwnerID: u.ID, Copy: r.PostFormValue("copy"), At: time.Now()})
	if err != nil {
		a.recoveryError(w, r, err)
		return
	}
	http.Redirect(w, r, backupPath+"?saved=recovery#backup", http.StatusSeeOther)
}

func (a *server) recoveryError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, user.ErrForbidden) || errors.Is(err, backup.ErrNotFound) {
		http.Redirect(w, r, backupPath+"#backup", http.StatusSeeOther)
		return
	}
	message, known := formErrorMessage(localizerFrom(r.Context()), err)
	if !known {
		a.fail(w, r, "Error handling the recovery", err)
		return
	}
	a.renderRecovery(w, r, http.StatusUnprocessableEntity, &recoveryData{Error: message})
}

func (a *server) renderRecovery(w http.ResponseWriter, r *http.Request, status int, data *recoveryData) {
	a.render(w, r, status, &view{Template: "recovery.html", Page: pageProfile, TitleKey: "recovery.title", Data: data})
}
