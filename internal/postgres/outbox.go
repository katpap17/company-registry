package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/katpap17/company-registry/internal/company"
)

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
