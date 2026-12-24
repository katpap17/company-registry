package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// validHTTP is the http part of the file, for tests about other settings.
const validHTTP = `
http:
  addr: ":8080"
  read_timeout: 5s
  write_timeout: 10s
  shutdown_timeout: 15s
`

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
			file:      validHTTP + "log:\n  level: warn\n",
			wantLevel: "warn",
		},
		{
			name:      "environment variable wins over the file",
			file:      validHTTP + "log:\n  level: warn\n",
			env:       "debug",
			wantLevel: "debug",
		},
		{
			name:     "invalid level in the file",
			file:     validHTTP + "log:\n  level: loud\n",
			wantErrs: []string{`"loud"`},
		},
		{
			name:     "invalid level in the environment",
			file:     validHTTP + "log:\n  level: info\n",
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
			file:     validHTTP + "log:\n  level: info\n---\nlog:\n  level: debug\n",
			wantErrs: []string{"config.yaml"},
		},
		{
			name:     "all problems are listed together",
			file:     "colour: blue\nlog:\n  levl: info\n",
			wantErrs: []string{"colour", "levl", "log.level"},
		},
		{
			name: "missing http settings",
			file: "log:\n  level: info\n",
			wantErrs: []string{
				"http.addr", "http.read_timeout", "http.write_timeout", "http.shutdown_timeout",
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

func TestLoadConfigReadsHTTPSettings(t *testing.T) {
	t.Setenv("LOG_LEVEL", "info")
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(validHTTP), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := loadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	want := httpConfig{
		Addr:            ":8080",
		ReadTimeout:     5 * time.Second,
		WriteTimeout:    10 * time.Second,
		ShutdownTimeout: 15 * time.Second,
	}
	if cfg.HTTP != want {
		t.Errorf("http settings = %+v, want %+v", cfg.HTTP, want)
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
	if _, err := loadConfig("../../config.yaml"); err != nil {
		t.Fatal(err)
	}
}
