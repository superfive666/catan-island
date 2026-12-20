# Backend targets. Root Makefile delegates here; owned by the backend workpackage.
GO ?= go
BIN ?= ../dist/catan-server

.PHONY: fmt lint test test-pg pg-up pg-down build check run

fmt:
	gofmt -w .

lint:
	@test -z "$$(gofmt -l .)" || { echo "gofmt needed:"; gofmt -l .; exit 1; }
	$(GO) vet ./...
	golangci-lint run ./...

test:
	$(GO) test -race -count=1 ./...

# test-pg runs every database-backed suite (store, room, httpapi, auth, adminapi) against a real PostgreSQL 18
# (docker compose, ephemeral port; each test gets its own schema). Needs Docker; kept out of `check` so the default
# gate stays Docker-free.
PG_COMPOSE = docker compose -f compose.test.yml
PG_DSN = postgres://catan:catan-test@$$($(PG_COMPOSE) port postgres 5432)/catan_test?sslmode=disable

pg-up:
	$(PG_COMPOSE) up -d --wait postgres

pg-down:
	$(PG_COMPOSE) down -v

test-pg: pg-up
	CATAN_TEST_POSTGRES_DSN="$(PG_DSN)" CATAN_SOAK_GAMES=100 $(GO) test -race -count=1 -p 1 ./internal/store/... ./internal/room/... ./internal/httpapi/... \
		./internal/auth/... ./internal/adminapi/...; \
	status=$$?; $(PG_COMPOSE) down -v; exit $$status

build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags="-s -w" -o $(BIN) ./cmd/catan-server

check: lint test build

run:
	$(GO) run ./cmd/catan-server
