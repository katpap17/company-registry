//go:build integration

package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"

	"github.com/katpap17/company-registry/internal/company"
)

// Postgres and Kafka in docker-compose.test.yml.
const (
	testDatabaseURL = "postgres://companies:companies@127.0.0.1:5434/companies"
	testBroker      = "127.0.0.1:9095"
)

// prepareDatabase creates the tables and empties them.
func prepareDatabase(t *testing.T) {
	t.Helper()
	conn, err := sql.Open("pgx", testDatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	migrations, err := goose.NewProvider(goose.DialectPostgres, conn, os.DirFS("../../migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrations.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(t.Context(), "TRUNCATE companies, outbox"); err != nil {
		t.Fatal(err)
	}
}

// newTestTopic creates a topic and returns its name and a client that reads it.
func newTestTopic(t *testing.T) (string, *kgo.Client) {
	t.Helper()
	name := "test-" + uuid.New().String()
	client, err := kgo.NewClient(kgo.SeedBrokers(testBroker), kgo.ConsumeTopics(name),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()), kgo.MetadataMinAge(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)

	topic := kmsg.NewCreateTopicsRequestTopic()
	topic.Topic = name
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
	return name, client
}

// TestFromTheAPIToKafka runs the whole service with the settings in config.yaml.
// It changes a company through the API and reads the events from Kafka.
func TestFromTheAPIToKafka(t *testing.T) {
	prepareDatabase(t)
	topic, consumer := newTestTopic(t)
	jwtCfg, key := newJWTConfig(t)
	t.Setenv("DATABASE_URL", testDatabaseURL)
	t.Setenv("KAFKA_BROKERS", testBroker)
	t.Setenv("KAFKA_TOPIC", topic)
	t.Setenv("JWT_PUBLIC_KEY_FILE", jwtCfg.PublicKeyFile)
	t.Setenv("JWT_ISSUER", jwtCfg.Issuer)
	t.Setenv("JWT_AUDIENCE", jwtCfg.Audience)
	cfg, err := loadConfig("../../config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	url, stop := startService(t, cfg)
	defer func() {
		if err := stop(); err != nil {
			t.Error(err)
		}
	}()

	token, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.RegisteredClaims{
		Issuer:    jwtCfg.Issuer,
		Audience:  jwt.ClaimStrings{jwtCfg.Audience},
		Subject:   "test-user",
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
	}).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	send := func(method, path, contentType, body string, wantStatus int) []byte {
		t.Helper()
		request, err := http.NewRequestWithContext(t.Context(), method, url+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+token)
		request.Header.Set("Content-Type", contentType)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		answer, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != wantStatus {
			t.Fatalf("%s returned %d, want %d: %s", method, response.StatusCode, wantStatus, answer)
		}
		return answer
	}

	// Create, patch and delete one company
	var created company.Company
	answer := send("POST", "/v1/companies", "application/json",
		`{"name":"Acme","employees":25,"registered":true,"type":"NonProfit"}`, http.StatusCreated)
	if err := json.Unmarshal(answer, &created); err != nil {
		t.Fatal(err)
	}
	path := "/v1/companies/" + created.ID.String()
	send("PATCH", path, "application/merge-patch+json", `{"employees":50}`, http.StatusOK)
	send("DELETE", path, "", "", http.StatusNoContent)

	// Read the events
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	var events []company.Event
	for len(events) < 3 {
		fetches := consumer.PollFetches(ctx)
		if err := fetches.Err(); err != nil {
			t.Fatalf("read %d of 3 events: %v", len(events), err)
		}
		for _, record := range fetches.Records() {
			var e company.Event
			if err := json.Unmarshal(record.Value, &e); err != nil {
				t.Fatal(err)
			}
			events = append(events, e)
		}
	}

	// They must be in the order of the changes
	for i, want := range []string{company.CompanyCreated, company.CompanyUpdated, company.CompanyDeleted} {
		if events[i].Type != want || events[i].CompanyID != created.ID {
			t.Errorf("event %d = %+v, want %s for company %s", i, events[i], want, created.ID)
		}
	}
	if c := events[1].Company; c == nil || c.Name != "Acme" || c.Employees != 50 {
		t.Errorf("company in the update event = %+v, want Acme with 50 employees", c)
	}
}
