package backup_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/backup"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestNewRecovery(t *testing.T) {
	t.Parallel()
	for _, day := range []string{"", "2026-13-01", "../photos/a", "2026-12-24.json"} {
		t.Run(`Given the invalid copy "`+day+`",
		when NewRecovery function is called,
		then it returns an error`, func(t *testing.T) {
			t.Parallel()
			_, err := backup.NewRecovery(uuid.New(), day, time.Now())
			require.ErrorIs(t, err, backup.ErrCopyNotFound)
		})
	}
}

func TestRecovery_Due(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, time.December, 25, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name     string
		change   func(r *backup.Recovery)
		now      time.Time
		expected bool
	}{
		{name: "one just requested", change: func(*backup.Recovery) {}, now: at, expected: true},
		{name: "one running", change: func(r *backup.Recovery) { r.Start(at) }, now: at.Add(59 * time.Minute)},
		{name: "one that crashed", change: func(r *backup.Recovery) { r.Start(at) }, now: at.Add(time.Hour), expected: true},
		{name: "one interrupted", change: func(r *backup.Recovery) { r.Start(at); r.Interrupt(at) }, now: at, expected: true},
		{name: "one that failed without data", change: func(r *backup.Recovery) { r.Start(at); r.Fail(backup.Denied, at) }, now: at.AddDate(1, 0, 0)},
		{
			name: "one that failed with the photos", now: at.Add(time.Hour), expected: true,
			change: func(r *backup.Recovery) { r.Start(at); r.Load(3, at); r.Fail(backup.Denied, at) },
		},
		{
			name: "one that failed with the photos a moment ago", now: at.Add(time.Minute),
			change: func(r *backup.Recovery) { r.Start(at); r.Load(3, at); r.Fail(backup.Denied, at) },
		},
		{
			name: "one retried by hand", now: at.Add(time.Minute), expected: true,
			change: func(r *backup.Recovery) { r.Start(at); r.Load(3, at); r.Fail(backup.Denied, at); r.Retry(at) },
		},
		{name: "one finished", change: func(r *backup.Recovery) { r.Start(at); r.Finish(at); r.Retry(at) }, now: at.AddDate(1, 0, 0)},
	}
	for _, tt := range tests {
		t.Run(`Given `+tt.name+`,
		when Due method is called,
		then it says if it has to run`, func(t *testing.T) {
			t.Parallel()
			r, err := backup.NewRecovery(uuid.New(), "2026-12-24", at)
			require.NoError(t, err)
			tt.change(r)
			require.Equal(t, tt.expected, r.Due(tt.now))
		})
	}
}
