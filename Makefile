TEST_COMPOSE = docker compose -p companies-test -f docker-compose.test.yml

.PHONY: up down fmt lint test test-integration test-clean

up:
	docker compose up -d --build

down:
	docker compose down

fmt:
	gofmt -w .

lint:
	@files=$$(gofmt -l .); if [ -n "$$files" ]; then echo "Run make fmt. Not formatted:"; echo "$$files"; exit 1; fi
	go vet ./...

test:
	go test ./...

test-integration:
	@$(TEST_COMPOSE) up -d --wait && go test -tags=integration -count=1 -p 1 ./...; \
	status=$$?; \
	$(TEST_COMPOSE) down -v; \
	exit $$status

test-clean:
	$(TEST_COMPOSE) down -v
