package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
			file:      "log:\n  level: warn\n",
			wantLevel: "warn",
		},
		{
			name:      "environment variable wins over the file",
			file:      "log:\n  level: warn\n",
			env:       "debug",
			wantLevel: "debug",
		},
		{
			name:     "invalid level in the file",
			file:     "log:\n  level: loud\n",
			wantErrs: []string{`"loud"`},
		},
		{
			name:     "invalid level in the environment",
			file:     "log:\n  level: info\n",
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
			file:     "log:\n  level: info\n---\nlog:\n  level: debug\n",
			wantErrs: []string{"config.yaml"},
		},
		{
			name:     "all problems are listed together",
			file:     "colour: blue\nlog:\n  levl: info\n",
			wantErrs: []string{"colour", "levl", "log.level"},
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
