//go:build integration

package kafka

import (
	"context"
	"fmt"
	"os/exec"
	"testing"
	"time"
	"uuid"

	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"

	"github.com/katpap17/company-registry/internal/outbox"
)

// testBroker is Kafka in docker-compose.test.yml.
const testBroker = "127.0.0.1:9095"

const testSendTimeout = 2 * time.Second

// newTestTopic creates a topic for one test, so tests never share events.
func newTestTopic(t *testing.T) string {
	t.Helper()
	client, err := kgo.NewClient(kgo.SeedBrokers(testBroker))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	topic := kmsg.NewCreateTopicsRequestTopic()
	topic.Topic = "test-" + uuid.New().String()
	topic.NumPartitions = 3
	topic.ReplicationFactor = 1
	request := kmsg.NewPtrCreateTopicsRequest()
	request.Topics = append(request.Topics, topic)
	response, err := request.RequestWith(t.Context(), client)
	if err != nil {
		t.Fatal(err)
	}
	if err := kerr.ErrorForCode(response.Topics[0].ErrorCode); err != nil {
		t.Fatal(err)
	}
	return topic.Topic
}

func newTestPublisher(t *testing.T, topic string) *Publisher {
	t.Helper()
	publisher, err := NewPublisher(Config{
		Brokers:     []string{testBroker},
		Topic:       topic,
		SendTimeout: testSendTimeout,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(publisher.Close)
	return publisher
}

func TestPublishKeepsTheOrderOfOneCompany(t *testing.T) {
	topic := newTestTopic(t)
	publisher := newTestPublisher(t, topic)
	id := uuid.New()
	const events = 10
	for i := range events {
		if err := publisher.Publish(t.Context(), outbox.Message{CompanyID: id, Payload: fmt.Append(nil, i)}); err != nil {
			t.Fatal(err)
		}
	}

	consumer, err := kgo.NewClient(kgo.SeedBrokers(testBroker), kgo.ConsumeTopics(topic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()))
	if err != nil {
		t.Fatal(err)
	}
	defer consumer.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	var records []*kgo.Record
	for len(records) < events {
		fetches := consumer.PollFetches(ctx)
		if err := fetches.Err(); err != nil {
			t.Fatalf("read %d of %d events: %v", len(records), events, err)
		}
		records = append(records, fetches.Records()...)
	}

	for i, record := range records {
		if string(record.Key) != id.String() || string(record.Value) != fmt.Sprint(i) {
			t.Errorf("event %d has key %s and value %s", i, record.Key, record.Value)
		}
	}
}

func TestPublishStopsWhenKafkaDisappears(t *testing.T) {
	publisher := newTestPublisher(t, newTestTopic(t))
	message := outbox.Message{CompanyID: uuid.New(), Payload: []byte("{}")}
	if err := publisher.Publish(t.Context(), message); err != nil {
		t.Fatal(err)
	}

	// A paused Kafka keeps its connections open, but never answers.
	compose := func(command string) error {
		output, err := exec.Command("docker", "compose", "-p", "companies-test", command, "kafka").CombinedOutput()
		if err != nil {
			return fmt.Errorf("docker compose %s: %w: %s", command, err, output)
		}
		return nil
	}
	if err := compose("pause"); err != nil {
		t.Fatal(err)
	}
	paused := true
	t.Cleanup(func() {
		if paused {
			_ = compose("unpause")
		}
	})

	result := make(chan error, 1)
	start := time.Now()
	go func() { result <- publisher.Publish(t.Context(), message) }()
	select {
	case err := <-result:
		if err == nil {
			t.Error("publish succeeded while Kafka was paused")
		}
		t.Logf("publish stopped after %v: %v", time.Since(start), err)
	case <-time.After(testSendTimeout + 3*time.Second):
		t.Fatal("publish ignored its time limit")
	}

	if err := compose("unpause"); err != nil {
		t.Fatal(err)
	}
	paused = false
	if err := publisher.Publish(t.Context(), message); err != nil {
		t.Errorf("publish does not work after Kafka came back: %v", err)
	}
}
