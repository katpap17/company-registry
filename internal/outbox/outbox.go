// Package outbox sends the saved events.
package outbox

import (
	"context"
	"errors"
	"log/slog"
	"time"
	"uuid"
)

// Message is an event that is ready to be sent.
type Message struct {
	ID        int64
	EventID   uuid.UUID
	CompanyID uuid.UUID
	Payload   []byte
}

// Publisher sends one event, and returns once it has arrived.
type Publisher interface {
	Publish(ctx context.Context, m Message) error
}

// Store has the saved events. InOutboxTx runs the function in one transaction.
type Store interface {
	InOutboxTx(ctx context.Context, fn func(Tx) error) error
	// DeleteSent deletes the events sent before this time, and returns how many.
	DeleteSent(ctx context.Context, before time.Time) (int64, error)
}

// Tx is what can be done inside a transaction.
type Tx interface {
	// LockOutbox returns false if another worker has the lock. The lock is
	// released when the transaction ends.
	LockOutbox(ctx context.Context) (bool, error)
	// UnsentMessages returns the oldest first.
	UnsentMessages(ctx context.Context, limit int) ([]Message, error)
	MarkSent(ctx context.Context, ids []int64) error
}

const cleanupInterval = time.Hour

// Config holds what the worker needs.
type Config struct {
	PollInterval time.Duration
	BatchSize    int
	WaitMax      time.Duration
	KeepSentFor  time.Duration
	Logger       *slog.Logger
	Store        Store
	Publisher    Publisher
}

// Worker sends the saved events in the background.
type Worker struct {
	cfg Config
}

func NewWorker(cfg Config) *Worker {
	return &Worker{cfg: cfg}
}

// Run sends events until ctx is cancelled. It then finishes the current event.
// The rest stay in the outbox until the app starts again.
func (w *Worker) Run(ctx context.Context) {
	wait := w.cfg.PollInterval
	for ctx.Err() == nil {
		sent, err := w.sendBatch(ctx)

		if err != nil {
			if sent > 0 {
				wait = w.cfg.PollInterval // sending worked for a while, so start over
			}
			wait = min(wait*2, w.cfg.WaitMax)
			w.cfg.Logger.Error("sending events failed", "error", err, "retry_in", wait.String())
		} else {
			wait = w.cfg.PollInterval
			if sent == w.cfg.BatchSize {
				continue // there are probably more events
			}
		}

		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
}

// RunCleanup deletes old events now and then every hour, until ctx is cancelled.
func (w *Worker) RunCleanup(ctx context.Context) {
	ticker := time.NewTicker(cleanupInterval)
	defer ticker.Stop()
	for {
		w.deleteOldEvents(context.Background())
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// deleteOldEvents only logs a failure, because the next cleanup tries again.
func (w *Worker) deleteOldEvents(ctx context.Context) {
	deleted, err := w.cfg.Store.DeleteSent(ctx, time.Now().Add(-w.cfg.KeepSentFor))
	if err != nil {
		w.cfg.Logger.Error("deleting old events failed", "error", err)
		return
	}
	w.cfg.Logger.Info("old events deleted", "count", deleted)
}

// sendBatch sends the oldest events one at a time and stops at the first
// failure, so the events of a company never arrive in the wrong order. It also
// stops when ctx is cancelled, which is not a failure. It returns how many were
// sent and marked as sent.
func (w *Worker) sendBatch(ctx context.Context) (int, error) {
	// Stopping the app must not interrupt an event halfway, or the saving of
	// what was sent. Every send and query has its own time limit.
	workCtx := context.WithoutCancel(ctx)

	var sent []int64
	var sendErr error
	err := w.cfg.Store.InOutboxTx(workCtx, func(tx Tx) error {
		locked, err := tx.LockOutbox(workCtx)
		if err != nil || !locked {
			return err
		}
		messages, err := tx.UnsentMessages(workCtx, w.cfg.BatchSize)
		if err != nil {
			return err
		}
		for _, m := range messages {
			if ctx.Err() != nil {
				break
			}
			if sendErr = w.cfg.Publisher.Publish(workCtx, m); sendErr != nil {
				break
			}
			sent = append(sent, m.ID)
		}
		return tx.MarkSent(workCtx, sent)
	})
	if err != nil {
		return 0, errors.Join(sendErr, err)
	}
	return len(sent), sendErr
}
