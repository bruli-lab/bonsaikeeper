package user_test

import (
	"strings"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/stretchr/testify/require"
)

func TestParseEmail(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, value, expected string
		expectedErr           error
	}{
		{name: "a mixed case email with spaces", value: "  Pablo@Example.COM ", expected: "pablo@example.com"},
		{name: "an email with a display name", value: "Pablo <pablo@example.com>", expectedErr: user.ErrInvalidEmail},
		{name: "a value without at sign", value: "pablo.example.com", expectedErr: user.ErrInvalidEmail},
		{name: "an empty value", value: "", expectedErr: user.ErrInvalidEmail},
		{name: "a too long email", value: strings.Repeat("a", 250) + "@x.cat", expectedErr: user.ErrInvalidEmail},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when ParseEmail function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			email, err := user.ParseEmail(tt.value)

			require.ErrorIs(t, err, tt.expectedErr)
			require.Equal(t, tt.expected, email.String())
		})
	}
}

func TestParseName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, value, expected string
		expectedErr           error
	}{
		{name: "a name with spaces around", value: "  Pau Bonsai ", expected: "Pau Bonsai"},
		{name: "a blank name", value: "   ", expectedErr: user.ErrInvalidName},
		{name: "a name with a control character", value: "Pau\nBonsai", expectedErr: user.ErrInvalidName},
		{name: "a too long name", value: strings.Repeat("à", 81), expectedErr: user.ErrInvalidName},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when ParseName function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			name, err := user.ParseName(tt.value)

			require.ErrorIs(t, err, tt.expectedErr)
			require.Equal(t, tt.expected, name.String())
		})
	}
}

func TestParsePassword(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, value string
		expectedErr error
	}{
		{name: "a password of 8 characters", value: strings.Repeat("é", 8)},
		{name: "a password of 128 characters", value: strings.Repeat("x", 128)},
		{name: "a password of 7 characters", value: strings.Repeat("x", 7), expectedErr: user.ErrInvalidPassword},
		{name: "a password of 129 characters", value: strings.Repeat("x", 129), expectedErr: user.ErrInvalidPassword},
		{name: "a password with invalid UTF-8", value: strings.Repeat("x", 8) + "\xff", expectedErr: user.ErrInvalidPassword},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when ParsePassword function is called,
		then it returns the expected result and never prints the secret`, func(t *testing.T) {
			t.Parallel()

			password, err := user.ParsePassword(tt.value)

			require.ErrorIs(t, err, tt.expectedErr)
			require.Equal(t, "[REDACTED]", password.String())
			require.Equal(t, tt.expectedErr != nil, password.IsZero())
		})
	}
}

func TestParseTimezone(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, value, expected string
		expectedErr           error
	}{
		{name: "an IANA timezone", value: "Europe/Madrid", expected: "Europe/Madrid"},
		{name: "UTC", value: "UTC", expected: "UTC"},
		{name: "the local timezone", value: "Local", expectedErr: user.ErrInvalidTimezone},
		{name: "an unknown timezone", value: "Europe/Lleida", expectedErr: user.ErrInvalidTimezone},
		{name: "an empty value", value: "", expectedErr: user.ErrInvalidTimezone},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when ParseTimezone function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			tz, err := user.ParseTimezone(tt.value)

			require.ErrorIs(t, err, tt.expectedErr)
			require.Equal(t, tt.expected, tz.String())
		})
	}
}

func TestParseRole(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, value string
		expected    user.Role
		expectedErr error
	}{
		{name: "the admin role", value: "admin", expected: user.RoleAdmin},
		{name: "the member role", value: "member", expected: user.RoleMember},
		{name: "an unknown role", value: "Admin", expectedErr: user.ErrInvalidRole},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when ParseRole function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			role, err := user.ParseRole(tt.value)

			require.ErrorIs(t, err, tt.expectedErr)
			require.Equal(t, tt.expected, role)
		})
	}
}
