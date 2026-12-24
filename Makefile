.PHONY: fmt lint test

fmt:
	gofmt -w .

lint:
	@files=$$(gofmt -l .); if [ -n "$$files" ]; then echo "Run make fmt. Not formatted:"; echo "$$files"; exit 1; fi
	go vet ./...

test:
	go test ./...
