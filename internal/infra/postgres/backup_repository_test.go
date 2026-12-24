//go:build infra

package postgres_test

import (
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/alert"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/backup"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/care"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/stretchr/testify/require"
)

func TestBackupRepository(t *testing.T) {
	t.Parallel()
	t.Run(`Given the settings of an owner,
	when a copy fails, the key changes and then the bucket changes in the middle of a copy,
	then the state follows the destination and the alert only shows while it fails`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		repo := postgres.NewBackupRepository(w.pool, tracer())
		moment := time.Date(2026, time.December, 24, 18, 0, 0, 0, time.UTC)
		find := func() *backup.Backup {
			found, err := repo.FindByOwner(t.Context(), w.owner)
			require.NoError(t, err)
			return found
		}
		failures := func() []alert.BackupFailure {
			facts, err := postgres.NewAlertRepository(w.pool, tracer()).Facts(t.Context(), w.owner, care.DateOf(moment), "ca")
			require.NoError(t, err)
			return facts.Backups
		}
		_, err := repo.FindByOwner(t.Context(), w.owner)
		require.ErrorIs(t, err, backup.ErrNotFound)
		require.ErrorIs(t, repo.Request(t.Context(), w.owner, moment), backup.ErrNotFound)

		created := fixtures.BackupBuilder{OwnerID: &w.owner, Frequency: new(backup.Manual)}.Build()
		require.NoError(t, repo.Save(t.Context(), created))
		require.Equal(t, created.Settings(), find().Settings())
		require.True(t, created.ScheduledFrom().Equal(find().ScheduledFrom()))
		candidates, err := repo.FindCandidates(t.Context())
		require.NoError(t, err)
		require.Empty(t, candidates)

		require.NoError(t, repo.Request(t.Context(), w.owner, moment))
		candidates, err = repo.FindCandidates(t.Context())
		require.NoError(t, err)
		require.Len(t, candidates, 1)
		running := candidates[0]
		running.Start(moment)
		require.NoError(t, repo.SaveStatus(t.Context(), running))
		require.NoError(t, repo.Request(t.Context(), w.owner, moment))
		require.True(t, find().Status().RequestedAt.IsZero())
		running.Fail(backup.Denied, moment)
		require.NoError(t, repo.SaveStatus(t.Context(), running))
		require.Equal(t, []alert.BackupFailure{{OwnerID: w.owner, Reason: "denied", Since: date(t, "2026-12-24")}}, failures())

		changed := find()
		settings := changed.Settings()
		settings.Destination.AccessKey = "other"
		changed.Update(&settings, moment)
		require.NoError(t, repo.Save(t.Context(), changed))
		require.Equal(t, backup.Denied, find().Status().Reason)
		require.True(t, find().Status().AttemptedAt.IsZero())

		stale := find()
		stale.Start(moment)
		require.NoError(t, repo.SaveStatus(t.Context(), stale))
		moved := find()
		settings.Destination.Bucket = "elsewhere"
		moved.Update(&settings, moment)
		require.NoError(t, repo.Save(t.Context(), moved))
		stale.Succeed(backup.Copied{Photos: 3}, moment)
		require.NoError(t, repo.SaveStatus(t.Context(), stale))
		require.Equal(t, backup.Status{}, find().Status())
		require.Empty(t, failures())

		done := find()
		done.Succeed(backup.Copied{Photos: 3, Missing: 1, Bytes: 5 << 32}, moment)
		require.NoError(t, repo.SaveStatus(t.Context(), done))
		require.Equal(t, done.Status().Copied, find().Status().Copied)
		require.True(t, moment.Equal(find().Status().SucceededAt))
		require.NoError(t, repo.Delete(t.Context(), w.owner))
		_, err = repo.FindByOwner(t.Context(), w.owner)
		require.ErrorIs(t, err, backup.ErrNotFound)
	})
}
