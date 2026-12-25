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

// newJWTConfig creates a public key file, because the service needs one to
// start. Tokens signed with the returned private key are accepted.
func newJWTConfig(t *testing.T) (jwtConfig, *rsa.PrivateKey) {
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
	return jwtConfig{PublicKeyFile: file, Issuer: "issuer", Audience: "audience"}, key
}

// startService runs the service on a free port and waits until it answers. Call
// stop to shut it down and get the error from run.
func startService(t *testing.T, cfg config) (url string, stop func() error) {
	t.Helper()
	// Ask the system for a free port, then release it for the server.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cfg.HTTP.Addr = listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	result := make(chan error, 1)
	go func() { result <- run(ctx, cfg, slog.New(slog.DiscardHandler)) }()
	stop = func() error {
		cancel()
		select {
		case err := <-result:
			return err
		case <-time.After(10 * time.Second):
			return errors.New("run did not stop")
		}
	}

	// The server needs a moment to start, so try for up to 5 seconds.
	url = "http://" + cfg.HTTP.Addr
	for range 500 {
		var response *http.Response
		response, err = http.Get(url + "/healthz")
		if err == nil {
			_ = response.Body.Close()
			return url, stop
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the server did not start: %v", errors.Join(err, stop()))
	return "", nil
}

func TestRunStartsAndStops(t *testing.T) {
	jwtCfg, _ := newJWTConfig(t)
	_, stop := startService(t, config{
		HTTP: httpConfig{
			ReadTimeout:     5 * time.Second,
			WriteTimeout:    5 * time.Second,
			ShutdownTimeout: 5 * time.Second,
		},
		Database: unusedDatabase,
		Kafka:    unusedKafka,
		Outbox:   testOutbox,
		JWT:      jwtCfg,
	})
	if err := stop(); err != nil {
		t.Errorf("run returned an error: %v", err)
	}
}

func TestRunFailsWhenThePortIsTaken(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()

	jwtCfg, _ := newJWTConfig(t)
	cfg := config{
		HTTP:     httpConfig{Addr: listener.Addr().String()},
		Database: unusedDatabase,
		Kafka:    unusedKafka,
		Outbox:   testOutbox,
		JWT:      jwtCfg,
	}
	err = run(t.Context(), cfg, slog.New(slog.DiscardHandler))
	if !errors.Is(err, syscall.EADDRINUSE) {
		t.Errorf("error = %v, want one that says the port is taken", err)
	}
}
