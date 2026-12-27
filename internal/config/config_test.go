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
	for _, key := range []string{"ANTHROPIC_API_KEY", "DIAGNOSIS_API_URL", "DIAGNOSIS_MODEL", "DIAGNOSIS_EFFORT", "DIAGNOSIS_TIMEOUT", "DIAGNOSIS_DAILY_LIMIT"} {
		t.Setenv(key, "")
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
		require.Empty(t, conf.ClientIPHeader)
		require.False(t, conf.Ntfy.Enabled())
		require.Equal(t, time.Minute, conf.ReminderTick)
		require.Equal(t, 30*time.Second, conf.ReminderTimeout)
		require.False(t, conf.Claude.Enabled())
		require.Equal(t, "claude-opus-5-5", conf.Claude.Model)
		require.Equal(t, "high", conf.Claude.Effort)
		require.Equal(t, 90*time.Second, conf.Claude.Timeout)
		require.Equal(t, 10, conf.Claude.DailyLimit)
	})

	t.Run(`Given the header with the address of the client,
	when New function is called,
	then the config has it`, func(t *testing.T) {
		setRequiredEnv(t)
		t.Setenv("CLIENT_IP_HEADER", "CF-Connecting-IP")

		conf, err := config.New()

		require.NoError(t, err)
		require.Equal(t, "CF-Connecting-IP", conf.ClientIPHeader)
	})

	t.Run(`Given the Claude settings,
	when New function is called,
	then the diagnosis suggestion is enabled`, func(t *testing.T) {
		setRequiredEnv(t)
		t.Setenv("ANTHROPIC_API_KEY", "sk-test")
		t.Setenv("DIAGNOSIS_API_URL", "http://localhost:9000")
		t.Setenv("DIAGNOSIS_MODEL", "claude-haiku-5-5")
		t.Setenv("DIAGNOSIS_EFFORT", "medium")
		t.Setenv("DIAGNOSIS_DAILY_LIMIT", "0")

		conf, err := config.New()

		require.NoError(t, err)
		require.True(t, conf.Claude.Enabled())
		require.Equal(t, "http://localhost:9000", conf.Claude.BaseURL)
		require.Equal(t, "claude-haiku-5-5", conf.Claude.Model)
		require.Equal(t, "medium", conf.Claude.Effort)
		require.Equal(t, 0, conf.Claude.DailyLimit)
	})

	t.Run(`Given a backup key,
	when New function is called,
	then the backups are enabled with that key`, func(t *testing.T) {
		setRequiredEnv(t)
		t.Setenv("BACKUP_SECRET_KEY", "Ym9uc2FpLWtlZXBlci1kZXYtYmFja3VwLWtleS0wMDE=")

		conf, err := config.New()

		require.NoError(t, err)
		require.True(t, conf.Backup.Enabled())
		require.Equal(t, 30*time.Second, conf.Backup.Tick)
		key, err := conf.Backup.Key()
		require.NoError(t, err)
		require.Equal(t, "bonsai-keeper-dev-backup-key-001", string(key))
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
		{name: "a Claude URL without scheme", key: "DIAGNOSIS_API_URL", value: "api.example.com", expectedErr: config.ErrInvalidClaudeURL},
		{name: "an unknown Claude effort", key: "DIAGNOSIS_EFFORT", value: "huge", expectedErr: config.ErrInvalidClaudeEffort},
		{name: "a zero Claude timeout", key: "DIAGNOSIS_TIMEOUT", value: "0s", expectedErr: config.ErrInvalidClaudeTimeout},
		{name: "a negative diagnosis limit", key: "DIAGNOSIS_DAILY_LIMIT", value: "-1", expectedErr: config.ErrInvalidDiagnosisLimit},
		{name: "a backup key that is not base64", key: "BACKUP_SECRET_KEY", value: "not base64", expectedErr: config.ErrInvalidBackupKey},
		{name: "a short backup key", key: "BACKUP_SECRET_KEY", value: "c2hvcnQ=", expectedErr: config.ErrInvalidBackupKey},
		{name: "a zero backup tick", key: "BACKUP_TICK", value: "0s", expectedErr: config.ErrInvalidBackupTick},
		{name: "an ntfy URL without user", key: "NTFY_USER", value: "", ntfy: true, expectedErr: config.ErrMissingNtfySettings},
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
}
