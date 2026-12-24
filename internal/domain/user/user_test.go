package user_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/alert"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestNew(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, hash  string
		role        user.Role
		expectedErr error
	}{
		{name: "an admin with a password hash", hash: "hash", role: user.RoleAdmin},
		{name: "a member with a password hash", hash: "hash", role: user.RoleMember},
		{name: "an empty password hash", role: user.RoleMember, expectedErr: user.ErrEmptyHash},
		{name: "an unknown role", hash: "hash", role: user.Role("owner"), expectedErr: user.ErrInvalidRole},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when New function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			id := uuid.New()
			now := time.Date(2026, time.December, 1, 10, 0, 0, 0, time.UTC)

			u, err := user.New(id, fixtures.MustEmail("pau@example.com"), fixtures.MustName("Pau"), fixtures.MustTimezone("Europe/Madrid"), tt.role, tt.hash, now)

			require.ErrorIs(t, err, tt.expectedErr)
			if err != nil {
				return
			}
			require.Equal(t, id, u.ID())
			require.Equal(t, "pau@example.com", u.Email().String())
			require.Equal(t, "Pau", u.Name().String())
			require.Equal(t, "Europe/Madrid", u.Timezone().String())
			require.Equal(t, tt.hash, u.PasswordHash())
			require.Equal(t, tt.role, u.Role())
			require.Equal(t, tt.role == user.RoleAdmin, u.IsAdmin())
			require.Equal(t, now, u.CreatedAt())
			require.Equal(t, now, u.UpdatedAt())
		})
	}
}

func TestUser_UpdateProfile(t *testing.T) {
	t.Parallel()
	t.Run(`Given a user,
	when UpdateProfile method is called,
	then it changes the name, the timezone and the update time`, func(t *testing.T) {
		t.Parallel()
		u := fixtures.UserBuilder{}.Build()
		now := u.CreatedAt().Add(time.Hour)

		u.UpdateProfile(fixtures.MustName("Pau Bonsai"), fixtures.MustTimezone("Atlantic/Canary"), now)

		require.Equal(t, "Pau Bonsai", u.Name().String())
		require.Equal(t, "Atlantic/Canary", u.Timezone().String())
		require.Equal(t, now, u.UpdatedAt())
	})
}

func TestUser_ChangePassword(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, hash, expectedHash string
		expectedErr              error
	}{
		{name: "a new hash", hash: "new-hash", expectedHash: "new-hash"},
		{name: "an empty hash", expectedHash: "hash", expectedErr: user.ErrEmptyHash},
	}
	for _, tt := range tests {
		t.Run(`Given a user and `+tt.name+`,
		when ChangePassword method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			u := fixtures.UserBuilder{PasswordHash: new("hash")}.Build()

			err := u.ChangePassword(tt.hash, u.CreatedAt().Add(time.Minute))

			require.ErrorIs(t, err, tt.expectedErr)
			require.Equal(t, tt.expectedHash, u.PasswordHash())
		})
	}
}

func TestUser_SetAlertThresholds(t *testing.T) {
	t.Parallel()
	valid := alert.Thresholds{Postponements: 5, WireOnMonths: 4, CaseQuietDays: 21, TreeForgottenDays: 90, TreeNoPhotoMonths: 12}
	tests := []struct {
		name        string
		thresholds  alert.Thresholds
		expected    alert.Thresholds
		expectedErr error
	}{
		{name: "valid thresholds", thresholds: valid, expected: valid},
		{name: "empty thresholds", expected: alert.DefaultThresholds(), expectedErr: alert.ErrInvalidThresholds},
	}
	for _, tt := range tests {
		t.Run(`Given a user with the default thresholds and `+tt.name+`,
		when SetAlertThresholds method is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			u := fixtures.UserBuilder{}.Build()

			err := u.SetAlertThresholds(tt.thresholds, u.CreatedAt().Add(time.Minute))

			require.ErrorIs(t, err, tt.expectedErr)
			require.Equal(t, tt.expected, u.AlertThresholds())
			require.Equal(t, tt.expectedErr == nil, u.UpdatedAt().After(u.CreatedAt()))
		})
	}
}
