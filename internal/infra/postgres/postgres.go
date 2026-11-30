package postgres

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/golang-migrate/migrate/v4"
	migratepgx "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
)

const (
	connectTimeout   = 10 * time.Second
	migrationTimeout = time.Minute
)

//go:embed migrations/*.sql
var migrations embed.FS

func Connect(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("failed to create database pool: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	if err = pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("failed to connect to the database: %w", err)
	}
	return pool, nil
}

func RunMigrations(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) (resultErr error) {
	ctx, cancel := context.WithTimeout(ctx, migrationTimeout)
	defer cancel()
	db := stdlib.OpenDBFromPool(pool)
	driver, err := migratepgx.WithInstance(db, &migratepgx.Config{StatementTimeout: 30 * time.Second})
	if err != nil {
		return errors.Join(fmt.Errorf("failed to initialize the migration driver: %w", err), db.Close())
	}
	source, err := iofs.New(migrations, "migrations")
	if err != nil {
		return errors.Join(fmt.Errorf("failed to open the embedded migrations: %w", err), driver.Close())
	}
	runner, err := migrate.NewWithInstance("iofs", source, "pgx5", driver)
	if err != nil {
		return errors.Join(fmt.Errorf("failed to initialize the migrations: %w", err), source.Close(), driver.Close())
	}
	defer func() {
		sourceErr, driverErr := runner.Close()
		resultErr = errors.Join(resultErr, sourceErr, driverErr)
	}()
	runner.LockTimeout = 15 * time.Second
	stop := context.AfterFunc(ctx, func() {
		select {
		case runner.GracefulStop <- true:
		default:
		}
	})
	defer stop()
	err = runner.Up()
	switch {
	case errors.Is(err, migrate.ErrNoChange):
		log.DebugContext(ctx, "Database schema is up to date")
		return nil
	case err != nil:
		return fmt.Errorf("failed to apply the migrations: %w", err)
	case ctx.Err() != nil:
		return fmt.Errorf("migrations interrupted: %w", ctx.Err())
	}
	version, dirty, err := runner.Version()
	if err != nil {
		return fmt.Errorf("failed to read the migration version: %w", err)
	}
	log.InfoContext(ctx, "Database migrations applied", "version", version, "dirty", dirty)
	return nil
}
