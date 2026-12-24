// Runs the companies service
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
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

	run(ctx, logger)
}

func run(ctx context.Context, logger *slog.Logger) {
	logger.Info("companies service started")
	<-ctx.Done()
	logger.Info("companies service stopped")
}
