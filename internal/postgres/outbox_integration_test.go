//go:build integration

package postgres

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/katpap17/company-registry/internal/company"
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
