SHELL := /bin/sh
GO := go
GOCACHE ?= $(shell go env GOCACHE)
GOMODCACHE ?= $(shell go env GOMODCACHE)
GO_ENV := GOCACHE=$(GOCACHE) GOMODCACHE=$(GOMODCACHE)
DATABASE_URL ?= postgres://travelpaper@localhost:5432/travelpaper?sslmode=disable

.PHONY: run vet lint test test-integration openapi-lint db-up db-down migrate migrate-down fmt-check

run:
	$(GO_ENV) $(GO) run ./cmd/travelpaper

vet:
	$(GO_ENV) $(GO) vet ./...

fmt-check:
	@test -z "$$(gofmt -l .)" || (echo 'gofmt required for:'; gofmt -l .; exit 1)

lint: fmt-check vet

test:
	$(GO_ENV) $(GO) test -race ./...

test-integration:
	DATABASE_URL='$(DATABASE_URL)' $(GO_ENV) $(GO) run ./cmd/migrate up
	DATABASE_URL='$(DATABASE_URL)' $(GO_ENV) $(GO) test -tags=integration ./...

openapi-lint:
	npx --yes @redocly/cli@1.25.14 lint ../docs/contract/openapi.yaml

db-up:
	docker compose up -d postgres

db-down:
	docker compose down

migrate:
	DATABASE_URL='$(DATABASE_URL)' $(GO_ENV) $(GO) run ./cmd/migrate up

migrate-down:
	DATABASE_URL='$(DATABASE_URL)' $(GO_ENV) $(GO) run ./cmd/migrate down 1
