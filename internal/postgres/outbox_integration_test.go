//go:build integration

package postgres

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/katpap17/company-registry/internal/company"
	"github.com/katpap17/company-registry/internal/outbox"
)

func savedEvents(t *testing.T, db *DB) []company.Event {
	t.Helper()
	rows, _ := db.pool.Query(t.Context(), "SELECT payload FROM outbox ORDER BY id")
	payloads, err := pgx.CollectRows(rows, pgx.RowTo[[]byte])
	if err != nil {
		t.Fatal(err)
	}
	var events []company.Event
	for _, payload := range payloads {
		var e company.Event
		if err := json.Unmarshal(payload, &e); err != nil {
			t.Fatal(err)
		}
		events = append(events, e)
	}
	return events
}

func TestEveryChangeSavesOneEvent(t *testing.T) {
	db := newTestDB(t)
	service := company.NewService(db)
	created, err := service.Create(t.Context(), newInput("Acme"))
	if err != nil {
		t.Fatal(err)
	}
	patch := company.PatchInput{Name: company.Optional[string]{Set: true, Value: new("New")}}
	// The second patch changes nothing, so it must not save an event.
	for range 2 {
		if _, err := service.Patch(t.Context(), created.ID, patch); err != nil {
			t.Fatal(err)
		}
	}
	if err := service.Delete(t.Context(), created.ID); err != nil {
		t.Fatal(err)
	}

	events := savedEvents(t, db)
	if len(events) != 3 {
		t.Fatalf("%d events were saved, want 3: %+v", len(events), events)
	}
	for i, want := range []string{company.CompanyCreated, company.CompanyUpdated, company.CompanyDeleted} {
		if events[i].Type != want || events[i].CompanyID != created.ID {
			t.Errorf("event %d = %+v, want %s for company %s", i, events[i], want, created.ID)
		}
	}
	if events[0].Company.Name != "Acme" || events[1].Company.Name != "New" || events[2].Company != nil {
		t.Errorf("the events have the wrong company: %+v", events)
	}
}

func TestNothingIsSavedWhenTheEventFails(t *testing.T) {
	db := newTestDB(t)
	service := company.NewService(db)
	created, err := service.Create(t.Context(), newInput("Acme"))
	if err != nil {
		t.Fatal(err)
	}

	// Without the table, saving an event fails.
	if _, err := db.pool.Exec(t.Context(), "ALTER TABLE outbox RENAME TO outbox_hidden"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.pool.Exec(context.Background(), "ALTER TABLE outbox_hidden RENAME TO outbox"); err != nil {
			t.Error(err)
		}
	})

	if _, err := service.Create(t.Context(), newInput("Other")); err == nil {
		t.Error("create succeeded without its event")
	}
	patch := company.PatchInput{Name: company.Optional[string]{Set: true, Value: new("New")}}
	if _, err := service.Patch(t.Context(), created.ID, patch); err == nil {
		t.Error("patch succeeded without its event")
	}
	if err := service.Delete(t.Context(), created.ID); err == nil {
		t.Error("delete succeeded without its event")
	}

	saved, err := service.Get(t.Context(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if count := countCompanies(t, db); saved.Name != "Acme" || count != 1 {
		t.Errorf("got %d companies and name %q, want 1 and Acme", count, saved.Name)
	}
}

func TestUnsentMessagesLeavesOutTheSentOnes(t *testing.T) {
	db := newTestDB(t)
	var ids []uuid.UUID
	for _, name := range []string{"A", "B", "C"} {
		c, err := company.NewService(db).Create(t.Context(), newInput(name))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, c.ID)
	}

	// Each round reads two events, but marks only the first one as sent.
	for _, want := range [][]uuid.UUID{ids[:2], ids[1:], ids[2:], nil} {
		var got []uuid.UUID
		err := db.InOutboxTx(t.Context(), func(tx outbox.Tx) error {
			messages, err := tx.UnsentMessages(t.Context(), 2)
			if err != nil || len(messages) == 0 {
				return err
			}
			for _, m := range messages {
				got = append(got, m.CompanyID)
			}
			return tx.MarkSent(t.Context(), []int64{messages[0].ID})
		})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, want) {
			t.Errorf("unsent events are for companies %v, want %v", got, want)
		}
	}
}

func TestOnlyOneWorkerGetsTheLock(t *testing.T) {
	db := newTestDB(t)
	checkLock := func(tx outbox.Tx, want bool) error {
		locked, err := tx.LockOutbox(t.Context())
		if locked != want {
			t.Errorf("got the lock = %t, want %t", locked, want)
		}
		return err
	}

	err := db.InOutboxTx(t.Context(), func(first outbox.Tx) error {
		if err := checkLock(first, true); err != nil {
			return err
		}
		return db.InOutboxTx(t.Context(), func(second outbox.Tx) error { return checkLock(second, false) })
	})
	if err != nil {
		t.Fatal(err)
	}
	// The first transaction has ended, so the lock is free again.
	err = db.InOutboxTx(t.Context(), func(third outbox.Tx) error { return checkLock(third, true) })
	if err != nil {
		t.Fatal(err)
	}
}

func TestDeleteSentKeepsNewAndUnsentEvents(t *testing.T) {
	db := newTestDB(t)
	_, err := db.pool.Exec(t.Context(), `
		INSERT INTO outbox (event_id, company_id, event_type, payload, created_at, sent_at) VALUES
			(gen_random_uuid(), gen_random_uuid(), 'old', '{}', now() - interval '8 days', now() - interval '8 days'),
			(gen_random_uuid(), gen_random_uuid(), 'new', '{}', now() - interval '8 days', now() - interval '6 days'),
			(gen_random_uuid(), gen_random_uuid(), 'unsent', '{}', now() - interval '8 days', NULL)`)
	if err != nil {
		t.Fatal(err)
	}

	deleted, err := db.DeleteSent(t.Context(), time.Now().Add(-7*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 1 {
		t.Errorf("deleted %d events, want 1", deleted)
	}

	rows, _ := db.pool.Query(t.Context(), "SELECT event_type FROM outbox ORDER BY id")
	left, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"new", "unsent"}; !slices.Equal(left, want) {
		t.Errorf("events left = %v, want %v", left, want)
	}
}
