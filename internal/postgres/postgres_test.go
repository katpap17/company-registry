package postgres

import (
	"strings"
	"testing"
	"time"
)

func TestNewDoesNotShowThePassword(t *testing.T) {
	for _, url := range []string{
		"postgres://user:hunter2@localhost:notaport/companies",
		"postgres://user:hunter2@localhost/companies?sslmode=wrong",
		"host=localhost password=hunter2 sslmode=wrong",
	} {
		_, err := New(t.Context(), Config{URL: url, MaxConnections: 1, QueryTimeout: time.Second})
		if err == nil {
			t.Errorf("expected an error for %q", url)
			continue
		}
		if strings.Contains(err.Error(), "hunter2") {
			t.Errorf("the error contains the password: %v", err)
		}
	}
}

func TestPingFailsWhenTheDatabaseIsDown(t *testing.T) {
	// Nothing listens on port 1.
	db, err := New(t.Context(), Config{
		URL:            "postgres://user:pass@127.0.0.1:1/companies",
		MaxConnections: 1,
		QueryTimeout:   time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := db.Ping(t.Context()); err == nil {
		t.Error("expected an error")
	}
}
