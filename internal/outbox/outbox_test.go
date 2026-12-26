package outbox

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

// fakeStore keeps the unsent events in memory. It is also its own transaction.
type fakeStore struct {
	unsent      []Message
	beforeBatch func() error
	otherWorker bool        // another worker has the lock
	markErr     error       // returned by MarkSent
	cleanups    []time.Time // the time given to each DeleteSent
}

func (s *fakeStore) InOutboxTx(_ context.Context, fn func(Tx) error) error {
	if s.beforeBatch != nil {
		if err := s.beforeBatch(); err != nil {
			return err
		}
	}
	return fn(s)
}

func (s *fakeStore) LockOutbox(context.Context) (bool, error) { return !s.otherWorker, nil }

func (s *fakeStore) UnsentMessages(_ context.Context, limit int) ([]Message, error) {
	return slices.Clone(s.unsent[:min(limit, len(s.unsent))]), nil
}

func (s *fakeStore) MarkSent(ctx context.Context, ids []int64) error {
	if err := errors.Join(ctx.Err(), s.markErr); err != nil {
		return err
	}
	s.unsent = slices.DeleteFunc(s.unsent, func(m Message) bool { return slices.Contains(ids, m.ID) })
	return nil
}

func (s *fakeStore) DeleteSent(_ context.Context, before time.Time) (int64, error) {
	s.cleanups = append(s.cleanups, before)
	return 0, nil
}

type fakePublisher func(ctx context.Context, m Message) error

func (f fakePublisher) Publish(ctx context.Context, m Message) error { return f(ctx, m) }

func newMessages(count int) []Message {
	var messages []Message
	for i := range count {
		messages = append(messages, Message{ID: int64(i + 1)})
	}
	return messages
}

func newTestWorker(store Store, publish fakePublisher) *Worker {
	return NewWorker(Config{
		PollInterval: 3 * time.Second,
		BatchSize:    10,
		WaitMax:      10 * time.Second,
		KeepSentFor:  24 * time.Hour,
		Logger:       slog.New(slog.DiscardHandler),
		Store:        store,
		Publisher:    publish,
	})
}

func TestSendBatchDoesNothingWithoutTheLock(t *testing.T) {
	store := &fakeStore{unsent: newMessages(1), otherWorker: true}
	worker := newTestWorker(store, func(context.Context, Message) error {
		t.Error("an event was sent")
		return nil
	})
	if sent, err := worker.sendBatch(t.Context()); sent != 0 || err != nil {
		t.Errorf("sent %d events with error %v, want 0 and no error", sent, err)
	}
}

func TestSendBatchStopsAtTheFirstFailure(t *testing.T) {
	store := &fakeStore{unsent: newMessages(3)}
	failed := errors.New("Kafka is down")
	worker := newTestWorker(store, func(_ context.Context, m Message) error {
		if m.ID == 2 {
			return failed
		}
		return nil
	})
	if sent, err := worker.sendBatch(t.Context()); sent != 1 || !errors.Is(err, failed) {
		t.Errorf("sent %d events with error %v, want 1 and %v", sent, err, failed)
	}
	if len(store.unsent) != 2 || store.unsent[0].ID != 2 {
		t.Errorf("unsent events = %+v, want 2 and 3", store.unsent)
	}
}

// Time in the tests below is simulated, so they do not really wait.

func TestRunWaitsBetweenBatches(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		failed := errors.New("the database is down")
		batches := []struct {
			events   int
			err      error
			wantWait time.Duration // until the next batch
		}{
			{events: 0, wantWait: 3 * time.Second},
			{events: 10, wantWait: 0}, // full batch
			{err: failed, wantWait: 6 * time.Second},
			{err: failed, wantWait: 10 * time.Second}, // the longest wait
			{err: failed, wantWait: 10 * time.Second},
			{events: 1, wantWait: 3 * time.Second},
			{err: failed, wantWait: 6 * time.Second}, // starts over
		}

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var starts []time.Time
		store := &fakeStore{}
		store.beforeBatch = func() error {
			starts = append(starts, time.Now())
			if len(starts) > len(batches) {
				cancel()
				return nil
			}
			batch := batches[len(starts)-1]
			store.unsent = newMessages(batch.events)
			return batch.err
		}
		newTestWorker(store, func(context.Context, Message) error { return nil }).Run(ctx)

		for i, batch := range batches {
			if got := starts[i+1].Sub(starts[i]); got != batch.wantWait {
				t.Errorf("wait after batch %d = %v, want %v", i, got, batch.wantWait)
			}
		}
	})
}

func TestRunRetriesSoonerAfterSendingSomeEvents(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		failed := errors.New("Kafka is down")
		var tries []time.Time // of event 2
		store := &fakeStore{unsent: newMessages(3)}
		newTestWorker(store, func(_ context.Context, m Message) error {
			switch m.ID {
			case 2:
				tries = append(tries, time.Now())
				if len(tries) <= 2 {
					return failed
				}
			case 3:
				tries = append(tries, time.Now())
				if len(tries) == 5 {
					cancel()
				}
				return failed
			}
			return nil
		}).Run(ctx)

		// The third try sends event 2 and then fails on event 3 at once. The
		// wait after it would be 10 seconds if it did not start over.
		want := []time.Duration{6 * time.Second, 10 * time.Second, 0, 6 * time.Second}
		for i, wantWait := range want {
			if got := tries[i+1].Sub(tries[i]); got != wantWait {
				t.Errorf("wait after try %d = %v, want %v", i, got, wantWait)
			}
		}
	})
}

func TestSendBatchCountsOnlyEventsMarkedAsSent(t *testing.T) {
	failed := errors.New("the database is down")
	store := &fakeStore{unsent: newMessages(2), markErr: failed}
	worker := newTestWorker(store, func(context.Context, Message) error { return nil })
	if sent, err := worker.sendBatch(t.Context()); sent != 0 || !errors.Is(err, failed) {
		t.Errorf("sent %d events with error %v, want 0 and %v", sent, err, failed)
	}
}

func TestRunFinishesOnlyTheCurrentEventWhenStopped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		start := time.Now()
		store := &fakeStore{unsent: newMessages(3)}
		newTestWorker(store, func(sendCtx context.Context, _ Message) error {
			cancel() // the app stops while the first event is being sent
			select {
			case <-time.After(4 * time.Second):
				return nil
			case <-sendCtx.Done():
				return sendCtx.Err()
			}
		}).Run(ctx)

		if got := time.Since(start); got != 4*time.Second {
			t.Errorf("stopped after %v, want 4s", got)
		}
		if len(store.unsent) != 2 || store.unsent[0].ID != 2 {
			t.Errorf("unsent events = %+v, want 2 and 3", store.unsent)
		}
	})
}

func TestRunCleanupDeletesOldEventsEveryHour(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		ctx, cancel := context.WithTimeout(t.Context(), 150*time.Minute)
		defer cancel()
		store := &fakeStore{}
		newTestWorker(store, nil).RunCleanup(ctx)

		// Once at the start and then every hour, each time keeping one day.
		oldest := start.Add(-24 * time.Hour)
		want := []time.Time{oldest, oldest.Add(time.Hour), oldest.Add(2 * time.Hour)}
		if !slices.EqualFunc(store.cleanups, want, time.Time.Equal) {
			t.Errorf("deleted events sent before %v, want %v", store.cleanups, want)
		}
	})
}
