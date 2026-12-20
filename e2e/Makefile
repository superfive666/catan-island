# E2E targets; owned by the integration-and-e2e workpackage.
# The suite bootstraps its own server (builds ../backend, runs it with dev login and fast clocks on a free port), so
# `test`/`check` run for real with no setup. Env knobs (see main_test.go): CATAN_E2E_DB_DSN (PostgreSQL instead of
# SQLite), CATAN_E2E_URL (test an already running server instead), CATAN_E2E_FULL=1 (include the complete
# human + bot game, which `check` skips to keep the everyday gate fast).
GO ?= go
TEST_FLAGS ?= -count=1 -timeout 10m

.PHONY: fmt lint test check run run-full run-admin compose-sqlite compose-postgres compose

fmt:
	gofmt -w .

lint:
	@test -z "$$(gofmt -l .)" || { echo "gofmt needed:"; gofmt -l .; exit 1; }
	$(GO) vet ./...
	@bash -n scripts/compose-e2e.sh

test:
	$(GO) test $(TEST_FLAGS) ./...

check: lint test

# Verbose run of everything, the full game included (used by the root check-strict target).
run:
	CATAN_E2E_FULL=1 $(GO) test $(TEST_FLAGS) -v ./...

# Only the complete game: two scripted humans and two bots from room creation to game_over and records.
run-full:
	CATAN_E2E_FULL=1 $(GO) test $(TEST_FLAGS) -v -run 'TestFullGame' ./...

# Only the admin (Harbourmaster) cases of docs/ADMIN-DESIGN.md §12.5 (E-xx); the bootstrap enables the admin
# listener with a random development password. E-28 additionally needs CATAN_E2E_FULL=1 and the full game, so it
# only runs with `make run`.
run-admin:
	$(GO) test $(TEST_FLAGS) -v -run 'TestAdmin' ./...

# Full suite against the docker compose deployment variants (needs Docker).
compose-sqlite:
	scripts/compose-e2e.sh sqlite

compose-postgres:
	scripts/compose-e2e.sh postgres

compose: compose-sqlite compose-postgres
