TEST_COMPOSE = docker compose -p companies-test -f docker-compose.test.yml

.PHONY: dev-keys up down token events fmt lint vuln test test-integration test-clean

# Keeps existing keys, so tokens made with them stay valid.
dev-keys:
	@if [ -e keys/private.pem ]; then echo "keys/ already has a key pair"; exit 0; fi; \
	mkdir -p keys && \
	(umask 077 && openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out keys/private.pem) && \
	openssl pkey -in keys/private.pem -pubout -out keys/public.pem && \
	chmod 644 keys/public.pem && \
	echo "Created keys/private.pem and keys/public.pem"

up:
	docker compose up -d --build

down:
	docker compose down

token:
	@go run ./cmd/token -key keys/private.pem -issuer companies-dev -audience companies-api -user local-user

events:
	docker compose exec kafka /opt/kafka/bin/kafka-console-consumer.sh \
		--bootstrap-server localhost:9092 --topic companies.events.v1

fmt:
	gofmt -w .

lint:
	@files=$$(gofmt -l .); if [ -n "$$files" ]; then echo "Run make fmt. Not formatted:"; echo "$$files"; exit 1; fi
	go vet ./...

# Includes the tests, because they use goose, which also runs the migrations.
vuln:
	go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 -test -tags=integration ./...

test:
	go test ./...

test-integration:
	@$(TEST_COMPOSE) up -d --wait && go test -tags=integration -count=1 -p 1 ./...; \
	status=$$?; \
	$(TEST_COMPOSE) down -v; \
	exit $$status

test-clean:
	$(TEST_COMPOSE) down -v
