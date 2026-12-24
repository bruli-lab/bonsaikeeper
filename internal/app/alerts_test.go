package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/alert"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var (
	dueTask    = uuid.MustParse("d1d1d1d1-0000-4000-8000-000000000001")
	wiredTree  = uuid.MustParse("d1d1d1d1-0000-4000-8000-000000000002")
	taskPrint  = "task_due:" + dueTask.String() + ":2026-11-30"
	wiredPrint = "wire_on:" + wiredTree.String() + ":2026-08-01"
)

type alertErrs struct {
	user, facts, find, write error
	dismissed                []string
}

type alertDeps struct {
	users     *UserRepositoryMock
	facts     *AlertFactsReaderMock
	dismissed *DismissedAlertRepositoryMock
}

func newAlertDeps(errs *alertErrs) alertDeps {
	return alertDeps{
		users: usersWithRole(user.RoleMember, errs.user),
		facts: &AlertFactsReaderMock{FactsFunc: func(context.Context, uuid.UUID, care.Date, string) (*alert.Facts, error) {
			if errs.facts != nil {
				return nil, errs.facts
			}
			due, _ := care.ParseDate("2026-11-30")
			wired, _ := care.ParseDate("2026-08-01")
			return &alert.Facts{
				Tasks:   []alert.Task{{ID: dueTask, Label: "Duaxo", Trees: "Savina gran", DueOn: due}},
				Wirings: []alert.Wiring{{TreeID: wiredTree, Tree: "Ullastre", On: wired}},
			}, nil
		}},
		dismissed: &DismissedAlertRepositoryMock{
			FindByOwnerFunc: func(context.Context, uuid.UUID) ([]string, error) { return errs.dismissed, errs.find },
			AddFunc:         func(context.Context, uuid.UUID, string, time.Time) error { return errs.write },
			DeleteFunc:      func(context.Context, uuid.UUID, string) error { return errs.write },
			PruneFunc:       func(context.Context, uuid.UUID, []string) error { return nil },
		},
	}
}

func TestListAlerts_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name              string
		query             cqs.Query
		errs              alertErrs
		expectedErr       error
		expectedActive    []string
		expectedDismissed []string
	}{
		{name: "an invalid query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "an unknown user", query: app.ListAlertsQuery{OwnerID: careOwnerID, At: now}, errs: alertErrs{user: user.ErrNotFound}, expectedErr: user.ErrNotFound},
		{name: "failing facts", query: app.ListAlertsQuery{OwnerID: careOwnerID, At: now}, errs: alertErrs{facts: errTest}, expectedErr: errTest},
		{name: "failing dismissed alerts", query: app.ListAlertsQuery{OwnerID: careOwnerID, At: now}, errs: alertErrs{find: errTest}, expectedErr: errTest},
		{name: "a due task and an old wiring", query: app.ListAlertsQuery{OwnerID: careOwnerID, At: now}, expectedActive: []string{taskPrint, wiredPrint}},
		{
			name: "the wiring dismissed", query: app.ListAlertsQuery{OwnerID: careOwnerID, At: now}, errs: alertErrs{dismissed: []string{wiredPrint, "gone"}},
			expectedActive: []string{taskPrint}, expectedDismissed: []string{wiredPrint},
		},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newAlertDeps(&tt.errs)

			result, err := app.NewListAlerts(deps.users, deps.facts, deps.dismissed, tracer()).Handle(t.Context(), tt.query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			view, ok := result.(app.AlertsView)
			require.True(t, ok)
			require.Equal(t, "2026-12-01", view.Today)
			prints := func(views []app.AlertView) []string {
				if len(views) == 0 {
					return nil
				}
				out := make([]string, 0, len(views))
				for _, v := range views {
					out = append(out, v.Fingerprint)
				}
				return out
			}
			require.Equal(t, tt.expectedActive, prints(view.Active))
			require.Equal(t, tt.expectedDismissed, prints(view.Dismissed))
			require.Equal(t, app.AlertView{
				Kind: "task_due", Fingerprint: taskPrint, SubjectID: dueTask, Name: "Duaxo", Detail: "Savina gran", Since: "2026-11-30", Days: 1,
			}, view.Active[0])
		})
	}
}

