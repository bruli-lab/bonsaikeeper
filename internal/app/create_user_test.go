package app_test

import (
	"context"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestCreateUser_Handle(t *testing.T) {
	t.Parallel()
	valid := app.CreateUserCmd{ID: uuid.New(), Email: "Pau@Example.com", UserName: "Pau", Password: validPassword, Timezone: "Europe/Madrid", At: now}
	with := func(change func(c *app.CreateUserCmd)) app.CreateUserCmd {
		c := valid
		change(&c)
		return c
	}
	tests := []struct {
		name                string
		cmd                 cqs.Command
		registrationEnabled bool
		count               int
		addErr              error
		expectedErr         error
		expectedAdd         string
	}{
		{name: "an invalid command", cmd: otherCmd{}, expectedErr: cqs.InvalidCommandError{}},
		{name: "an invalid email", cmd: with(func(c *app.CreateUserCmd) { c.Email = "pau" }), expectedErr: user.ErrInvalidEmail},
		{name: "an invalid name", cmd: with(func(c *app.CreateUserCmd) { c.UserName = " " }), expectedErr: user.ErrInvalidName},
		{name: "a short password", cmd: with(func(c *app.CreateUserCmd) { c.Password = "short" }), expectedErr: user.ErrInvalidPassword},
		{name: "an unknown timezone", cmd: with(func(c *app.CreateUserCmd) { c.Timezone = "Mars/Base" }), expectedErr: user.ErrInvalidTimezone},
		{name: "closed registration and an existing user", cmd: valid, count: 1, expectedErr: user.ErrRegistrationClosed},
		{
			name: "closed registration and a user created meanwhile", cmd: valid,
			addErr: user.ErrRegistrationClosed, expectedErr: user.ErrRegistrationClosed, expectedAdd: "first",
		},
		{name: "closed registration and no users", cmd: valid, expectedAdd: "first"},
		{name: "open registration and an existing user", cmd: valid, registrationEnabled: true, count: 3, expectedAdd: "any"},
		{name: "open registration and an email in use", cmd: valid, registrationEnabled: true, addErr: user.ErrEmailInUse, expectedErr: user.ErrEmailInUse, expectedAdd: "any"},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Handle method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			var added *user.User
			addedWith := ""
			users := &UserRepositoryMock{
				CountFunc: func(context.Context) (int, error) { return tt.count, nil },
				AddFunc: func(_ context.Context, u *user.User) error {
					added, addedWith = u, "any"
					return tt.addErr
				},
				AddFirstFunc: func(_ context.Context, u *user.User) error {
					added, addedWith = u, "first"
					return tt.addErr
				},
			}

			events, err := app.NewCreateUser(users, hasher(nil), tt.registrationEnabled, tracer()).Handle(t.Context(), tt.cmd)

			require.Nil(t, events)
			require.Equal(t, tt.expectedAdd, addedWith)
			if tt.expectedErr != nil {
				requireError(t, tt.expectedErr, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, valid.ID, added.ID())
			require.Equal(t, "pau@example.com", added.Email().String())
			require.Equal(t, "new-hash", added.PasswordHash())
			require.Equal(t, now, added.CreatedAt())
		})
	}
}
