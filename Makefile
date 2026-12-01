GOOSE ?= go run github.com/pressly/goose/v3/cmd/goose@v3.26.0
SQLC ?= go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0
VITE_HOST ?= localhost

.PHONY: dev build migrate test generate seed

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
	$(GOOSE) -dir migrations postgres "$$DATABASE_URL" up

test:
	go test ./...

generate:
	$(SQLC) generate
