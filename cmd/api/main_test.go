package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestRunStartsAnswersAndStops(t *testing.T) {
	// Ask the system for a free port, then release it for the server.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}

	cfg := config{HTTP: httpConfig{
		Addr:            addr,
		ReadTimeout:     5 * time.Second,
		WriteTimeout:    5 * time.Second,
		ShutdownTimeout: 5 * time.Second,
	}}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- run(ctx, cfg, slog.New(slog.DiscardHandler)) }()

	// The server needs a moment to start, so try for up to 5 seconds.
	var response *http.Response
	for range 500 {
		response, err = http.Get("http://" + addr + "/healthz")
		if err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("the server did not start: %v", err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", response.StatusCode)
	}

	cancel()
	select {
	case err := <-result:
		if err != nil {
			t.Errorf("run returned an error: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("run did not stop")
	}
}

func TestRunFailsWhenThePortIsTaken(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()

	cfg := config{HTTP: httpConfig{Addr: listener.Addr().String()}}
	if err := run(t.Context(), cfg, slog.New(slog.DiscardHandler)); err == nil {
		t.Error("expected an error")
	}
}
