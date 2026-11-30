//go:build infra

package postgres_test

import (
	"log/slog"
	"net/url"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

const postgresImage = "postgres:18"

func startPostgres(t *testing.T) string {
	t.Helper()
	container, err := tcpostgres.Run(
		t.Context(),
		postgresImage,
		tcpostgres.WithDatabase("bonsai_keeper"),
		tcpostgres.WithUsername("bonsai"),
		tcpostgres.WithPassword("bonsai"),
		tcpostgres.BasicWaitStrategies(),
	)
	testcontainers.CleanupContainer(t, container)
	require.NoError(t, err)
	dsn, err := container.ConnectionString(t.Context(), "sslmode=disable")
	require.NoError(t, err)
	return dsn
}

func TestConnect(t *testing.T) {
	t.Parallel()
	dsn := startPostgres(t)

	t.Run(`Given a running PostgreSQL,
	when Connect function is called with valid credentials,
	then it returns a pool that answers pings`, func(t *testing.T) {
		t.Parallel()

		pool, err := postgres.Connect(t.Context(), dsn)

		require.NoError(t, err)
		defer pool.Close()
		require.NoError(t, pool.Ping(t.Context()))
	})

	t.Run(`Given a running PostgreSQL,
	when Connect function is called with a wrong password,
	then it returns an error`, func(t *testing.T) {
		t.Parallel()
		parsed, err := url.Parse(dsn)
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
	then the schema is at the last version and clean`, func(t *testing.T) {
		t.Parallel()
		pool, err := postgres.Connect(t.Context(), startPostgres(t))
		require.NoError(t, err)
		defer pool.Close()
		log := slog.New(slog.DiscardHandler)

		require.NoError(t, postgres.RunMigrations(t.Context(), pool, log))
		require.NoError(t, postgres.RunMigrations(t.Context(), pool, log))

		var version int64
		var dirty bool
		require.NoError(t, pool.QueryRow(t.Context(), "SELECT version, dirty FROM schema_migrations").Scan(&version, &dirty))
		require.Equal(t, int64(20261130000000), version)
		require.False(t, dirty)
		require.NoError(t, pool.Ping(t.Context()))
	})
}
