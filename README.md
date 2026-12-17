# CatIsland

An island-trading board game for 3–4 players with AI bots: settle the coast of a hex island, collect resources
when the dice hit your numbers, trade with the table, and build your way to 10 points. A Go game server, a
**landscape-only** Android app, and a landing page that hands out the APK. Personal project; the rules are the
base game adapted for phones, online play and bots ([docs/GAME-RULES.md](docs/GAME-RULES.md)), and every
player-facing name, art and copy is our own.

- **Sign in** with a Google account (config-driven OIDC; dev-login mode for local testing and e2e).
- **Rooms**: create one room at a time, share its 6-digit number, optionally lock it with a 6-digit password.
- **Play**: a freshly shuffled island every game; a snake-draft setup; trades offered to the whole table with
  public answers and counter-offers; bots fill every empty seat and take over anyone who leaves.
- **Fair clocks**: every turn has a hard cap, bots can never stall a game, and a reconnecting phone redraws the whole
  table from one push (docs/ARCHITECTURE.md §6).

Status: **scaffold.** Every component builds and passes its gate; the rules engine, bots, accounts, rooms and the
game screens are the next phase (docs/WORKPACKAGES.md).

## Quickstart

```sh
make setup          # Go modules + pnpm deps
make check          # the gate (Android is skipped until the SDK is installed)
make dev            # server with dev login at http://localhost:8080 (landing page at /)
```

Android: `scripts/setup-android.sh` once (JDK 17 + SDK 35 + Gradle wrapper; `--with-emulator` adds an AVD), then
`make apk` → `dist/apk/catan-island.apk` (+ `.json` metadata the landing page shows). The default APK talks to
`http://10.0.2.2:8080` (an emulator on this machine); for a real server use `make apk SERVER_URL=https://…`.
`make check-strict` is the full gate: Android required, plus `govulncheck`. Deployment (binary, Docker Compose,
Kubernetes) and Google Cloud setup: [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md).

## Repo map

| Path | What |
|---|---|
| `backend/` | Go server: pure rules engine, bots, REST + WebSocket, SQLite or PostgreSQL |
| `android/` | Kotlin + Jetpack Compose client, landscape-only |
| `web/` | Landing page (Vite + TypeScript) with the APK download |
| `contracts/` | `openapi.yaml` (REST + WS), `island.json` (generated topology + rule constants), examples, contract tests |
| `e2e/` | Black-box tests; boot their own server, or target one via `CATAN_E2E_URL` |
| `deploy/` | Dockerfile, Compose, Kustomize manifests |
| `docs/` | [Architecture](docs/ARCHITECTURE.md) · [Game rules](docs/GAME-RULES.md) · [Security](docs/SECURITY.md) · [Deployment](docs/DEPLOYMENT.md) · [Workpackages](docs/WORKPACKAGES.md) |
| `research/` | Official-rules study and competitor reports behind the rules and server rules ([index](research/README.md)) |
| `AGENTS.md`, `.agents/` | Conventions for coding agents: commands, rules, checklists, skills |

Contributing: [CONTRIBUTING.md](CONTRIBUTING.md).
