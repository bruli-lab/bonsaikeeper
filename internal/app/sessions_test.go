package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/alert"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/session"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestLogOut_Handle(t *testing.T) {
	t.Parallel()
	token := mustToken()
	tests := []struct {
		name        string
		cmd         cqs.Command
		deleteErr   error
		expectedErr error
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "a repository error", cmd: app.LogOutCmd{Token: token}, deleteErr: errTest, expectedErr: errTest},
		{name: "a session token", cmd: app.LogOutCmd{Token: token}},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it deletes the session by its hash`, func(t *testing.T) {
			t.Parallel()
			sessions := &SessionRepositoryMock{DeleteFunc: func(context.Context, string) error { return tt.deleteErr }}

			_, err := app.NewLogOut(sessions, tracer()).Handle(t.Context(), tt.cmd)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, token.Hash(), sessions.DeleteCalls()[0].TokenHash)
		})
	}
}

func TestSetupRequired_Handle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		query       cqs.Query
		count       int
		countErr    error
		expected    any
		expectedErr error
	}{
		{name: "an invalid query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "a repository error", query: app.SetupRequiredQuery{}, countErr: errTest, expectedErr: errTest},
		{name: "no users", query: app.SetupRequiredQuery{}, expected: true},
		{name: "one user", query: app.SetupRequiredQuery{}, count: 1, expected: false},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			users := &UserRepositoryMock{CountFunc: func(context.Context) (int, error) { return tt.count, tt.countErr }}

			result, err := app.NewSetupRequired(users, tracer()).Handle(t.Context(), tt.query)

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expected, result)
		})
	}
}

func TestFindSessionUser_Handle(t *testing.T) {
	t.Parallel()
	token := mustToken()
	u := fixtures.UserBuilder{}.Build()
	active := session.Restore(token.Hash(), u.ID(), now.Add(-time.Hour), now.Add(time.Hour))
	expired := session.Restore(token.Hash(), u.ID(), now.Add(-time.Hour), now)
	query := app.FindSessionUserQuery{Token: token, Now: now}
	tests := []struct {
		name        string
		query       any
		found       *session.Session
		findErr     error
		userErr     error
		expectedErr error
	}{
		{name: "an invalid query", query: otherQuery{}, expectedErr: cqs.InvalidQueryError{}},
		{name: "an unknown session", query: query, findErr: session.ErrNotFound, expectedErr: app.ErrUnauthenticated},
		{name: "a repository error", query: query, findErr: errTest, expectedErr: errTest},
		{name: "an expired session", query: query, found: expired, expectedErr: app.ErrUnauthenticated},
		{name: "a session of a deleted user", query: query, found: active, userErr: user.ErrNotFound, expectedErr: app.ErrUnauthenticated},
		{name: "an active session", query: query, found: active},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			sessions := &SessionRepositoryMock{FindByTokenHashFunc: func(context.Context, string) (*session.Session, error) { return tt.found, tt.findErr }}
			users := &UserRepositoryMock{FindByIDFunc: func(context.Context, uuid.UUID) (*user.User, error) { return u, tt.userErr }}

			result, err := app.NewFindSessionUser(users, sessions, tracer()).Handle(t.Context(), tt.query.(cqs.Query))

			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, app.UserView{
				ID: u.ID(), Email: "pau@example.com", Name: "Pau", Timezone: "Europe/Madrid", IsAdmin: true, RemindersAt: "09:00", DosingWater: 10, DosingMix: 60,
				AlertThresholds: alert.DefaultThresholds(),
			}, result)
			require.Equal(t, token.Hash(), sessions.FindByTokenHashCalls()[0].TokenHash)
		})
	}
}
