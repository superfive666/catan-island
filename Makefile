# Top-level gate. Each component owns its own Makefile (fmt/lint/test/build/check); this file only delegates.
# Owned by the lead/orchestrator — workpackages must not edit it (docs/WORKPACKAGES.md).

COMPONENTS := backend web admin android e2e
GO_MODULES := backend contracts e2e
# Pinned so every machine and CI scan with the same analyzer; `go run` builds it once into the Go build cache.
# Override with an installed binary (GOVULNCHECK=govulncheck) or a vuln DB mirror (GOVULNDB=file:///abs/path).
GOVULNCHECK ?= go run golang.org/x/vuln/cmd/govulncheck@v1.11.0
GOVULNDB ?=

.PHONY: help setup fmt lint test build check check-strict check-vuln contracts-check contracts-sync apk dist dev clean \
	$(addsuffix -check,$(COMPONENTS))

help: ## List targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-16s %s\n", $$1, $$2}'

setup: ## Install deps (Go modules, pnpm). Android: scripts/setup-android.sh
	@for m in $(GO_MODULES); do (cd $$m && go mod download) || exit 1; done
	$(MAKE) -C web setup
	$(MAKE) -C admin setup

fmt: ## Format all components
	@for c in $(COMPONENTS); do $(MAKE) -C $$c fmt || exit 1; done
	cd contracts && gofmt -w .

lint: ## Lint all components
	@for c in $(COMPONENTS); do $(MAKE) -C $$c lint || exit 1; done

test: ## Unit tests for all components
	@for c in $(COMPONENTS); do $(MAKE) -C $$c test || exit 1; done

build: ## Build server, landing page, admin SPA and debug APK
	$(MAKE) -C backend build
	$(MAKE) -C web build
	$(MAKE) -C admin build
	$(MAKE) -C android build

contracts-check: ## Validate openapi.yaml, examples, island.json (+ generator and backend copy in sync)
	@test -z "$$(gofmt -l contracts)" || { echo "gofmt needed in contracts/"; exit 1; }
	cd contracts && go vet ./... && go test -count=1 ./...

contracts-sync: ## Copy contracts/island.json into the backend embed dir
	cp contracts/island.json backend/internal/game/data/island.json

backend-check:
	$(MAKE) -C backend check
web-check:
	$(MAKE) -C web check
admin-check:
	$(MAKE) -C admin check
android-check:
	$(MAKE) -C android check
e2e-check:
	$(MAKE) -C e2e check

check: contracts-check backend-check web-check admin-check android-check e2e-check ## THE gate (Android skips if no SDK)
	@echo "GATE GREEN"

check-strict: ## Gate with Android required, a verbose e2e run and check-vuln
	$(MAKE) check STRICT=1
	$(MAKE) -C e2e run
	$(MAKE) check-vuln

# Not part of `check`: it needs the network (vuln.go.dev) and its verdict changes whenever advisories are published,
# so `check` stays offline-capable and reproducible.
check-vuln: ## govulncheck every Go module (network, or GOVULNDB mirror)
	@for m in $(GO_MODULES); do \
		echo "govulncheck $$m"; \
		(cd $$m && $(GOVULNCHECK) $(if $(GOVULNDB),-db $(GOVULNDB)) ./...) || exit 1; \
	done

apk: ## Release APK -> dist/apk/catan-island.apk (+ .json)
	$(MAKE) -C android apk STRICT=1

dist: ## All deployable artifacts into dist/
	$(MAKE) -C backend build
	$(MAKE) -C web build
	$(MAKE) -C admin build
	$(MAKE) -C android apk

# The admin (Harbourmaster) listener on 127.0.0.1:8081 with a plaintext password is legal only because CATAN_ENV is
# development; the server refuses CATAN_ADMIN_PASSWORD in production (docs/ADMIN-DESIGN.md §4.5).
dev: ## Run the server locally with dev login + admin on 127.0.0.1:8081 (never in production)
	$(MAKE) -C backend build
	$(MAKE) -C web build
	$(MAKE) -C admin build
	CATAN_ENV=development CATAN_AUTH_DEV_LOGIN=true CATAN_DB_PATH=./data/dev.db \
	CATAN_WEB_DIR=./dist/web CATAN_APK_PATH=./dist/apk/catan-island.apk \
	CATAN_ADMIN_ADDR=127.0.0.1:8081 CATAN_ADMIN_PASSWORD=harbourmaster-dev CATAN_ADMIN_WEB_DIR=./dist/admin \
	./dist/catan-server

clean: ## Remove build outputs
	rm -rf dist/catan-server dist/web web/dist dist/admin admin/dist
