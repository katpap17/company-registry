// Package kafka sends events to Kafka.
package kafka

import (
	"context"
	"fmt"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/katpap17/company-registry/internal/outbox"
)

// Config holds what the publisher needs.
type Config struct {
	Brokers     []string
	Topic       string
	SendTimeout time.Duration
}

// Publisher sends events to one topic.
type Publisher struct {
	client      *kgo.Client
	sendTimeout time.Duration
}

// NewPublisher connects only when the first event is sent. It therefore
// succeeds even when Kafka is down.
func NewPublisher(cfg Config) (*Publisher, error) {
	client, err := kgo.NewClient(
		kgo.SeedBrokers(cfg.Brokers...),
		kgo.DefaultProduceTopic(cfg.Topic),
		// Send every event immediately, without waiting for more.
		kgo.ProducerLinger(0),
		// While a partition has no leader, ask Kafka again after 1 second instead
		// of 5. The client may notice the time limit of a send only then.
		kgo.MetadataMinAge(time.Second),
		// Without this, a send that Kafka never answers ignores its time limit.
		// In return, an event that is sent again can arrive twice.
		kgo.AllowIdempotentProduceCancellation(),
	)
	if err != nil {
		return nil, fmt.Errorf("create the Kafka client: %w", err)
	}
	return &Publisher{client: client, sendTimeout: cfg.SendTimeout}, nil
}

// Publish sends one event and waits until Kafka has confirmed it. Events with
// the same company ID arrive in the order they were sent.
func (p *Publisher) Publish(ctx context.Context, m outbox.Message) error {
	ctx, cancel := context.WithTimeout(ctx, p.sendTimeout)
	defer cancel()

	record := &kgo.Record{Key: []byte(m.CompanyID.String()), Value: m.Payload}
	if err := p.client.ProduceSync(ctx, record).FirstErr(); err != nil {
		return fmt.Errorf("send event %s to Kafka: %w", m.EventID, err)
	}
	return nil
}

// Close closes the connections to Kafka.
func (p *Publisher) Close() {
	p.client.Close()
}
