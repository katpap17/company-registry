package company

import (
	"time"
	"uuid"
)

const (
	CompanyCreated = "CompanyCreated"
	CompanyUpdated = "CompanyUpdated"
	CompanyDeleted = "CompanyDeleted"
)

// Event tells other services what happened to a company.
type Event struct {
	ID         uuid.UUID     `json:"event_id"`
	Type       string        `json:"type"`
	CompanyID  uuid.UUID     `json:"company_id"`
	OccurredAt time.Time     `json:"occurred_at"`
	Company    *EventCompany `json:"company,omitempty"` // nil after a delete
}

// EventCompany is the company as it is after the change.
type EventCompany struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Employees   int32   `json:"employees"`
	Registered  bool    `json:"registered"`
	Type        Type    `json:"type"`
}

// newEvent returns the event for a change. After a delete, c is nil.
func newEvent(eventType string, companyID uuid.UUID, occurredAt time.Time, c *Company) Event {
	e := Event{
		ID:         uuid.NewV4(),
		Type:       eventType,
		CompanyID:  companyID,
		OccurredAt: occurredAt.UTC().Truncate(time.Microsecond),
	}
	if c != nil {
		e.Company = &EventCompany{
			Name:        c.Name,
			Description: c.Description,
			Employees:   c.Employees,
			Registered:  c.Registered,
			Type:        c.Type,
		}
	}
	return e
}
