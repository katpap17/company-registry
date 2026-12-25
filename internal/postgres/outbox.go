package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/katpap17/company-registry/internal/company"
	"github.com/katpap17/company-registry/internal/outbox"
)

// outboxLock is the number of the lock that the worker holds while it sends.
// The number itself means nothing, but every copy of the app must use the same.
const outboxLock = 1

func (t *tx) InsertEvent(ctx context.Context, e company.Event) error {
	ctx, cancel := context.WithTimeout(ctx, t.queryTimeout)
	defer cancel()

	payload, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("write the event as JSON: %w", err)
	}
	_, err = t.pgTx.Exec(ctx, `
		INSERT INTO outbox (event_id, company_id, event_type, payload)
		VALUES ($1, $2, $3, $4)`,
		e.ID, e.CompanyID, e.Type, payload)
	if err != nil {
		return fmt.Errorf("insert the event: %w", err)
	}
	return nil
}

// InOutboxTx is inTx for the worker.
func (db *DB) InOutboxTx(ctx context.Context, fn func(outbox.Tx) error) error {
	return db.inTx(ctx, func(t *tx) error { return fn(t) })
}

func (db *DB) DeleteSent(ctx context.Context, before time.Time) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, db.queryTimeout)
	defer cancel()

	// Unsent events are always kept, because their sent_at is empty.
	result, err := db.pool.Exec(ctx, `DELETE FROM outbox WHERE sent_at < $1`, before)
	if err != nil {
		return 0, fmt.Errorf("delete the old events: %w", err)
	}
	return result.RowsAffected(), nil
}

// LockOutbox does not wait. Postgres releases the lock when the transaction
// ends, also if the app dies.
func (t *tx) LockOutbox(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, t.queryTimeout)
	defer cancel()

	var locked bool
	if err := t.pgTx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock($1)`, outboxLock).Scan(&locked); err != nil {
		return false, fmt.Errorf("lock the outbox: %w", err)
	}
	return locked, nil
}

func (t *tx) UnsentMessages(ctx context.Context, limit int) ([]outbox.Message, error) {
	ctx, cancel := context.WithTimeout(ctx, t.queryTimeout)
	defer cancel()

	// CollectRows also returns the error from Query.
	rows, _ := t.pgTx.Query(ctx, `
		SELECT id, event_id, company_id, payload
		FROM outbox WHERE sent_at IS NULL ORDER BY id LIMIT $1`, limit)
	messages, err := pgx.CollectRows(rows, pgx.RowToStructByPos[outbox.Message])
	if err != nil {
		return nil, fmt.Errorf("read the unsent events: %w", err)
	}
	return messages, nil
}

func (t *tx) MarkSent(ctx context.Context, ids []int64) error {
	ctx, cancel := context.WithTimeout(ctx, t.queryTimeout)
	defer cancel()

	if _, err := t.pgTx.Exec(ctx, `UPDATE outbox SET sent_at = now() WHERE id = ANY($1)`, ids); err != nil {
		return fmt.Errorf("mark the events as sent: %w", err)
	}
	return nil
}
