// Package postgres holds everything that talks to the database.
package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Config holds what the database connection needs.
type Config struct {
	URL            string
	MaxConnections int32
	QueryTimeout   time.Duration
}

// DB is a pool of database connections.
type DB struct {
	pool         *pgxpool.Pool
	queryTimeout time.Duration
}

// New prepares the connections, but opens them only when they are needed. It
// therefore succeeds even when the database is down.
func New(ctx context.Context, cfg Config) (*DB, error) {
	poolConfig, err := pgxpool.ParseConfig(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("read the database URL: %w", err)
	}
	poolConfig.MaxConns = cfg.MaxConnections

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("create the database connections: %w", err)
	}
	return &DB{pool: pool, queryTimeout: cfg.QueryTimeout}, nil
}

// Ping checks that the database can be reached.
func (db *DB) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, db.queryTimeout)
	defer cancel()

	if err := db.pool.Ping(ctx); err != nil {
		return fmt.Errorf("reach the database: %w", err)
	}
	return nil
}

// Close closes all connections, after the running queries have finished.
func (db *DB) Close() {
	db.pool.Close()
}
