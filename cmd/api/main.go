// Runs the companies service
package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	run(ctx)
}

func run(ctx context.Context) {
	log.Print("companies service started")
	<-ctx.Done()
	log.Print("companies service stopped")
}
