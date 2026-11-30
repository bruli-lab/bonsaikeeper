package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/session"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/stretchr/testify/require"
)

func TestLogIn_Handle(t *testing.T) {
	t.Parallel()
	token := mustToken()
	valid := app.LogInCmd{Email: "pau@example.com", Password: validPassword, Token: token, At: now}
	tests := []struct {
		name           string
		cmd            cqs.Command
		findErr        error
		verifyErr      error
		addErr         error
		expectedErr    error
		expectedVerify string
		expectedAdd    bool
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "a too long password", cmd: app.LogInCmd{Email: "pau@example.com", Password: tooLong, Token: token}, expectedErr: user.ErrInvalidCredentials},
		{
			name: "an invalid email", cmd: app.LogInCmd{Email: "pau", Password: validPassword, Token: token},
			expectedErr: user.ErrInvalidCredentials, expectedVerify: "decoy",
		},
		{name: "an unknown email", cmd: valid, findErr: user.ErrNotFound, expectedErr: user.ErrInvalidCredentials, expectedVerify: "decoy"},
		{name: "a repository error", cmd: valid, findErr: errTest, expectedErr: errTest},
		{name: "a wrong password", cmd: valid, verifyErr: user.ErrInvalidCredentials, expectedErr: user.ErrInvalidCredentials, expectedVerify: "user"},
		{name: "a session that cannot be saved", cmd: valid, addErr: errTest, expectedErr: errTest, expectedVerify: "user", expectedAdd: true},
		{name: "valid credentials", cmd: valid, expectedVerify: "user", expectedAdd: true},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			u := fixtures.UserBuilder{}.Build()
			users := &UserRepositoryMock{
				FindByEmailFunc: func(context.Context, user.Email) (*user.User, error) { return u, tt.findErr },
			}
			verified := ""
			passwords := &PasswordHasherMock{
				VerifyFunc: func(_ context.Context, _ user.Password, hash string) error {
					verified = "user"
					if hash != u.PasswordHash() {
						verified = "decoy"
						return user.ErrInvalidCredentials
					}
					return tt.verifyErr
				},
			}
			var added *session.Session
			sessions := &SessionRepositoryMock{
				DeleteExpiredFunc: func(context.Context, time.Time) error { return nil },
				AddFunc: func(_ context.Context, s *session.Session) error {
					added = s
					return tt.addErr
				},
			}

			_, err := app.NewLogIn(users, sessions, passwords, time.Hour, tracer()).Handle(t.Context(), tt.cmd)

			require.Equal(t, tt.expectedVerify, verified)
			require.Equal(t, tt.expectedAdd, added != nil)
			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, token.Hash(), added.TokenHash())
			require.Equal(t, u.ID(), added.UserID())
			require.Equal(t, now.Add(time.Hour), added.ExpiresAt())
			require.Equal(t, now, sessions.DeleteExpiredCalls()[0].Now)
		})
	}
}
