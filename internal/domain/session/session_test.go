package session_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/session"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestGenerateToken(t *testing.T) {
	t.Parallel()
	t.Run(`Given two generated tokens,
	when they are parsed and hashed,
	then they are valid, different and never printed`, func(t *testing.T) {
		t.Parallel()

		first, err := session.GenerateToken()
		require.NoError(t, err)
		second, err := session.GenerateToken()
		require.NoError(t, err)

		require.NotEqual(t, first.Value(), second.Value())
		parsed, err := session.ParseToken(first.Value())
		require.NoError(t, err)
		require.Equal(t, first.Hash(), parsed.Hash())
		require.Len(t, first.Hash(), 64)
		require.Equal(t, "[REDACTED]", first.String())
	})
}

func TestParseToken(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"", "short", "not base64!!", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"} {
		t.Run(`Given the invalid token `+value+`,
		when ParseToken function is called,
		then it returns an invalid token error`, func(t *testing.T) {
			t.Parallel()

			_, err := session.ParseToken(value)

			require.ErrorIs(t, err, session.ErrInvalidToken)
		})
	}
}

func TestNew(t *testing.T) {
	t.Parallel()
	token, err := session.GenerateToken()
	require.NoError(t, err)
	now := time.Date(2026, time.December, 1, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name        string
		token       session.Token
		ttl         time.Duration
		expectedErr error
	}{
		{name: "a token and a positive lifetime", token: token, ttl: time.Hour},
		{name: "a zero lifetime", token: token, expectedErr: session.ErrInvalidTTL},
		{name: "an empty token", ttl: time.Hour, expectedErr: session.ErrInvalidToken},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when New function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()
			userID := uuid.New()

			s, err := session.New(tt.token, userID, now, tt.ttl)

			require.ErrorIs(t, err, tt.expectedErr)
			if err != nil {
				return
			}
			require.Equal(t, tt.token.Hash(), s.TokenHash())
			require.Equal(t, userID, s.UserID())
			require.Equal(t, now.Add(tt.ttl), s.ExpiresAt())
			require.False(t, s.IsExpired(now.Add(tt.ttl-time.Nanosecond)))
			require.True(t, s.IsExpired(now.Add(tt.ttl)))
		})
	}
}
