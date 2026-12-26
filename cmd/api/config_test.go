package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// validSettings is everything in the file except the log level.
const validSettings = `
http:
  addr: ":8080"
  read_timeout: 5s
  write_timeout: 10s
  shutdown_timeout: 15s
database:
  max_connections: 10
  query_timeout: 3s
kafka:
  topic: events
  send_timeout: 5s
outbox:
  poll_interval: 1s
  batch_size: 100
  wait_max: 1m
  keep_sent_for: 168h
`

func setRequiredEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://localhost/companies")
	t.Setenv("KAFKA_BROKERS", "one:9092,two:9092")
	t.Setenv("JWT_PUBLIC_KEY_FILE", "public.pem")
	t.Setenv("JWT_ISSUER", "issuer")
	t.Setenv("JWT_AUDIENCE", "audience")
}

func TestLoadConfig(t *testing.T) {
	tests := []struct {
		name      string
		file      string
		env       string // value of LOG_LEVEL, empty means not set
		wantLevel string
		wantErrs  []string // every text must appear in the error
		notInErr  string   // this text must not appear in the error
	}{
		{
			name:      "value from the file",
			file:      validSettings + "log:\n  level: warn\n",
			wantLevel: "warn",
		},
		{
			name:      "environment variable wins over the file",
			file:      validSettings + "log:\n  level: warn\n",
			env:       "debug",
			wantLevel: "debug",
		},
		{
			name:     "invalid level in the file",
			file:     validSettings + "log:\n  level: loud\n",
			wantErrs: []string{`"loud"`},
		},
		{
			name:     "invalid level in the environment",
			file:     validSettings + "log:\n  level: info\n",
			env:      "loud",
			wantErrs: []string{`"loud"`},
		},
		{
			name:     "empty file",
			file:     "",
			wantErrs: []string{"log.level"},
		},
		{
			name:     "broken YAML",
			file:     "log: [",
			wantErrs: []string{"config.yaml"},
			notInErr: "log.level", // the level was never read, so it is not the problem
		},
		{
			name:     "second document",
			file:     validSettings + "log:\n  level: info\n---\nlog:\n  level: debug\n",
			wantErrs: []string{"config.yaml"},
		},
		{
			name:     "all problems are listed together",
			file:     "colour: blue\nlog:\n  levl: info\n",
			wantErrs: []string{"colour", "levl", "log.level"},
		},
		{
			name: "missing settings",
			file: "log:\n  level: info\n",
			wantErrs: []string{
				"http.addr", "http.read_timeout", "http.write_timeout", "http.shutdown_timeout",
				"database.max_connections", "database.query_timeout",
				"kafka.topic", "kafka.send_timeout",
				"outbox.poll_interval", "outbox.batch_size", "outbox.wait_max", "outbox.keep_sent_for",
			},
		},
		{
			name:     "time without a unit",
			file:     "http:\n  addr: \":8080\"\n  read_timeout: 5\n  write_timeout: 10s\n  shutdown_timeout: 15s\nlog:\n  level: info\n",
			wantErrs: []string{"line 3"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("LOG_LEVEL", tt.env)
			setRequiredEnv(t)
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte(tt.file), 0o600); err != nil {
				t.Fatal(err)
			}

			cfg, err := loadConfig(path)

			if len(tt.wantErrs) == 0 {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if cfg.Log.Level != tt.wantLevel {
					t.Errorf("level = %q, want %q", cfg.Log.Level, tt.wantLevel)
				}
				return
			}

			if err == nil {
				t.Fatal("expected an error")
			}
			for _, want := range tt.wantErrs {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %q", err, want)
				}
			}
			if tt.notInErr != "" && strings.Contains(err.Error(), tt.notInErr) {
				t.Errorf("error %q should not mention %q", err, tt.notInErr)
			}
		})
	}
}

func TestLoadConfigReadsAllSettings(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("LOG_LEVEL", "info")
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(validSettings), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := loadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	want := config{
		HTTP: httpConfig{
			Addr:            ":8080",
			ReadTimeout:     5 * time.Second,
			WriteTimeout:    10 * time.Second,
			ShutdownTimeout: 15 * time.Second,
		},
		Database: databaseConfig{
			URL:            "postgres://localhost/companies",
			MaxConnections: 10,
			QueryTimeout:   3 * time.Second,
		},
		Kafka: kafkaConfig{
			Brokers:     []string{"one:9092", "two:9092"},
			Topic:       "events",
			SendTimeout: 5 * time.Second,
		},
		Outbox: outboxConfig{
			PollInterval: time.Second,
			BatchSize:    100,
			WaitMax:      time.Minute,
			KeepSentFor:  168 * time.Hour,
		},
		JWT: jwtConfig{PublicKeyFile: "public.pem", Issuer: "issuer", Audience: "audience"},
		Log: logConfig{Level: "info"},
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Errorf("settings = %+v, want %+v", cfg, want)
	}
}

func TestEnvironmentVariablesWinOverTheFile(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("DATABASE_MAX_CONNECTIONS", "25")
	t.Setenv("KAFKA_TOPIC", "other-topic")
	t.Setenv("OUTBOX_KEEP_SENT_FOR", "1m")
	cfg, err := loadConfig("../../config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Database.MaxConnections != 25 || cfg.Kafka.Topic != "other-topic" || cfg.Outbox.KeepSentFor != time.Minute {
		t.Errorf("settings = %+v, want the values from the environment", cfg)
	}
}

func TestAtLeastTwoDatabaseConnections(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("DATABASE_MAX_CONNECTIONS", "1")
	if _, err := loadConfig("../../config.yaml"); err == nil || !strings.Contains(err.Error(), "database.max_connections") {
		t.Errorf("error with 1 connection = %v, want one about database.max_connections", err)
	}
	t.Setenv("DATABASE_MAX_CONNECTIONS", "2")
	if _, err := loadConfig("../../config.yaml"); err != nil {
		t.Errorf("error with 2 connections = %v, want none", err)
	}
}

func TestInvalidEnvironmentVariablesAreListed(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("DATABASE_MAX_CONNECTIONS", "many")
	t.Setenv("OUTBOX_KEEP_SENT_FOR", "7 days")
	_, err := loadConfig("../../config.yaml")
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{`"many"`, `"7 days"`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %s", err, want)
		}
	}
}

func TestLoadConfigListsMissingEnvironmentVariables(t *testing.T) {
	required := []string{"DATABASE_URL", "KAFKA_BROKERS", "JWT_PUBLIC_KEY_FILE", "JWT_ISSUER", "JWT_AUDIENCE"}
	for _, name := range required {
		t.Setenv(name, "")
	}
	_, err := loadConfig("../../config.yaml")
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, name := range required {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not mention %s", err, name)
		}
	}
}

func TestLoadConfigMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.yaml")
	if _, err := loadConfig(path); err == nil {
		t.Fatal("expected an error")
	}
}

func TestProjectConfigFileIsValid(t *testing.T) {
	t.Setenv("LOG_LEVEL", "")
	setRequiredEnv(t)
	if _, err := loadConfig("../../config.yaml"); err != nil {
		t.Fatal(err)
	}
}
