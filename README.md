# CatIsland

An online island-trading board game for 3–4 players, played on a phone held sideways: settle the coast of a hex
island, collect resources when the dice hit your numbers, trade with the table, and build your way to 10 points.
Play happens in rooms you share by a 6-digit number, and bots take every empty seat (and anyone who leaves), so a
game never waits for a fourth player. A Go game server, a **landscape-only** Android app, and a landing page that
hands out the APK. Personal project; the rules are the base game adapted for phones, online play and bots
([docs/GAME-RULES.md](docs/GAME-RULES.md)), and every player-facing name, art and copy is our own.

**v0.1.0**: the first release. Server, contract 1.0.1, the whole Android table and the black-box e2e suite (a full
human + bot game, crash recovery) are done; what v0.1.0 does not include is listed in
[docs/WORKPACKAGES.md](docs/WORKPACKAGES.md#v010-release-status).

- **Sign in** with a Google account (config-driven OIDC; dev-login mode for local testing and e2e).
- **Rooms**: create one room at a time, share its 6-digit number, optionally lock it with a 6-digit password; the
  host adds or removes bots and starts when ready.
- **A new island every game**: terrain, numbers and harbours shuffled under fairness constraints; a snake-draft
  setup with legal corners highlighted.
- **The full base game**: production, the seven with discards and the robber, roads, settlements, cities,
  development cards (knight, road builder, monopoly, invention, victory points), longest route and largest army,
  bank and harbour trades.
- **Trades with the table**: offer to everyone, see every answer, counter-offers, then pick who you trade with.
- **Bots** fill empty seats, take over anyone who leaves, and can never stall a game.
- **Fair clocks**: every turn has a hard cap; a reconnecting phone redraws the whole table from one push
  (docs/ARCHITECTURE.md §6).
- **Profile**: nickname and win/loss record.

## Screenshots

Captured from the v0.1.0 release APK on an Android emulator (`catan-island` AVD: Pixel 7 profile, API 35,
landscape 2400 × 1080), against `make dev` with bots in the other seats. The longer turn clocks for staging the
shots were set through the server's `CATAN_*_TIMEOUT` variables; the app is unmodified.

<p>
  <img src="docs/screenshots/android-home.png" width="370" alt="Home after a developer sign-in: welcome line, the games, wins and losses record, and Create room, Join room and Profile in the right-hand dock">
  <img src="docs/screenshots/android-lobby.png" width="370" alt="Room 767368 lobby with four seats: mira (host, you), theo, Bot 2 with a remove cross and an open seat; Start game, Add bot, Share room number in the dock">
</p>
<p>
  <img src="docs/screenshots/android-setup.png" width="370" alt="Setup pass 1 of 2: the hex island with numbered tokens and harbours, legal corners glowing, the picked corner in gold, Place settlement enabled and a 0:19 countdown">
  <img src="docs/screenshots/android-board-midgame.png" width="370" alt="Round 6: roads and settlements in four owner colours, the robber on a dimmed grain 6, the seat rail with VP, hand and road counts, and the last roll of 8">
</p>
<p>
  <img src="docs/screenshots/android-trade-offer.png" width="370" alt="The offer sheet over the island: give 2 ore, get 1 brick and 1 wool, with plus and minus steppers per resource and Send offer pinned below">
  <img src="docs/screenshots/android-trade.png" width="370" alt="The offer is out: the dock lists Bot 2 and Bot 3 declining and Bot 1 waiting with Cancel offer, while a banner on the island shows the terms and the tally">
</p>
<p>
  <img src="docs/screenshots/android-results.png" width="370" alt="Game over: the winner first, then every seat by victory points with settlements, cities, awards, victory point cards and hand, and a Home button">
  <img src="docs/screenshots/landing-desktop.png" width="370" alt="The landing page served by the Go server: the download button with version and size, the SHA-256 fingerprint and the screenshot gallery">
</p>

More in [docs/screenshots/](docs/screenshots/).

## Quickstart

```sh
make setup          # Go modules + pnpm deps
make check          # the gate (Android is skipped until the SDK is installed)
make dev            # server with dev login at http://localhost:8080 (landing page at /)
make apk            # release APK -> dist/apk/catan-island.apk (+ .json the server and landing page read)
```

Android: `scripts/setup-android.sh` once (JDK 17 + SDK 35 + Gradle wrapper; `--with-emulator` adds the
`catan-island` AVD). `make apk` signs with the release key when the `CATAN_KEYSTORE_*` variables are set
([android/README.md](android/README.md#release-signing-and-installing)), otherwise with the debug key. The default
APK talks to `http://10.0.2.2:8080` (an emulator on this machine); for a real server use
`make apk SERVER_URL=https://…` (production: `https://catan-server.superfive.org`, docs/DEPLOYMENT.md §7).
`make dev` serves the APK at `/download/catan-island.apk` and its metadata at `/api/v1/app/latest`, which the
landing page's download button and version line use.

`make check-strict` is the full gate: Android required, the e2e suite verbose (including the full game), and
`govulncheck`. Deployment (binary, Docker Compose, Kubernetes) and Google Cloud setup:
[docs/DEPLOYMENT.md](docs/DEPLOYMENT.md).

## Repo map

| Path | What |
|---|---|
| `backend/` | Go server: pure rules engine, bots, REST + WebSocket, SQLite or PostgreSQL |
| `android/` | Kotlin + Jetpack Compose client, landscape-only |
| `web/` | Landing page (Vite + TypeScript) with the APK download and a screenshot gallery |
| `contracts/` | `openapi.yaml` (REST + WS), `island.json` (generated topology + rule constants), examples, contract tests |
| `e2e/` | Black-box tests; boot their own server, or target one via `CATAN_E2E_URL` |
| `deploy/` | Dockerfile, Compose, Kustomize manifests |
| `docs/` | [Architecture](docs/ARCHITECTURE.md) · [Game rules](docs/GAME-RULES.md) · [Security](docs/SECURITY.md) · [Deployment](docs/DEPLOYMENT.md) · [Workpackages](docs/WORKPACKAGES.md) |
| `research/` | Official-rules study and competitor reports behind the rules and server rules ([index](research/README.md)) |
| `AGENTS.md`, `.agents/` | Conventions for coding agents: commands, rules, checklists, skills |

Contributing: [CONTRIBUTING.md](CONTRIBUTING.md).
