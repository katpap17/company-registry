package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// unusedDatabase is enough to start, because connections open only when needed.
var unusedDatabase = databaseConfig{
	URL:            "postgres://127.0.0.1:1/companies",
	MaxConnections: 1,
	QueryTimeout:   time.Second,
}

// unusedKafka is also enough to start, for the same reason.
var unusedKafka = kafkaConfig{
	Brokers:     []string{"127.0.0.1:1"},
	Topic:       "events",
	SendTimeout: time.Second,
}

var testOutbox = outboxConfig{
	PollInterval: time.Second,
	BatchSize:    1,
	WaitMax:      time.Second,
	KeepSentFor:  time.Hour,
}

// newJWTConfig creates a public key file, because the service needs one to start.
func newJWTConfig(t *testing.T) jwtConfig {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "public.pem")
	if err := os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return jwtConfig{PublicKeyFile: file, Issuer: "issuer", Audience: "audience"}
}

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

	cfg := config{
		HTTP: httpConfig{
			Addr:            addr,
			ReadTimeout:     5 * time.Second,
			WriteTimeout:    5 * time.Second,
			ShutdownTimeout: 5 * time.Second,
		},
		Database: unusedDatabase,
		Kafka:    unusedKafka,
		Outbox:   testOutbox,
		JWT:      newJWTConfig(t),
	}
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

	cfg := config{
		HTTP:     httpConfig{Addr: listener.Addr().String()},
		Database: unusedDatabase,
		Kafka:    unusedKafka,
		Outbox:   testOutbox,
		JWT:      newJWTConfig(t),
	}
	err = run(t.Context(), cfg, slog.New(slog.DiscardHandler))
	if !errors.Is(err, syscall.EADDRINUSE) {
		t.Errorf("error = %v, want one that says the port is taken", err)
	}
}
