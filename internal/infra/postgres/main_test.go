//go:build infra

package postgres_test

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

const postgresImage = "postgres:18"

var adminURL string

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	ctx := context.Background()
	container, err := tcpostgres.Run(
		ctx,
		postgresImage,
		tcpostgres.WithDatabase("bonsai_keeper"),
		tcpostgres.WithUsername("bonsai"),
		tcpostgres.WithPassword("bonsai"),
		tcpostgres.BasicWaitStrategies(),
	)
	defer func() { _ = testcontainers.TerminateContainer(container) }()
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if adminURL, err = container.ConnectionString(ctx, "sslmode=disable"); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return m.Run()
}

func tracer() trace.Tracer {
	return noop.NewTracerProvider().Tracer("test")
}

func newDatabaseURL(t *testing.T) string {
	t.Helper()
	admin, err := pgx.Connect(t.Context(), adminURL)
	require.NoError(t, err)
	defer func() { _ = admin.Close(context.Background()) }()
	name := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = admin.Exec(t.Context(), "CREATE DATABASE "+pgx.Identifier{name}.Sanitize())
	require.NoError(t, err)
	parsed, err := url.Parse(adminURL)
	require.NoError(t, err)
	parsed.Path = "/" + name
	return parsed.String()
}

func newPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := postgres.Connect(t.Context(), newDatabaseURL(t))
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	require.NoError(t, postgres.RunMigrations(t.Context(), pool, slog.New(slog.DiscardHandler)))
	return pool
}
