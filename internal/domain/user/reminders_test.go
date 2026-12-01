package user_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/user"
	"github.com/stretchr/testify/require"
)

func TestParseReminderTime(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, value, expected string
		expectedOffset        time.Duration
		expectedErr           error
	}{
		{name: "hours and minutes", value: "09:30", expected: "09:30", expectedOffset: 9*time.Hour + 30*time.Minute},
		{name: "hours, minutes and seconds", value: "18:05:07", expected: "18:05:07", expectedOffset: 18*time.Hour + 5*time.Minute + 7*time.Second},
		{name: "an hour out of range", value: "25:00", expectedErr: user.ErrInvalidReminderTime},
		{name: "an empty value", value: "", expectedErr: user.ErrInvalidReminderTime},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when ParseReminderTime function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			at, err := user.ParseReminderTime(tt.value)

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expected, at.String())
			require.Equal(t, tt.expectedOffset, at.Offset())
		})
	}
}

func TestNewReminders(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, topic     string
		expectedEnabled bool
		expectedErr     error
	}{
		{name: "a topic", topic: "bonsai-pau_01", expectedEnabled: true},
		{name: "no topic", topic: ""},
		{name: "a topic with a slash", topic: "bonsai/pau", expectedErr: user.ErrInvalidTopic},
		{name: "a too long topic", topic: string(make([]byte, 65)), expectedErr: user.ErrInvalidTopic},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when NewReminders function is called,
		then it returns the expected result`, func(t *testing.T) {
			t.Parallel()

			r, err := user.NewReminders(tt.topic, user.DefaultReminderTime(), "en")

			if tt.expectedErr != nil {
				require.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expectedEnabled, r.Enabled())
			require.Equal(t, "09:00", r.At().String())
			require.Equal(t, "en", r.Locale())
		})
	}
}