func TestCountAlerts_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		query         cqs.Query
		errs          alertErrs
		expectedErr   error
		expectedCount int
	}{
		{name: "an invalid query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "failing facts", query: app.CountAlertsQuery{OwnerID: careOwnerID, At: now}, errs: alertErrs{facts: errTest}, expectedErr: errTest},
		{name: "two alerts", query: app.CountAlertsQuery{OwnerID: careOwnerID, At: now}, expectedCount: 2},
		{name: "two alerts, one dismissed", query: app.CountAlertsQuery{OwnerID: careOwnerID, At: now}, errs: alertErrs{dismissed: []string{taskPrint}}, expectedCount: 1},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newAlertDeps(&tt.errs)

			result, err := app.NewCountAlerts(deps.users, deps.facts, deps.dismissed, tracer()).Handle(t.Context(), tt.query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expectedCount, result)
		})
	}
}

func TestDismissAlert_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		cmd         cqs.Command
		errs        alertErrs
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "failing facts", cmd: app.DismissAlertCmd{OwnerID: careOwnerID, Fingerprint: taskPrint, At: now}, errs: alertErrs{facts: errTest}, expectedErr: errTest},
		{
			name: "an alert that is no longer there", cmd: app.DismissAlertCmd{OwnerID: careOwnerID, Fingerprint: "task_due:" + dueTask.String() + ":2026-11-29", At: now},
			expectedErr: app.ErrAlertNotFound,
		},
		{name: "a failing write", cmd: app.DismissAlertCmd{OwnerID: careOwnerID, Fingerprint: taskPrint, At: now}, errs: alertErrs{write: errTest}, expectedErr: errTest},
		{name: "a current alert", cmd: app.DismissAlertCmd{OwnerID: careOwnerID, Fingerprint: taskPrint, At: now}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newAlertDeps(&tt.errs)

			_, err := app.NewDismissAlert(deps.users, deps.facts, deps.dismissed, tracer()).Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				require.Empty(t, deps.dismissed.PruneCalls())
				return
			}
			require.NoError(t, err)
			add := deps.dismissed.AddCalls()[0]
			require.Equal(t, careOwnerID, add.OwnerID)
			require.Equal(t, taskPrint, add.Fingerprint)
			require.Equal(t, now, add.At)
			require.Equal(t, []string{taskPrint, wiredPrint}, deps.dismissed.PruneCalls()[0].Keep)
		})
	}
}

func TestRestoreAlert_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		cmd         cqs.Command
		errs        alertErrs
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "a failing write", cmd: app.RestoreAlertCmd{OwnerID: careOwnerID, Fingerprint: taskPrint}, errs: alertErrs{write: errTest}, expectedErr: errTest},
		{name: "a dismissed alert", cmd: app.RestoreAlertCmd{OwnerID: careOwnerID, Fingerprint: taskPrint}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			deps := newAlertDeps(&tt.errs)

			_, err := app.NewRestoreAlert(deps.dismissed, tracer()).Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, taskPrint, deps.dismissed.DeleteCalls()[0].Fingerprint)
		})
	}
}

func TestListAlerts_Thresholds(t *testing.T) {
	t.Parallel()
	t.Run(`Given an owner with their own thresholds and a task postponed twice to next week,
	when Handle method is called,
	then the alerts follow the thresholds of the owner`, func(t *testing.T) {
		t.Parallel()
		deps := newAlertDeps(&alertErrs{})
		thresholds := alert.Thresholds{Postponements: 2, WireOnMonths: 12, CaseQuietDays: 14, TreeForgottenDays: 60, TreeNoPhotoMonths: 6}
		deps.users.FindByIDFunc = func(_ context.Context, id uuid.UUID) (*user.User, error) {
			return fixtures.UserBuilder{ID: &id, Thresholds: &thresholds}.Build(), nil
		}
		due, err := care.ParseDate("2026-12-08")
		require.NoError(t, err)
		wired, err := care.ParseDate("2026-08-01")
		require.NoError(t, err)
		deps.facts.FactsFunc = func(context.Context, uuid.UUID, care.Date, string) (*alert.Facts, error) {
			return &alert.Facts{
				Tasks:   []alert.Task{{ID: dueTask, Label: "Duaxo", DueOn: due, Postponements: 2}},
				Wirings: []alert.Wiring{{TreeID: wiredTree, Tree: "Ullastre", On: wired}},
			}, nil
		}

		result, err := app.NewListAlerts(deps.users, deps.facts, deps.dismissed, tracer()).Handle(t.Context(), app.ListAlertsQuery{OwnerID: careOwnerID, At: now})

		require.NoError(t, err)
		require.Equal(t, app.AlertsView{Today: "2026-12-01", Active: []app.AlertView{{
			Kind: "task_postponed", Fingerprint: "task_postponed:" + dueTask.String() + ":2026-12-08", SubjectID: dueTask, Name: "Duaxo", Count: 2,
			Since: "2026-12-08", Days: -7,
		}}}, result)
	})
}
