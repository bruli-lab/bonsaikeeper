//go:build functional

package harness

import (
	"context"
	"fmt"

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
