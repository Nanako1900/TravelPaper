.PHONY: init-env tools run db-up migrate migrate-down seed vet lint vuln test test-integration openapi-lint

export PATH := $(CURDIR)/bin:$(PATH)

init-env:
	./scripts/init-env.sh

tools:
	GOBIN="$(CURDIR)/bin" go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
	GOBIN="$(CURDIR)/bin" go install golang.org/x/vuln/cmd/govulncheck@v1.11.0

run:
	go run ./cmd/travelpaper

db-up:
	docker compose up -d --wait db

migrate:
	go run ./cmd/travelpaper migrate up

migrate-down:
	go run ./cmd/travelpaper migrate down

seed:
	go run ./cmd/travelpaper seed

vet:
	go vet -tags=integration ./...

lint:
	golangci-lint run --build-tags=integration ./...

vuln:
	govulncheck ./...

test:
	go test -race -count=1 ./...

test-integration:
	@test -n "$$TEST_DATABASE_URL" || (echo 'TEST_DATABASE_URL is required' >&2 && exit 1)
	go test -tags=integration -race -count=1 -timeout=15m ./...

openapi-lint:
	./scripts/lint-openapi.sh
