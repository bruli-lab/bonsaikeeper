package backup_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/backup"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var madrid = mustLocation("Europe/Madrid")

func mustLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

func at(value string) time.Time {
	parsed, err := time.ParseInLocation("2006-01-02 15:04", value, madrid)
	if err != nil {
		panic(err)
	}
	return parsed
}

func TestNewDestination(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		change      func(d *backup.Destination)
		expected    backup.Destination
		expectedErr error
	}{
		{
			name:     "spaces, a trailing slash and no region or folder",
			change:   func(d *backup.Destination) { d.Endpoint, d.Region, d.Folder = " https://s3.example.com/ ", "", "" },
			expected: backup.Destination{Endpoint: "https://s3.example.com", Region: "us-east-1", Bucket: "copy", Folder: "bonsai-keeper", AccessKey: "key"},
		},
		{
			name:     "a local address with a port and nested folders",
			change:   func(d *backup.Destination) { d.Endpoint, d.Folder = "http://192.168.1.5:9000", "/copies/pau/" },
			expected: backup.Destination{Endpoint: "http://192.168.1.5:9000", Region: "eu-west-1", Bucket: "copy", Folder: "copies/pau", AccessKey: "key"},
		},
		{name: "no endpoint", change: func(d *backup.Destination) { d.Endpoint = "" }, expectedErr: backup.ErrInvalidEndpoint},
		{name: "an endpoint without scheme", change: func(d *backup.Destination) { d.Endpoint = "s3.example.com" }, expectedErr: backup.ErrInvalidEndpoint},
		{name: "an endpoint with the bucket", change: func(d *backup.Destination) { d.Endpoint += "/copy" }, expectedErr: backup.ErrInvalidEndpoint},
		{name: "an endpoint with credentials", change: func(d *backup.Destination) { d.Endpoint = "https://a:b@s3.example.com" }, expectedErr: backup.ErrInvalidEndpoint},
		{name: "an endpoint with a query", change: func(d *backup.Destination) { d.Endpoint += "?a=b" }, expectedErr: backup.ErrInvalidEndpoint},
		{name: "a region with spaces", change: func(d *backup.Destination) { d.Region = "eu west" }, expectedErr: backup.ErrInvalidRegion},
		{name: "a short bucket", change: func(d *backup.Destination) { d.Bucket = "ab" }, expectedErr: backup.ErrInvalidBucket},
		{name: "a bucket with a slash", change: func(d *backup.Destination) { d.Bucket = "copy/a" }, expectedErr: backup.ErrInvalidBucket},
		{name: "a folder that goes up", change: func(d *backup.Destination) { d.Folder = "a/../b" }, expectedErr: backup.ErrInvalidFolder},
		{name: "a long folder", change: func(d *backup.Destination) { d.Folder = strings.Repeat("a", 101) }, expectedErr: backup.ErrInvalidFolder},
		{name: "no access key", change: func(d *backup.Destination) { d.AccessKey = " " }, expectedErr: backup.ErrInvalidAccessKey},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when NewDestination function is called,
		then it returns the expected destination or error`, func(t *testing.T) {
			t.Parallel()
			in := backup.Destination{Endpoint: "https://s3.example.com", Region: "eu-west-1", Bucket: "copy", Folder: "bonsai", AccessKey: "key"}
			tt.change(&in)

			d, err := backup.NewDestination(&in)

			require.ErrorIs(t, err, tt.expectedErr)
			require.Equal(t, tt.expected, d)
		})
	}
}

func TestSecret(t *testing.T) {
	t.Parallel()
	t.Run(`Given a secret,
	when it is printed or encoded,
	then its value never shows`, func(t *testing.T) {
		t.Parallel()
		secret, err := backup.ParseSecret(" hidden ")
		require.NoError(t, err)
		require.Equal(t, "hidden", secret.Value())
		encoded, err := json.Marshal(struct{ Secret backup.Secret }{Secret: secret})
		require.NoError(t, err)
		require.NotContains(t, string(encoded)+fmt.Sprintf("%v %+v %#v %s", secret, secret, secret, secret), "hidden")
	})

	t.Run(`Given invalid secrets,
	when ParseSecret function is called,
	then it returns an error and an empty one is no secret`, func(t *testing.T) {
		t.Parallel()
		for _, value := range []string{"with space", strings.Repeat("x", 257)} {
			_, err := backup.ParseSecret(value)
			require.ErrorIs(t, err, backup.ErrInvalidSecret)
		}
		secret, err := backup.ParseSecret(" ")
		require.NoError(t, err)
		require.True(t, secret.IsZero())
	})
}

func TestReasonOf(t *testing.T) {
	t.Parallel()
	t.Run(`Given the errors of a copy,
	when ReasonOf function is called,
	then it returns the reason of each one`, func(t *testing.T) {
		t.Parallel()
		for err, expected := range map[error]backup.Reason{
			backup.ErrUnreachable: backup.Unreachable, backup.ErrDenied: backup.Denied, backup.ErrBucketNotFound: backup.BucketNotFound,
			backup.ErrRejected: backup.Rejected, backup.ErrSecretUnusable: backup.SecretUnusable, errors.New("other"): backup.Internal,
		} {
			require.Equal(t, expected, backup.ReasonOf(fmt.Errorf("failed: %w", err)))
		}
	})
}

func TestBackup_NextAt(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		frequency backup.Frequency
		from      string
		succeeded string
		expected  time.Time
	}{
		{name: "only by hand", frequency: backup.Manual, from: "2026-12-24 18:00", succeeded: "2026-12-24 19:00"},
		{name: "no copy yet, saved after the time", frequency: backup.Monthly, from: "2026-12-24 18:00", expected: at("2026-12-25 03:00")},
		{name: "no copy yet, saved before the time", frequency: backup.Monthly, from: "2026-12-24 01:00", expected: at("2026-12-24 03:00")},
		{name: "a daily copy by hand", frequency: backup.Daily, from: "2026-12-24 18:00", succeeded: "2026-12-24 19:00", expected: at("2026-12-25 03:00")},
		{name: "a weekly copy", frequency: backup.Weekly, from: "2026-12-24 18:00", succeeded: "2026-12-25 03:00", expected: at("2027-01-01 03:00")},
		{name: "a copy every two weeks", frequency: backup.Biweekly, from: "2026-12-24 18:00", succeeded: "2026-12-25 03:00", expected: at("2027-01-08 03:00")},
		{name: "a monthly copy at the end of a month", frequency: backup.Monthly, from: "2026-12-24 18:00", succeeded: "2027-01-31 03:00", expected: at("2027-02-28 03:00")},
		{name: "a quarterly copy into summer time", frequency: backup.Quarterly, from: "2026-12-24 18:00", succeeded: "2027-01-10 03:00", expected: at("2027-04-10 03:00")},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when NextAt method is called,
		then it returns the expected moment`, func(t *testing.T) {
			t.Parallel()
			var status backup.Status
			if tt.succeeded != "" {
				status.SucceededAt = at(tt.succeeded)
			}
			b := fixtures.BackupBuilder{Frequency: &tt.frequency, ScheduledFrom: new(at(tt.from)), Status: &status}.Build()

			require.True(t, tt.expected.Equal(b.NextAt(madrid)), b.NextAt(madrid).String())
		})
	}
}

