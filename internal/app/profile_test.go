package app_test

import (
	"context"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestUpdateProfile_Handle(t *testing.T) {
	t.Parallel()
	valid := app.UpdateProfileCmd{UserID: uuid.New(), UserName: "Pau Bonsai", Timezone: "Atlantic/Canary", At: now}
	tests := []struct {
		name        string
		cmd         cqs.Command
		findErr     error
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "an invalid name", cmd: app.UpdateProfileCmd{UserName: "", Timezone: "UTC"}, expectedErr: user.ErrInvalidName},
		{name: "an invalid timezone", cmd: app.UpdateProfileCmd{UserName: "Pau", Timezone: "Nowhere"}, expectedErr: user.ErrInvalidTimezone},
		{name: "an unknown user", cmd: valid, findErr: user.ErrNotFound, expectedErr: user.ErrNotFound},
		{name: "a valid profile", cmd: valid},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			u := fixtures.UserBuilder{}.Build()
			users := &UserRepositoryMock{
				FindByIDFunc: func(context.Context, uuid.UUID) (*user.User, error) { return u, tt.findErr },
				UpdateFunc:   func(context.Context, *user.User) error { return nil },
			}

			_, err := app.NewUpdateProfile(users, tracer()).Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				require.Empty(t, users.UpdateCalls())
				return
			}
			require.NoError(t, err)
			updated := users.UpdateCalls()[0].U
			require.Equal(t, "Pau Bonsai", updated.Name().String())
			require.Equal(t, "Atlantic/Canary", updated.Timezone().String())
			require.Equal(t, now, updated.UpdatedAt())
		})
	}
}

func TestChangePassword_Handle(t *testing.T) {
	t.Parallel()
	token := mustToken()
	valid := app.ChangePasswordCmd{UserID: uuid.New(), CurrentPassword: validPassword, NewPassword: "another-long-password", KeepToken: token, At: now}
	tests := []struct {
		name        string
		cmd         cqs.Command
		verifyErr   error
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{
			name:        "a current password with an invalid length",
			cmd:         app.ChangePasswordCmd{CurrentPassword: "short", NewPassword: "another-long-password"},
			expectedErr: user.ErrInvalidCredentials,
		},
		{name: "a short new password", cmd: app.ChangePasswordCmd{CurrentPassword: validPassword, NewPassword: "short"}, expectedErr: user.ErrInvalidPassword},
		{name: "a wrong current password", cmd: valid, verifyErr: user.ErrInvalidCredentials, expectedErr: user.ErrInvalidCredentials},
		{name: "a right current password", cmd: valid},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			u := fixtures.UserBuilder{}.Build()
			users := &UserRepositoryMock{
				FindByIDFunc: func(context.Context, uuid.UUID) (*user.User, error) { return u, nil },
				UpdateFunc:   func(context.Context, *user.User) error { return nil },
			}
			sessions := &SessionRepositoryMock{DeleteOthersFunc: func(context.Context, uuid.UUID, string) error { return nil }}

			_, err := app.NewChangePassword(users, sessions, hasher(tt.verifyErr), tracer()).Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				require.Empty(t, users.UpdateCalls())
				require.Empty(t, sessions.DeleteOthersCalls())
				return
			}
			require.NoError(t, err)
			require.Equal(t, "new-hash", users.UpdateCalls()[0].U.PasswordHash())
			others := sessions.DeleteOthersCalls()[0]
			require.Equal(t, u.ID(), others.UserID)
			require.Equal(t, token.Hash(), others.KeepTokenHash)
		})
	}
}
