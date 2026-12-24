//go:build infra

package postgres_test

import (
	"log/slog"
	"net/url"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/stretchr/testify/require"
)

func TestConnect(t *testing.T) {
	t.Parallel()
	t.Run(`Given a running PostgreSQL,
	when Connect function is called with valid credentials,
	then it returns a pool that answers pings`, func(t *testing.T) {
		t.Parallel()

		pool, err := postgres.Connect(t.Context(), adminURL)

		require.NoError(t, err)
		defer pool.Close()
		require.NoError(t, pool.Ping(t.Context()))
	})

	t.Run(`Given a running PostgreSQL,
	when Connect function is called with a wrong password,
	then it returns an error`, func(t *testing.T) {
		t.Parallel()
		parsed, err := url.Parse(adminURL)
		require.NoError(t, err)
		parsed.User = url.UserPassword("bonsai", "wrong")

		_, err = postgres.Connect(t.Context(), parsed.String())

		require.Error(t, err)
	})
}

func TestRunMigrations(t *testing.T) {
	t.Parallel()
	t.Run(`Given a fresh database,
	when RunMigrations function is called twice,
	then the schema is at the last version, clean and has the expected tables`, func(t *testing.T) {
		t.Parallel()
		pool, err := postgres.Connect(t.Context(), newDatabaseURL(t))
		require.NoError(t, err)
		defer pool.Close()
		log := slog.New(slog.DiscardHandler)

		require.NoError(t, postgres.RunMigrations(t.Context(), pool, log))
		require.NoError(t, postgres.RunMigrations(t.Context(), pool, log))

		var version int64
		var dirty bool
		require.NoError(t, pool.QueryRow(t.Context(), "SELECT version, dirty FROM schema_migrations").Scan(&version, &dirty))
		require.Equal(t, int64(20261231160000), version)
		require.False(t, dirty)
		tables := []string{
			"users", "user_sessions", "species", "products", "user_products", "trees", "photos",
			"care_applications", "care_application_species", "care_application_trees", "care_application_products",
			"care_schedules", "care_schedule_species", "care_schedule_products",
			"health_problems", "health_cases", "health_case_trees", "health_observations", "care_schedule_trees", "tree_works", "planned_works", "planned_work_trees",
			"memos", "memo_trees", "done_memos", "done_memo_trees", "health_case_suggestions", "diagnosis_requests",
			"feeding_plans", "feeding_bottles", "feeding_bottle_products", "feeding_plan_weeks", "feeding_plan_marks",
			"reminder_failures", "care_rules", "care_rule_species", "care_rule_products",
		}
		for _, table := range tables {
			var exists bool
			require.NoError(t, pool.QueryRow(t.Context(), "SELECT to_regclass($1) IS NOT NULL", "public."+table).Scan(&exists))
			require.True(t, exists, table)
		}
		var exists bool
		require.NoError(t, pool.QueryRow(t.Context(), "SELECT to_regclass('public.user_species') IS NOT NULL").Scan(&exists))
		require.False(t, exists)
	})
}
