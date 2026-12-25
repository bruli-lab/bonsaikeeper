//go:build infra

package postgres_test

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/fixtures"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
)

func TestExportReader(t *testing.T) {
	t.Parallel()
	t.Run(`Given two users and the data of one of them,
	when the tables of each one are read,
	then every table is exported, each user only gets their own rows and there is no password`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		a := w.application(t, w.owner, w.soap.ID(), "2026-11-30", []uuid.UUID{w.olive}, []uuid.UUID{w.olive1.ID()})
		require.NoError(t, postgres.NewApplicationRepository(w.pool, tracer()).Add(t.Context(), a))
		reader := postgres.NewExportReader(w.pool, tracer())

		own, err := reader.Tables(t.Context(), w.owner)
		require.NoError(t, err)
		rows, err := w.pool.Query(t.Context(), `SELECT table_name::text FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name NOT IN ('schema_migrations', 'user_sessions', 'backups', 'recoveries')`)
		require.NoError(t, err)
		names, err := pgx.CollectRows(rows, pgx.RowTo[string])
		require.NoError(t, err)
		require.ElementsMatch(t, names, slices.Collect(maps.Keys(own)), "a new table must be exported, or left out here on purpose")

		require.Len(t, own["users"], 1)
		require.NotContains(t, string(own["users"][0]), "password")
		require.Len(t, own["trees"], 2)
		require.Len(t, own["care_applications"], 1)
		require.Len(t, own["care_application_products"], 1)
		require.Len(t, own["care_application_trees"], 1)
		var row struct {
			TreeID uuid.UUID `json:"tree_id"`
		}
		require.NoError(t, json.Unmarshal(own["care_application_trees"][0], &row))
		require.Equal(t, w.olive1.ID(), row.TreeID)

		others, err := reader.Tables(t.Context(), w.other)
		require.NoError(t, err)
		require.Len(t, others["users"], 1)
		require.Empty(t, others["trees"])
		require.Empty(t, others["care_applications"])
		require.Empty(t, others["care_application_products"])
		require.Len(t, others["products"], len(own["products"])-1)
		require.Len(t, others["species"], len(own["species"]))
	})

	t.Run(`Given photos of a tree and a label of two users,
	when the photos of an owner are listed,
	then only theirs are returned, labels included`, func(t *testing.T) {
		t.Parallel()
		w := newCareWorld(t)
		repo := postgres.NewPhotoRepository(w.pool, tracer())
		treeID, soapID, calciumID := w.olive1.ID(), w.soap.ID(), w.calcium.ID()
		ofTree := fixtures.PhotoBuilder{ID: new(uuid.New()), OwnerID: &w.owner, TreeID: &treeID, TakenOn: new("2026-05-01")}.Build()
		label := fixtures.PhotoBuilder{ID: new(uuid.New()), OwnerID: &w.owner, ProductID: &soapID, TakenOn: new("2026-04-01")}.Build()
		foreign := fixtures.PhotoBuilder{ID: new(uuid.New()), OwnerID: &w.other, ProductID: &calciumID}.Build()
		require.NoError(t, repo.Add(t.Context(), ofTree))
		require.NoError(t, repo.Add(t.Context(), label))
		require.NoError(t, repo.Add(t.Context(), foreign))
		found, err := repo.FindByOwner(t.Context(), w.owner)
		require.NoError(t, err)
		require.Len(t, found, 2)
		require.Equal(t, ofTree.ID(), found[0].ID())
		require.Equal(t, label.ID(), found[1].ID())
	})
}
