//go:build infra

package postgres_test

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/domain/backup"
	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

const copiedOwner = "90000000-0000-4000-8000-000000000001"

func copiedTables(t *testing.T, ownerID uuid.UUID) map[string][]json.RawMessage {
	t.Helper()
	data, err := os.ReadFile("testdata/copy.json")
	require.NoError(t, err)
	var doc struct {
		Tables map[string][]json.RawMessage `json:"tables"`
	}
	require.NoError(t, json.Unmarshal(bytes.ReplaceAll(data, []byte(copiedOwner), []byte(ownerID.String())), &doc))
	return doc.Tables
}

func addOwner(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	owner := fixtures.UserBuilder{}.Build()
	require.NoError(t, postgres.NewUserRepository(pool, tracer()).AddFirst(t.Context(), owner))
	return owner.ID()
}

func requested(t *testing.T, ownerID uuid.UUID, at time.Time) *backup.Recovery {
	t.Helper()
	r, err := backup.NewRecovery(ownerID, "2026-12-24", at)
	require.NoError(t, err)
	return r
}

func TestRecoveryRepository(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, time.December, 25, 10, 0, 0, 0, time.UTC)

	t.Run(`Given an empty app and a copy with rows in every table,
	when it is loaded,
	then everything is exported again as it was, except the access of the user`, func(t *testing.T) {
		t.Parallel()
		pool := newPool(t)
		ownerID := addOwner(t, pool)
		repo, reader := postgres.NewRecoveryRepository(pool, tracer()), postgres.NewExportReader(pool, tracer())
		before, err := reader.Tables(t.Context(), ownerID)
		require.NoError(t, err)
		empty, err := repo.Empty(t.Context(), ownerID)
		require.NoError(t, err)
		require.True(t, empty)
		copied := copiedTables(t, ownerID)
		r := requested(t, ownerID, at)
		r.Load(2, at)

		require.NoError(t, repo.Load(t.Context(), r, copied))

		after, err := reader.Tables(t.Context(), ownerID)
		require.NoError(t, err)
		for name := range after {
			require.NotEmpty(t, copied[name], "testdata/copy.json needs a row of %s", name)
			require.Len(t, after[name], len(copied[name]), name)
			for i := range copied[name] {
				expected, found := decoded(t, copied[name][i]), decoded(t, after[name][i])
				switch name {
				case "users":
					access := decoded(t, before[name][0])
					for _, column := range []string{"id", "email", "role", "created_at"} {
						expected[column] = access[column]
					}
				case "diagnosis_requests":
					expected["id"] = found["id"]
				}
				for column, value := range expected {
					require.Equal(t, value, found[column], "%s.%s", name, column)
				}
			}
		}
		stored, err := repo.FindByOwner(t.Context(), ownerID)
		require.NoError(t, err)
		require.True(t, stored.Loaded())
		require.Equal(t, 2, stored.Data().Recovered.Total)
		require.ErrorIs(t, repo.Load(t.Context(), r, copied), backup.ErrNotEmpty)
	})

	t.Run(`Given copies that do not fit in the database,
	when they are loaded,
	then nothing changes`, func(t *testing.T) {
		t.Parallel()
		pool := newPool(t)
		ownerID := addOwner(t, pool)
		repo, reader := postgres.NewRecoveryRepository(pool, tracer()), postgres.NewExportReader(pool, tracer())
		before, err := reader.Tables(t.Context(), ownerID)
		require.NoError(t, err)
		unknownTable, unknownColumn, orphan := copiedTables(t, ownerID), copiedTables(t, ownerID), copiedTables(t, ownerID)
		unknownTable["user_sessions"] = nil
		unknownColumn["memo_trees"][0] = json.RawMessage(`{"memo_id": null, "colour": "red"}`)
		delete(orphan, "species")

		require.ErrorIs(t, repo.Load(t.Context(), requested(t, ownerID, at), unknownTable), backup.ErrInvalidCopy)
		require.ErrorIs(t, repo.Load(t.Context(), requested(t, ownerID, at), unknownColumn), backup.ErrInvalidCopy)
		require.Error(t, repo.Load(t.Context(), requested(t, ownerID, at), orphan))

		after, err := reader.Tables(t.Context(), ownerID)
		require.NoError(t, err)
		require.Equal(t, before, after)
	})

	t.Run(`Given an app with trees and two users,
	when it is checked and a recovery is saved, failed and finished,
	then it is not empty and only the unfinished one is listed`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		repo := postgres.NewRecoveryRepository(w.pool, tracer())
		empty, err := repo.Empty(t.Context(), w.owner)
		require.NoError(t, err)
		require.False(t, empty)
		_, err = repo.FindByOwner(t.Context(), w.owner)
		require.ErrorIs(t, err, backup.ErrRecoveryNotFound)

		r := requested(t, w.owner, at)
		r.Start(at)
		r.Fail(backup.NotEmpty, at)
		require.NoError(t, repo.Save(t.Context(), r))
		found, err := repo.FindUnfinished(t.Context())
		require.NoError(t, err)
		require.Len(t, found, 1)
		require.Equal(t, backup.NotEmpty, found[0].Data().Reason)
		require.True(t, at.Equal(found[0].Data().FailedSince))
		r.Finish(at)
		require.NoError(t, repo.Save(t.Context(), r))
		found, err = repo.FindUnfinished(t.Context())
		require.NoError(t, err)
		require.Empty(t, found)
	})
}

func decoded(t *testing.T, row json.RawMessage) map[string]any {
	t.Helper()
	var columns map[string]any
	require.NoError(t, json.Unmarshal(row, &columns))
	return columns
}
