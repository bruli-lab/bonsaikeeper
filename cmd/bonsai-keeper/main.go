package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/config"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/postgres"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/tracing"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web"
	"github.com/bruli-lab/bonsaiKeeper/internal/infra/web/i18n"
)

const serviceName = "bonsai-keeper"

func main() {
	if err := run(); err != nil {
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	conf, err := config.New()
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Error reading config: %s\n", err)
		return err
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: conf.LogLevel})).With("service", serviceName)

	tracingProv, err := tracing.InitTracing(ctx, serviceName)
	if err != nil {
		log.ErrorContext(ctx, "Error initializing tracing", "err", err)
		return err
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), conf.ShutdownTimeout)
		defer cancel()
		if err := tracingProv.Shutdown(shutdownCtx); err != nil {
			log.ErrorContext(ctx, "Error shutting down tracing", "err", err)
		}
	}()

	bundle, err := i18n.NewBundle(conf.DefaultLocale)
	if err != nil {
		log.ErrorContext(ctx, "Error loading translations", "err", err)
		return err
	}

	pool, err := postgres.Connect(ctx, conf.Database.URL())
	if err != nil {
		log.ErrorContext(ctx, "Error connecting to the database", "err", err)
		return err
	}
	defer pool.Close()
	if err = postgres.RunMigrations(ctx, pool, log); err != nil {
		log.ErrorContext(ctx, "Error applying database migrations", "err", err)
		return err
	}

	handler, err := web.NewHandler(&web.Options{Bundle: bundle, Readiness: pool, CookieSecure: conf.CookieSecure, Log: log})
	if err != nil {
		log.ErrorContext(ctx, "Error building the web handler", "err", err)
		return err
	}
	return serve(ctx, log, conf, handler)
}

func serve(ctx context.Context, log *slog.Logger, conf *config.Config, handler http.Handler) error {
	ln, err := new(net.ListenConfig).Listen(ctx, "tcp", conf.ServerHost)
	if err != nil {
		log.ErrorContext(ctx, "Error starting server", "err", err)
		return err
	}
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	serverErr := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()
	log.InfoContext(ctx, "Server started", "host", conf.ServerHost)

	select {
	case err = <-serverErr:
		log.ErrorContext(ctx, "Error running server", "err", err)
		return err
	case <-ctx.Done():
		log.InfoContext(ctx, "Shutdown signal received")
	}
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), conf.ShutdownTimeout)
	defer cancel()
	if err = srv.Shutdown(shutdownCtx); err != nil {
		log.ErrorContext(ctx, "Error shutting down server", "err", err)
		return err
	}
	return nil
}
