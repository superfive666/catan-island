# E2E targets; owned by the integration-and-e2e workpackage.
# The suite bootstraps its own server (builds ../backend, runs it with dev login on a free port), so `test`/`check`
# run for real with no setup. Env knobs (see main_test.go): CATAN_E2E_DB_DSN (PostgreSQL instead of SQLite),
# CATAN_E2E_URL (test an already running server instead).
GO ?= go
TEST_FLAGS ?= -count=1 -timeout 10m

.PHONY: fmt lint test check run compose-sqlite compose-postgres compose

fmt:
	gofmt -w .

lint:
	@test -z "$$(gofmt -l .)" || { echo "gofmt needed:"; gofmt -l .; exit 1; }
	$(GO) vet ./...
	@bash -n scripts/compose-e2e.sh

test:
	$(GO) test $(TEST_FLAGS) ./...

check: lint test

# Verbose run (used by the root check-strict target).
run:
	$(GO) test $(TEST_FLAGS) -v ./...

# Full suite against the docker compose deployment variants (needs Docker).
compose-sqlite:
	scripts/compose-e2e.sh sqlite

compose-postgres:
	scripts/compose-e2e.sh postgres

compose: compose-sqlite compose-postgres
