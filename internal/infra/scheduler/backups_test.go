package scheduler_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/scheduler"
	"github.com/bruli-lab/go-core/cqs"
	"github.com/bruli-lab/go-core/event"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestBackups_Tick(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, time.December, 24, 3, 0, 0, 0, time.UTC)
	errTest := errors.New("test error")
	broken, failing, fine := uuid.New(), uuid.New(), uuid.New()
	newBackups := func(result any, queryErr error, logs *bytes.Buffer, recoveries ...uuid.UUID) (*scheduler.Backups, *cqs.CommandHandlerMock) {
		queries := &cqs.QueryHandlerMock{HandleFunc: func(_ context.Context, query cqs.Query) (any, error) {
			if _, ok := query.(app.FindDueRecoveriesQuery); ok {
				return recoveries, nil
			}
			return result, queryErr
		}}
		commands := &cqs.CommandHandlerMock{HandleFunc: func(_ context.Context, cmd cqs.Command) ([]event.Event, error) {
			if recovery, ok := cmd.(app.RunRecoveryCmd); ok {
				if recovery.OwnerID == broken {
					return nil, errTest
				}
				return nil, nil
			}
			run, ok := cmd.(app.RunBackupCmd)
			require.True(t, ok)
			switch run.OwnerID {
			case broken:
				return nil, errTest
			case failing:
				return []event.Event{app.BackupFailed{Reason: "denied", Detail: "403"}}, nil
			}
			return nil, nil
		}}
		return scheduler.NewBackups(queries, commands, time.Minute, slog.New(slog.NewTextHandler(logs, nil))), commands
	}

	t.Run(`Given three due copies, one broken and one that fails,
	when Tick method is called,
	then all of them are tried and the failure is logged`, func(t *testing.T) {
		t.Parallel()
		var logs bytes.Buffer
		backups, commands := newBackups([]uuid.UUID{broken, failing, fine}, nil, &logs)
		require.ErrorIs(t, backups.Tick(t.Context(), now), errTest)
		require.Len(t, commands.HandleCalls(), 3)
		require.Contains(t, logs.String(), "reason=denied err=403")
		require.Contains(t, logs.String(), "Backup done")
	})

	t.Run(`Given a due recovery that works, another one that fails and a due copy,
	when Tick method is called,
	then the recoveries go first and the copy is still made`, func(t *testing.T) {
		t.Parallel()
		var logs bytes.Buffer
		backups, commands := newBackups([]uuid.UUID{fine}, nil, &logs, broken, fine)
		require.ErrorIs(t, backups.Tick(t.Context(), now), errTest)
		calls := commands.HandleCalls()
		require.Len(t, calls, 3)
		require.Equal(t, app.RunRecoveryCmd{OwnerID: broken, At: now}, calls[0].Cmd)
		require.Equal(t, app.RunBackupCmd{OwnerID: fine, At: now}, calls[2].Cmd)
		require.Contains(t, logs.String(), "Recovery done")
	})

	t.Run(`Given a failing query and an unexpected result,
	when Tick method is called,
	then it returns the error`, func(t *testing.T) {
		t.Parallel()
		backups, _ := newBackups(nil, errTest, &bytes.Buffer{})
		require.ErrorIs(t, backups.Tick(t.Context(), now), errTest)
		backups, _ = newBackups(42, nil, &bytes.Buffer{})
		var unexpected scheduler.UnexpectedResultError
		require.ErrorAs(t, backups.Tick(t.Context(), now), &unexpected)
	})
}
