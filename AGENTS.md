# Agent guide

catan-island monorepo: Go server (`backend/`), Android app (`android/`), landing page (`web/`), shared contracts
(`contracts/`), e2e (`e2e/`), deploy manifests (`deploy/`). Read before coding:
`docs/ARCHITECTURE.md`, `docs/GAME-RULES.md`, `docs/SECURITY.md`, and your package in `docs/WORKPACKAGES.md`.
Research behind the rules and the server rules: `research/README.md`.

## Setup

| Need | Command |
|---|---|
| Go 1.26, Node 24 + pnpm 11, golangci-lint 2 | preinstalled; `make setup` fetches deps |
| JDK 17 + Android SDK 35 | `scripts/setup-android.sh` (idempotent, no sudo) |
| Docker / kubectl | only for deploy verification |

## Commands

```sh
make check            # THE gate: contracts + backend + web + android (skips without SDK) + e2e (self-booted server)
make check-strict     # check with Android required + a verbose e2e run + check-vuln
make check-vuln       # govulncheck (pinned v1.11.0) over backend, contracts, e2e; needs network or GOVULNDB
make -C <component> fmt|lint|test|build|check
make contracts-sync   # after regenerating contracts/island.json
make dev              # local server with dev login on :8080
make apk              # release APK -> dist/apk/
```

Run `make check` (or at least your component's `check` + `make contracts-check`) before every commit.

`check-vuln` is deliberately outside `check`: it queries vuln.go.dev and its verdict changes as advisories are
published, so `check` stays offline-capable and reproducible. It is part of `check-strict` and runs in CI as its own
job.

## Rules

- Stay inside the paths your workpackage owns (docs/WORKPACKAGES.md). Contracts are frozen except additive backend
  changes recorded in `contracts/CHANGELOG.md`.
- Follow `.agents/rules/`: coding standards, review checklist, security checklist.
- The game engine (`backend/internal/game`) and bot (`backend/internal/bot`) stay pure and deterministic.
- The Android client is **landscape-only**. Never add a portrait layout or unlock the orientation.
- Own naming only: the product is **CatIsland**. Never use the official game's name, art or copy in anything a
  player sees (research/README.md, IP note). Engine identifiers stay generic (`road`, `settlement`, `knight`).
- Never commit secrets, keystores, `.env`, `local.properties`, `.npmrc`, or other machine-local config. Never push.

## Commits

Conventional commits (`feat(backend): …`, `fix(android): …`, `docs: …`, `chore: …`, `test(e2e): …`), one logical
change per commit, imperative mood, ≤72-char subject, body says *why*. Use `--no-gpg-sign` in agent runs.
