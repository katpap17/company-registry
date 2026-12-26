// Runs the companies service
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/katpap17/company-registry/internal/auth"
	"github.com/katpap17/company-registry/internal/company"
	"github.com/katpap17/company-registry/internal/httpapi"
	"github.com/katpap17/company-registry/internal/kafka"
	"github.com/katpap17/company-registry/internal/outbox"
	"github.com/katpap17/company-registry/internal/postgres"
)

func main() {
	// Parse configuration
	cfg, err := loadConfig("config.yaml")
	if err != nil {
		fmt.Fprintf(os.Stderr, "cannot start the companies service:\n%v\n", err)
		os.Exit(1)
	}
	// Initialize logger
	level, err := cfg.Log.slogLevel()
	if err != nil {
		fmt.Fprintf(os.Stderr, "cannot start the companies service:\n%v\n", err)
		os.Exit(1)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))

	// Handle shutdown signals
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, cfg, logger); err != nil {
		logger.Error("companies service failed", "error", err)
		os.Exit(1)
	}
	logger.Info("companies service stopped")
}

// run serves requests and sends events until ctx is cancelled, then finishes
// the work in progress.
func run(ctx context.Context, cfg config, logger *slog.Logger) error {

	// Set up the database
	db, err := postgres.New(ctx, postgres.Config{
		URL:            cfg.Database.URL,
		MaxConnections: cfg.Database.MaxConnections,
		QueryTimeout:   cfg.Database.QueryTimeout,
	})
	if err != nil {
		return err
	}
	defer db.Close()

	// Set up the events
	publisher, err := kafka.NewPublisher(kafka.Config{
		Brokers:     cfg.Kafka.Brokers,
		Topic:       cfg.Kafka.Topic,
		SendTimeout: cfg.Kafka.SendTimeout,
	})
	if err != nil {
		return err
	}
	defer publisher.Close()

	worker := outbox.NewWorker(outbox.Config{
		PollInterval:    cfg.Outbox.PollInterval,
		BatchSize:       cfg.Outbox.BatchSize,
		WaitMax:         cfg.Outbox.WaitMax,
		KeepSentFor:     cfg.Outbox.KeepSentFor,
		ShutdownTimeout: cfg.HTTP.ShutdownTimeout,
		Logger:          logger,
		Store:           db,
		Publisher:       publisher,
	})

	// Start sending events and events cleanup
	ctx, stopWorker := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Go(func() { worker.Run(ctx) })
	wg.Go(func() { worker.RunCleanup(ctx) })
	defer wg.Wait()
	defer stopWorker()

	// Set up the server
	publicKey, err := os.ReadFile(cfg.JWT.PublicKeyFile)
	if err != nil {
		return fmt.Errorf("read the public key: %w", err)
	}
	verifier, err := auth.NewVerifier(publicKey, cfg.JWT.Issuer, cfg.JWT.Audience)
	if err != nil {
		return err
	}

	server := httpapi.NewServer(httpapi.Config{
		Addr:         cfg.HTTP.Addr,
		ReadTimeout:  cfg.HTTP.ReadTimeout,
		WriteTimeout: cfg.HTTP.WriteTimeout,
		Logger:       logger,
		PingDatabase: db.Ping,
		Companies:    company.NewService(db),
		Verifier:     verifier,
	})

	logger.Info("companies service starting", "addr", server.Addr)

	// Start the server
	serveErr := make(chan error, 1)
	go func() { serveErr <- server.ListenAndServe() }()

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve HTTP requests: %w", err)
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.HTTP.ShutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		// Some requests took too long. Close cuts them off.
		return fmt.Errorf("stop the HTTP server: %w", errors.Join(err, server.Close()))
	}
	return nil
}
