# Web landing targets. Root Makefile delegates here; owned by the web-landing workpackage.
PNPM ?= pnpm
OUT ?= ../dist/web

.PHONY: setup fmt lint test build check

node_modules: package.json pnpm-lock.yaml
	$(PNPM) install --frozen-lockfile
	@touch node_modules

setup: node_modules

fmt: node_modules
	$(PNPM) run fmt

lint: node_modules
	$(PNPM) run lint

test: node_modules
	$(PNPM) run test

build: node_modules
	$(PNPM) run build
	rm -rf $(OUT) && mkdir -p $(OUT) && cp -R dist/. $(OUT)/

check: lint test build
