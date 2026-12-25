// Package outbox sends the saved events.
package outbox

import "uuid"

// Message is an event that is ready to be sent.
type Message struct {
	CompanyID uuid.UUID
	Payload   []byte
}
