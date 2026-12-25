// Package postgres holds everything that talks to the database.
package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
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

// tx has the queries that run inside a transaction.
type tx struct {
	pgTx         pgx.Tx
	queryTimeout time.Duration
}

// inTx runs fn in a transaction, and commits only if fn returns no error.
func (db *DB) inTx(ctx context.Context, fn func(*tx) error) error {
	// Begin transaction
	beginCtx, cancel := context.WithTimeout(ctx, db.queryTimeout)
	defer cancel()
	pgTx, err := db.pool.Begin(beginCtx)
	if err != nil {
		return fmt.Errorf("begin the transaction: %w", err)
	}
	// Rollback if failed to commit
	defer func() {
		rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), db.queryTimeout)
		defer cancel()
		_ = pgTx.Rollback(rollbackCtx)
	}()

	// Run the function
	if err := fn(&tx{pgTx: pgTx, queryTimeout: db.queryTimeout}); err != nil {
		return err
	}
	// Commit
	commitCtx, cancel := context.WithTimeout(ctx, db.queryTimeout)
	defer cancel()
	if err := pgTx.Commit(commitCtx); err != nil {
		return fmt.Errorf("commit the transaction: %w", err)
	}
	return nil
}
