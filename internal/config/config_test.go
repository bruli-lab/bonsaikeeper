package config_test

import (
	"log/slog"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/config"
	"github.com/stretchr/testify/require"
)

func setRequiredEnv(t *testing.T) {
	t.Helper()
	for key, value := range map[string]string{
		"SERVER_HOST":        ":8080",
		"LOG_LEVEL":          "debug",
		"DB_HOST":            "localhost",
		"DB_NAME":            "bonsai_keeper",
		"DB_USER":            "bonsai",
		"DB_PASSWORD":        "p@ss:/word",
		"STORAGE_ENDPOINT":   "http://localhost:8333",
		"STORAGE_BUCKET":     "bonsai-photos",
		"STORAGE_ACCESS_KEY": "bonsai",
		"STORAGE_SECRET_KEY": "secret",
	} {
		t.Setenv(key, value)
	}
}

func TestNew(t *testing.T) {
	t.Run(`Given only the required environment variables,
	when New function is called,
	then it returns a config with the defaults`, func(t *testing.T) {
		setRequiredEnv(t)

		conf, err := config.New()

		require.NoError(t, err)
		require.Equal(t, slog.LevelDebug, conf.LogLevel)
		require.Equal(t, "ca", conf.DefaultLocale)
		require.True(t, conf.CookieSecure)
		require.Equal(t, 10*time.Second, conf.ShutdownTimeout)
		require.Equal(t, 720*time.Hour, conf.SessionTTL)
		require.Equal(t, "Europe/Madrid", conf.DefaultTimezone)
		require.False(t, conf.Registration)
		require.Equal(t, 5432, conf.Database.Port)
		require.Equal(t, "disable", conf.Database.SSLMode)
		require.Equal(t, "us-east-1", conf.Storage.Region)
		require.Equal(t, "http://localhost:8333", conf.Storage.Endpoint)
		require.Equal(t, 1, conf.PhotoWorkers)
		require.False(t, conf.Ntfy.Enabled())
		require.Equal(t, time.Minute, conf.ReminderTick)
		require.Equal(t, 30*time.Second, conf.ReminderTimeout)
	})

	t.Run(`Given the ntfy settings,
	when New function is called,
	then reminders are enabled`, func(t *testing.T) {
		setRequiredEnv(t)
		setNtfyEnv(t)
		t.Setenv("PUBLIC_URL", "https://bonsai.example.com")

		conf, err := config.New()

		require.NoError(t, err)
		require.True(t, conf.Ntfy.Enabled())
		require.Equal(t, "bonsai-actions", conf.Ntfy.ActionsTopic)
		require.Equal(t, "https://bonsai.example.com", conf.PublicURL)
	})

	t.Run(`Given a database password with reserved characters,
	when the database URL is built,
	then the credentials are escaped`, func(t *testing.T) {
		setRequiredEnv(t)
		t.Setenv("DB_PORT", "5442")
		t.Setenv("DB_SSLMODE", "require")

		conf, err := config.New()

		require.NoError(t, err)
		require.Equal(t, "postgres://bonsai:p%40ss%3A%2Fword@localhost:5442/bonsai_keeper?sslmode=require", conf.Database.URL())
	})

	missing := []string{
		"SERVER_HOST", "LOG_LEVEL", "DB_HOST", "DB_NAME", "DB_USER", "DB_PASSWORD",
		"STORAGE_ENDPOINT", "STORAGE_BUCKET", "STORAGE_ACCESS_KEY", "STORAGE_SECRET_KEY",
	}
	for _, key := range missing {
		t.Run(`Given the required variable `+key+` is empty,
		when New function is called,
		then it returns an error`, func(t *testing.T) {
			setRequiredEnv(t)
			t.Setenv(key, "")

			_, err := config.New()

			require.Error(t, err)
		})
	}

	invalid := []struct {
		name, key, value string
		ntfy             bool
		expectedErr      error
	}{
		{name: "a port out of range", key: "DB_PORT", value: "70000", expectedErr: config.ErrInvalidDBPort},
		{name: "an unknown SSL mode", key: "DB_SSLMODE", value: "always", expectedErr: config.ErrInvalidDBSSLMode},
		{name: "a negative shutdown timeout", key: "SHUTDOWN_TIMEOUT", value: "-1s", expectedErr: config.ErrInvalidShutdownPeriod},
		{name: "a zero session lifetime", key: "SESSION_TTL", value: "0s", expectedErr: config.ErrInvalidSessionTTL},
		{name: "a storage endpoint without scheme", key: "STORAGE_ENDPOINT", value: "localhost:8333", expectedErr: config.ErrInvalidStorageURL},
		{name: "a storage endpoint with a path", key: "STORAGE_ENDPOINT", value: "https://s3.example.com/bucket", expectedErr: config.ErrInvalidStorageURL},
		{name: "a storage endpoint with credentials", key: "STORAGE_ENDPOINT", value: "https://key:secret@s3.example.com", expectedErr: config.ErrInvalidStorageURL},
		{name: "no photo workers", key: "PHOTO_CONCURRENCY", value: "0", expectedErr: config.ErrInvalidConcurrency},
		{name: "a zero reminder tick", key: "REMINDER_TICK", value: "0s", expectedErr: config.ErrInvalidReminderTimers},
		{name: "a public URL without scheme", key: "PUBLIC_URL", value: "bonsai.example.com", expectedErr: config.ErrInvalidPublicURL},
		{name: "an ntfy URL without scheme", key: "NTFY_URL", value: "ntfy.example.com", ntfy: true, expectedErr: config.ErrInvalidNtfyURL},
		{name: "an ntfy public URL without scheme", key: "NTFY_PUBLIC_URL", value: "localhost:8097", ntfy: true, expectedErr: config.ErrInvalidNtfyURL},
		{name: "an ntfy URL without user", key: "NTFY_USER", value: "", ntfy: true, expectedErr: config.ErrMissingNtfySettings},
		{name: "an actions topic with a slash", key: "NTFY_ACTIONS_TOPIC", value: "bonsai/actions", ntfy: true, expectedErr: config.ErrInvalidActionsTopic},
	}
	for _, tt := range invalid {
		t.Run(`Given `+tt.name+`,
		when New function is called,
		then it returns a validation error`, func(t *testing.T) {
			setRequiredEnv(t)
			if tt.ntfy {
				setNtfyEnv(t)
			}
			t.Setenv(tt.key, tt.value)

			_, err := config.New()

			require.ErrorIs(t, err, tt.expectedErr)
		})
	}

	for _, tz := range []string{"Mars/Base", "Local"} {
		t.Run(`Given the default timezone `+tz+`,
		when New function is called,
		then it returns an error`, func(t *testing.T) {
			setRequiredEnv(t)
			t.Setenv("DEFAULT_TIMEZONE", tz)

			_, err := config.New()

			require.Error(t, err)
		})
	}

	t.Run(`Given an invalid log level,
	when New function is called,
	then it returns an error`, func(t *testing.T) {
		setRequiredEnv(t)
		t.Setenv("LOG_LEVEL", "loud")

		_, err := config.New()

		require.Error(t, err)
	})
}

func setNtfyEnv(t *testing.T) {
	t.Helper()
	t.Setenv("NTFY_URL", "https://ntfy.example.com")
	t.Setenv("NTFY_USER", "bonsai")
	t.Setenv("NTFY_PASSWORD", "secret")
	t.Setenv("NTFY_ACTIONS_TOPIC", "bonsai-actions")
}
