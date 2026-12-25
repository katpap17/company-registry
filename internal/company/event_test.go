package company

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"
	"uuid"
)

// The JSON is what other services read, so renaming a field must not change it.
func TestEventJSON(t *testing.T) {
	c := Company{
		ID:         uuid.MustParse("7b0c5c0e-8a0f-4c57-9a55-2f6f0f3d1a11"),
		Name:       "Acme",
		Employees:  25,
		Registered: true,
		Type:       SoleProprietorship,
		UpdatedAt:  time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC),
	}
	updated := newEvent(CompanyUpdated, c.ID, c.UpdatedAt, &c)
	deleted := newEvent(CompanyDeleted, c.ID, c.UpdatedAt, nil)
	updated.ID = uuid.MustParse("0d9f3c52-6a0e-4a3b-8f0a-5b1e2c7d9e10")
	deleted.ID = updated.ID

	tests := []struct {
		event Event
		want  string
	}{
		// The example from the design document.
		{updated, `{
			"event_id": "0d9f3c52-6a0e-4a3b-8f0a-5b1e2c7d9e10",
			"type": "CompanyUpdated",
			"company_id": "7b0c5c0e-8a0f-4c57-9a55-2f6f0f3d1a11",
			"occurred_at": "2026-12-24T10:00:00Z",
			"company": {
				"name": "Acme",
				"description": null,
				"employees": 25,
				"registered": true,
				"type": "Sole Proprietorship"
			}
		}`},
		{deleted, `{
			"event_id": "0d9f3c52-6a0e-4a3b-8f0a-5b1e2c7d9e10",
			"type": "CompanyDeleted",
			"company_id": "7b0c5c0e-8a0f-4c57-9a55-2f6f0f3d1a11",
			"occurred_at": "2026-12-24T10:00:00Z"
		}`},
	}
	for _, tt := range tests {
		var want bytes.Buffer
		if err := json.Compact(&want, []byte(tt.want)); err != nil {
			t.Fatal(err)
		}
		got, err := json.Marshal(tt.event)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want.String() {
			t.Errorf("JSON = %s\nwant   %s", got, want.String())
		}
	}
}
