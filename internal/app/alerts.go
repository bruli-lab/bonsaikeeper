package app

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/alert"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/google/uuid"
)

var ErrAlertNotFound = errors.New("alert not found")

type AlertView struct {
	Kind        string
	Fingerprint string
	SubjectID   uuid.UUID
	Work        bool
	Memo        bool
	Name        string
	Detail      string
	Count       int
	Since       string
	Days        int
}

type AlertsView struct {
	Today     string
	Active    []AlertView
	Dismissed []AlertView
}

type alertReader struct {
	users     UserRepository
	facts     AlertFactsReader
	dismissed DismissedAlertRepository
}

type foundAlerts struct {
	today   care.Date
	all     []alert.Alert
	hidden  map[string]bool
	ownerID uuid.UUID
}

func (r *alertReader) find(ctx context.Context, ownerID uuid.UUID, at time.Time, locale string) (*foundAlerts, error) {
	owner, err := r.users.FindByID(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	today := care.DateOf(at.In(owner.Timezone().Location()))
	facts, err := r.facts.Facts(ctx, ownerID, today, locale)
	if err != nil {
		return nil, err
	}
	dismissed, err := r.dismissed.FindByOwner(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	hidden := make(map[string]bool, len(dismissed))
	for _, fp := range dismissed {
		hidden[fp] = true
	}
	return &foundAlerts{today: today, all: alert.Find(facts, today, owner.AlertThresholds()), hidden: hidden, ownerID: ownerID}, nil
}

func (f *foundAlerts) active() int {
	count := 0
	for i := range f.all {
		if !f.hidden[f.all[i].Fingerprint()] {
			count++
		}
	}
	return count
}

func (f *foundAlerts) view() AlertsView {
	out := AlertsView{Today: f.today.String()}
	for i := range f.all {
		a := &f.all[i]
		v := AlertView{
			Kind: string(a.Kind), Fingerprint: a.Fingerprint(), SubjectID: a.SubjectID, Work: a.Work, Memo: a.Memo, Name: a.Name, Detail: a.Detail, Count: a.Count,
			Since: a.Since.String(), Days: int(f.today.Time().Sub(a.Since.Time()).Hours() / 24),
		}
		if f.hidden[v.Fingerprint] {
			out.Dismissed = append(out.Dismissed, v)
			continue
		}
		out.Active = append(out.Active, v)
	}
	return out
}

func (f *foundAlerts) has(fingerprint string) bool {
	return slices.ContainsFunc(f.all, func(a alert.Alert) bool { return a.Fingerprint() == fingerprint })
}

func (f *foundAlerts) fingerprints() []string {
	out := make([]string, 0, len(f.all))
	for i := range f.all {
		out = append(out, f.all[i].Fingerprint())
	}
	return out
}
