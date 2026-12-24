package app_test

import (
	"context"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/alert"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestUpdateAlertThresholds_Handle(t *testing.T) {
	t.Parallel()
	input := app.AlertThresholdsInput{Postponements: " 5 ", WireOnMonths: "4", CaseQuietDays: "21", TreeForgottenDays: "90", TreeNoPhotoMonths: "12"}
	valid := app.UpdateAlertThresholdsCmd{UserID: uuid.New(), Thresholds: input, At: now}
	notNumber, tooHigh := valid, valid
	notNumber.Thresholds.CaseQuietDays = "2.5"
	tooHigh.Thresholds.WireOnMonths = "25"
	tests := []struct {
		name        string
		cmd         cqs.Command
		findErr     error
		updateErr   error
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "days that are not a whole number", cmd: notNumber, expectedErr: alert.ErrInvalidThresholds},
		{name: "too many months", cmd: tooHigh, expectedErr: alert.ErrInvalidThresholds},
		{name: "an unknown user", cmd: valid, findErr: user.ErrNotFound, expectedErr: user.ErrNotFound},
		{name: "a failing update", cmd: valid, updateErr: errTest, expectedErr: errTest},
		{name: "valid thresholds", cmd: valid},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			u := fixtures.UserBuilder{}.Build()
			users := &UserRepositoryMock{
				FindByIDFunc: func(context.Context, uuid.UUID) (*user.User, error) { return u, tt.findErr },
				UpdateFunc:   func(context.Context, *user.User) error { return tt.updateErr },
			}

			_, err := app.NewUpdateAlertThresholds(users, tracer()).Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			updated := users.UpdateCalls()[0].U
			require.Equal(t, alert.Thresholds{Postponements: 5, WireOnMonths: 4, CaseQuietDays: 21, TreeForgottenDays: 90, TreeNoPhotoMonths: 12}, updated.AlertThresholds())
			require.Equal(t, now, updated.UpdatedAt())
		})
	}
}