func TestBackup_Due(t *testing.T) {
	t.Parallel()
	done := at("2026-12-25 03:00")
	tests := []struct {
		name      string
		frequency backup.Frequency
		status    backup.Status
		now       string
		expected  bool
	}{
		{name: "a week that has not passed", frequency: backup.Weekly, status: backup.Status{SucceededAt: done}, now: "2027-01-01 02:59"},
		{name: "a week that has passed", frequency: backup.Weekly, status: backup.Status{SucceededAt: done}, now: "2027-01-01 03:00", expected: true},
		{name: "only by hand and not requested", frequency: backup.Manual, status: backup.Status{SucceededAt: done}, now: "2028-01-01 03:00"},
		{name: "only by hand and requested", frequency: backup.Manual, status: backup.Status{RequestedAt: done}, now: "2026-12-25 03:00", expected: true},
		{name: "only by hand and failed", frequency: backup.Manual, status: backup.Status{FailedSince: done, AttemptedAt: done}, now: "2026-12-26 03:00"},
		{name: "a failure less than an hour ago", frequency: backup.Weekly, status: backup.Status{FailedSince: done, AttemptedAt: done}, now: "2026-12-25 03:59"},
		{name: "a failure an hour ago", frequency: backup.Weekly, status: backup.Status{FailedSince: done, AttemptedAt: done}, now: "2026-12-25 04:00", expected: true},
		{name: "a copy that started less than an hour ago", frequency: backup.Daily, status: backup.Status{StartedAt: done}, now: "2026-12-25 03:59"},
		{name: "a copy that was cut an hour ago", frequency: backup.Manual, status: backup.Status{StartedAt: done}, now: "2026-12-25 04:00", expected: true},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Due method is called,
		then it says if a copy has to be made`, func(t *testing.T) {
			t.Parallel()
			b := fixtures.BackupBuilder{Frequency: &tt.frequency, Status: &tt.status}.Build()

			require.Equal(t, tt.expected, b.Due(at(tt.now), madrid))
		})
	}
}

func TestBackup_Update(t *testing.T) {
	t.Parallel()
	now := at("2026-12-24 18:00")
	failed := backup.Status{SucceededAt: at("2026-12-10 03:00"), FailedSince: at("2026-12-17 03:00"), AttemptedAt: now, Reason: backup.Denied}
	t.Run(`Given a failing copy,
	when only the key is changed without a new secret,
	then it keeps the state and the secret, and it is tried again at once`, func(t *testing.T) {
		t.Parallel()
		b := fixtures.BackupBuilder{Status: &failed}.Build()
		settings := b.Settings()
		settings.Destination.AccessKey, settings.SealedSecret = "other", nil

		b.Update(&settings, now)

		require.False(t, b.Moved())
		require.Equal(t, []byte("sealed"), b.Settings().SealedSecret)
		require.Equal(t, "other", b.Settings().Destination.AccessKey)
		require.Equal(t, fixtures.CreatedAt, b.ScheduledFrom())
		require.Equal(t, failed.SucceededAt, b.Status().SucceededAt)
		require.True(t, b.Due(now, madrid))
	})

	t.Run(`Given a failing copy,
	when the bucket changes,
	then it starts from zero`, func(t *testing.T) {
		t.Parallel()
		b := fixtures.BackupBuilder{Status: &failed}.Build()
		settings := b.Settings()
		settings.Destination.Bucket = "elsewhere"

		b.Update(&settings, now)

		require.True(t, b.Moved())
		require.Equal(t, backup.Status{}, b.Status())
		require.Equal(t, now, b.ScheduledFrom())
	})
}

func TestBackup_Attempts(t *testing.T) {
	t.Parallel()
	t.Run(`Given a requested copy,
	when it fails twice, it is interrupted and then works,
	then only the first failure is new and the success clears it`, func(t *testing.T) {
		t.Parallel()
		start := at("2026-12-24 18:00")
		b := fixtures.BackupBuilder{Status: &backup.Status{RequestedAt: start}}.Build()
		b.Start(start)
		require.True(t, b.Status().RequestedAt.IsZero())
		require.True(t, b.Fail(backup.Unreachable, start))
		b.Start(start.Add(time.Hour))
		require.False(t, b.Fail(backup.Denied, start.Add(time.Hour)))
		require.Equal(t, backup.Status{AttemptedAt: start.Add(time.Hour), FailedSince: start, Reason: backup.Denied}, b.Status())
		b.Start(start.Add(2 * time.Hour))
		b.Interrupt(start.Add(2 * time.Hour))
		require.True(t, b.Due(start.Add(2*time.Hour), madrid))
		copied := backup.Copied{Photos: 3, Missing: 1, Bytes: 1000}
		b.Succeed(copied, start.Add(3*time.Hour))
		require.Equal(t, backup.Status{AttemptedAt: start.Add(3 * time.Hour), SucceededAt: start.Add(3 * time.Hour), Copied: copied}, b.Status())
	})
}

func TestNew(t *testing.T) {
	t.Parallel()
	t.Run(`Given settings without a secret,
	when New function is called,
	then it returns an error`, func(t *testing.T) {
		t.Parallel()
		_, err := backup.New(uuid.New(), &backup.Settings{Frequency: backup.Daily}, at("2026-12-24 18:00"))
		require.ErrorIs(t, err, backup.ErrInvalidSecret)
		_, err = backup.ParseFrequency("hourly")
		require.ErrorIs(t, err, backup.ErrInvalidFrequency)
	})
}
