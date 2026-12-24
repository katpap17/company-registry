//go:build integration

package postgres

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"
	"uuid"

	"github.com/katpap17/company-registry/internal/company"
)

// newTestDB connects to the test database and empties the tables.
func newTestDB(t *testing.T) *DB {
	t.Helper()
	db, err := New(t.Context(), Config{URL: testURL, MaxConnections: 10, QueryTimeout: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if _, err := db.pool.Exec(t.Context(), "TRUNCATE companies"); err != nil {
		t.Fatal(err)
	}
	return db
}

func newInput(name string) company.CreateInput {
	return company.CreateInput{
		Name:        &name,
		Description: new("Makes everything"),
		Employees:   new(int32(25)),
		Registered:  new(true),
		Type:        new(company.NonProfit),
	}
}

func countCompanies(t *testing.T, db *DB) int {
	t.Helper()
	var count int
	if err := db.pool.QueryRow(t.Context(), "SELECT count(*) FROM companies").Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestGetReturnsTheCreatedCompany(t *testing.T) {
	service := company.NewService(newTestDB(t))
	want, err := service.Create(t.Context(), newInput("Acme"))
	if err != nil {
		t.Fatal(err)
	}

	got, err := service.Get(t.Context(), want.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}

	if _, err := service.Get(t.Context(), uuid.New()); !errors.Is(err, company.ErrNotFound) {
		t.Errorf("error for an unknown ID = %v, want ErrNotFound", err)
	}
}

func TestNameExistsIgnoresCapitals(t *testing.T) {
	db := newTestDB(t)
	if _, err := company.NewService(db).Create(t.Context(), newInput("Άλφα")); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"Άλφα": true, "ΆΛΦΑ": true, "Βήτα": false} {
		err := db.InTx(t.Context(), func(tx company.Tx) error {
			got, err := tx.NameExists(t.Context(), name, uuid.New())
			if got != want {
				t.Errorf("name %q exists = %t, want %t", name, got, want)
			}
			return err
		})
		if err != nil {
			t.Error(err)
		}
	}
}

// Without the name check, only the unique index can stop the second company.
func TestInsertCompanyReportsATakenName(t *testing.T) {
	db := newTestDB(t)
	insert := func(name string) error {
		c, err := company.New(newInput(name), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return db.InTx(t.Context(), func(tx company.Tx) error { return tx.InsertCompany(t.Context(), c) })
	}

	if err := insert("Acme"); err != nil {
		t.Fatal(err)
	}
	if err := insert("ACME"); !errors.Is(err, company.ErrNameTaken) {
		t.Errorf("error = %v, want ErrNameTaken", err)
	}
}

func TestOnlyOneOfManySimultaneousCreatesSucceeds(t *testing.T) {
	db := newTestDB(t)
	service := company.NewService(db)

	const requests = 10
	start := make(chan struct{})
	results := make(chan error, requests)
	for range requests {
		go func() {
			<-start
			_, err := service.Create(t.Context(), newInput("Acme"))
			results <- err
		}()
	}
	close(start)

	succeeded := 0
	for range requests {
		if err := <-results; err == nil {
			succeeded++
		} else if !errors.Is(err, company.ErrNameTaken) {
			t.Errorf("error = %v, want ErrNameTaken", err)
		}
	}
	if saved := countCompanies(t, db); succeeded != 1 || saved != 1 {
		t.Errorf("%d requests succeeded and %d companies were saved, want 1 and 1", succeeded, saved)
	}
}

func TestInTxSavesNothingAfterAnError(t *testing.T) {
	db := newTestDB(t)
	c, err := company.New(newInput("Acme"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("something went wrong")

	err = db.InTx(t.Context(), func(tx company.Tx) error {
		if err := tx.InsertCompany(t.Context(), c); err != nil {
			return err
		}
		return failure
	})

	if !errors.Is(err, failure) {
		t.Errorf("error = %v, want %v", err, failure)
	}
	if saved := countCompanies(t, db); saved != 0 {
		t.Errorf("%d companies were saved, want none", saved)
	}
}

func TestPatchSavesTheChanges(t *testing.T) {
	service := company.NewService(newTestDB(t))
	created, err := service.Create(t.Context(), newInput("Acme"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Create(t.Context(), newInput("Taken")); err != nil {
		t.Fatal(err)
	}

	// A company can change the capital letters of its own name.
	patched, err := service.Patch(t.Context(), created.ID, company.PatchInput{
		Name:        company.Optional[string]{Set: true, Value: new("ACME")},
		Description: company.Optional[string]{Set: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := created
	want.Name, want.Description, want.UpdatedAt = "ACME", nil, patched.UpdatedAt
	saved, err := service.Get(t.Context(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(patched, want) || !reflect.DeepEqual(saved, want) {
		t.Errorf("patched %+v and saved %+v, want %+v", patched, saved, want)
	}

	_, err = service.Patch(t.Context(), created.ID, company.PatchInput{
		Name: company.Optional[string]{Set: true, Value: new("TAKEN")},
	})
	if !errors.Is(err, company.ErrNameTaken) {
		t.Errorf("error = %v, want ErrNameTaken", err)
	}
}

// Without the row lock, one patch could undo the change of the other.
func TestSimultaneousPatchesKeepBothChanges(t *testing.T) {
	service := company.NewService(newTestDB(t))
	created, err := service.Create(t.Context(), newInput("Acme"))
	if err != nil {
		t.Fatal(err)
	}

	for i := range int32(20) {
		text := fmt.Sprint("Text ", i)
		patches := []company.PatchInput{
			{Employees: company.Optional[int32]{Set: true, Value: &i}},
			{Description: company.Optional[string]{Set: true, Value: &text}},
		}
		results := make(chan error, len(patches))
		for _, patch := range patches {
			go func() {
				_, err := service.Patch(t.Context(), created.ID, patch)
				results <- err
			}()
		}
		for range patches {
			if err := <-results; err != nil {
				t.Fatal(err)
			}
		}

		got, err := service.Get(t.Context(), created.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Employees != i || *got.Description != text {
			t.Fatalf("round %d lost a change: %d employees and description %q", i, got.Employees, *got.Description)
		}
	}
}

func TestDeleteRemovesOnlyThatCompany(t *testing.T) {
	db := newTestDB(t)
	service := company.NewService(db)
	deleted, err := service.Create(t.Context(), newInput("Acme"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Create(t.Context(), newInput("Other")); err != nil {
		t.Fatal(err)
	}

	if err := service.Delete(t.Context(), deleted.ID); err != nil {
		t.Fatal(err)
	}
	if left := countCompanies(t, db); left != 1 {
		t.Errorf("%d companies are left, want 1", left)
	}
	if err := service.Delete(t.Context(), deleted.ID); !errors.Is(err, company.ErrNotFound) {
		t.Errorf("error for the second delete = %v, want ErrNotFound", err)
	}
	// The name is free again.
	if _, err := service.Create(t.Context(), newInput("Acme")); err != nil {
		t.Error(err)
	}
}
