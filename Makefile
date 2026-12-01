GOOSE ?= go run github.com/pressly/goose/v3/cmd/goose@v3.26.0
SQLC ?= go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0
VITE_HOST ?= localhost
.DEFAULT_GOAL := build

.PHONY: dev build migrate test generate seed release loadtest

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT ?= $(shell git rev-parse HEAD 2>/dev/null || echo unknown)

release:
	npm ci --prefix web --prefer-offline
	npm run build --prefix web
	mkdir -p dist
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags frontend -trimpath -ldflags "-s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT)" -o dist/quiz ./cmd/server

loadtest:
	go run ./tools -url "$${LOAD_URL:-http://127.0.0.1:8080}" -code "$${LOAD_CODE}" -students "$${LOAD_STUDENTS:-100}" -duration "$${LOAD_DURATION:-5m}" -crunch="$${LOAD_CRUNCH:-false}"

seed:
	go run ./cmd/seed

dev:
	npm ci --prefix web
	@set -eu; \
	  mkdir -p bin; \
	  CGO_ENABLED=0 go build -o bin/quickquiz-dev ./cmd/server; \
	  export ADDR="$${ADDR:-127.0.0.1:8080}" COOKIE_SECURE="$${COOKIE_SECURE:-false}"; \
	  ./bin/quickquiz-dev & server=$$!; \
	  trap 'kill "$$server" 2>/dev/null || true; wait "$$server" 2>/dev/null || true' EXIT; \
	  trap 'exit 130' INT TERM; \
	  npm run dev --prefix web -- --host "$(VITE_HOST)"

build:
	npm ci --prefix web
	npm run build --prefix web
	mkdir -p bin
	CGO_ENABLED=0 go build -tags frontend -trimpath -o bin/quickquiz ./cmd/server

migrate:
	@test -n "$$DATABASE_URL" || (echo 'DATABASE_URL is required' >&2; exit 1)
	go run ./cmd/server migrate up

test:
	go test ./...

generate:
	$(SQLC) generate
