//go:build infra

package postgres_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/alert"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestReminderFailureRepository(t *testing.T) {
	t.Parallel()
	t.Run(`Given an owner with reminders on a topic,
	when their reminders fail for days, the topic changes and one is sent at last,
	then the alert facts keep the first day of the failure of the current topic until it is cleared`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		failures := postgres.NewReminderFailureRepository(w.pool, tracer())
		facts := postgres.NewAlertRepository(w.pool, tracer())
		setTopic := func(topic string) {
			_, err := w.pool.Exec(t.Context(), "UPDATE users SET ntfy_topic = $2, timezone = 'Europe/Madrid' WHERE id = $1", w.owner, topic)
			require.NoError(t, err)
		}
		failuresOf := func(ownerID uuid.UUID) []alert.ReminderFailure {
			found, err := facts.Facts(t.Context(), ownerID, care.DateOf(fixtures.CreatedAt), "ca")
			require.NoError(t, err)
			return found.Failures
		}
		lateOn18 := time.Date(2026, time.December, 18, 23, 30, 0, 0, time.UTC)
		setTopic("bonsai-pau")
		require.Empty(t, failuresOf(w.owner))

		require.NoError(t, failures.Record(t.Context(), w.owner, "bonsai-pau", alert.Unreachable, lateOn18))
		require.NoError(t, failures.Record(t.Context(), w.owner, "bonsai-pau", alert.Rejected, lateOn18.AddDate(0, 0, 3)))
		require.Equal(t, []alert.ReminderFailure{{OwnerID: w.owner, Reason: alert.Rejected, Since: date(t, "2026-12-19")}}, failuresOf(w.owner))
		require.Empty(t, failuresOf(w.other))

		setTopic("bonsai-new")
		require.Empty(t, failuresOf(w.owner))
		require.NoError(t, failures.Record(t.Context(), w.owner, "bonsai-new", alert.Unreachable, lateOn18.AddDate(0, 0, 4)))
		require.Equal(t, []alert.ReminderFailure{{OwnerID: w.owner, Reason: alert.Unreachable, Since: date(t, "2026-12-23")}}, failuresOf(w.owner))

		require.NoError(t, failures.Clear(t.Context(), w.other))
		require.Len(t, failuresOf(w.owner), 1)
		require.NoError(t, failures.Clear(t.Context(), w.owner))
		require.Empty(t, failuresOf(w.owner))
	})
}
