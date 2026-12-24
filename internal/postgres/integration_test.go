//go:build integration

package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// testURL is the database in docker-compose.test.yml.
const testURL = "postgres://companies:companies@127.0.0.1:5434/companies"

// TestMain creates the tables before the tests of this package run.
func TestMain(m *testing.M) {
	if err := migrateUp(); err != nil {
		fmt.Fprintf(os.Stderr, "create the tables: %v\n", err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func migrateUp() error {
	conn, err := sql.Open("pgx", testURL)
	if err != nil {
		return err
	}
	defer conn.Close()

	migrations, err := newMigrations(conn)
	if err != nil {
		return err
	}
	_, err = migrations.Up(context.Background())
	return err
}

func newMigrations(conn *sql.DB) (*goose.Provider, error) {
	return goose.NewProvider(goose.DialectPostgres, conn, os.DirFS("../../migrations"))
}

func TestMigrationsCanBeUndoneAndAppliedAgain(t *testing.T) {
	conn, err := sql.Open("pgx", testURL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	migrations, err := newMigrations(conn)
	if err != nil {
		t.Fatal(err)
	}

	checkTable := func(want bool) {
		t.Helper()
		var exists bool
		err := conn.QueryRowContext(t.Context(), "SELECT to_regclass('companies') IS NOT NULL").Scan(&exists)
		if err != nil {
			t.Fatal(err)
		}
		if exists != want {
			t.Fatalf("companies table exists = %t, want %t", exists, want)
		}
	}

	checkTable(true) // TestMain created it
	if _, err := migrations.DownTo(t.Context(), 0); err != nil {
		t.Fatal(err)
	}
	checkTable(false)
	if _, err := migrations.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkTable(true)
}

func TestPing(t *testing.T) {
	db, err := New(t.Context(), Config{URL: testURL, MaxConnections: 1, QueryTimeout: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := db.Ping(t.Context()); err != nil {
		t.Error(err)
	}
}
