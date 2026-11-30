//go:build functional

package harness

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

const postgresImage = "postgres:18"

func StartPostgres(ctx context.Context) (dsn string, cleanup func(), err error) {
	container, err := tcpostgres.Run(
		ctx,
		postgresImage,
		tcpostgres.WithDatabase("bonsai_keeper"),
		tcpostgres.WithUsername("bonsai"),
		tcpostgres.WithPassword("bonsai"),
		tcpostgres.BasicWaitStrategies(),
	)
	cleanup = func() { _ = testcontainers.TerminateContainer(container) }
	if err != nil {
		cleanup()
		return "", nil, fmt.Errorf("failed to start PostgreSQL: %w", err)
	}
	dsn, err = container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		cleanup()
		return "", nil, fmt.Errorf("failed to read the PostgreSQL connection string: %w", err)
	}
	return dsn, cleanup, nil
}

func NewDatabase(t *testing.T, adminURL string) string {
	t.Helper()
	admin, err := pgx.Connect(t.Context(), adminURL)
	require.NoError(t, err)
	defer func() { _ = admin.Close(context.Background()) }()
	name := "functional_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = admin.Exec(t.Context(), "CREATE DATABASE "+pgx.Identifier{name}.Sanitize())
	require.NoError(t, err)
	parsed, err := url.Parse(adminURL)
	require.NoError(t, err)
	parsed.Path = "/" + name
	return parsed.String()
}
