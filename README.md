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

Captured from a build of the current Android app (the realistic table art, after the v0.1.0 release) on the same
emulator profile as before (`catan-island` AVD: Pixel 7 profile, API 35, landscape 2400 × 1080), against `make dev` with
bots in the other seats. The emulator ran with 4 GB of memory, so the app picks its high graphics tier
(`android-v2-standard-tier.jpg` used 1.5 GB to show the standard one). The dice shot is a frame from a screen recording,
since a screenshot is too slow to catch the throw. Shorter turn clocks and bot delays for staging were set through the
server's `CATAN_*` variables; the app is unmodified.

<p>
  <img src="docs/screenshots/android-v2-dice-roll.jpg" width="370" alt="A turn on the island: two ivory dice mid-throw beside the textured hex board, the seat rail on the left and your hand of photo cards with Road, Settlement, City and Dev card in the dock">
  <img src="docs/screenshots/android-v2-home.jpg" width="370" alt="Home: the CatIsland title over a sunlit sea, Welcome mira with games, wins and losses, a small island of textured hexes, and Create room, Join room, Profile and Art credits on a wooden panel">
</p>
<p>
  <img src="docs/screenshots/android-v2-setup.jpg" width="370" alt="Setup pass 1 of 2: every legal corner glows around the island, harbours on wooden jetties, the robber on the desert, and a 0:29 countdown to pick a corner for a settlement">
  <img src="docs/screenshots/android-v2-trade.jpg" width="370" alt="The offer-to-all sheet on parchment: give 2 lumber, get 1 grain, with gold plus and minus buttons per resource and Send offer at the top">
</p>
<p>
  <img src="docs/screenshots/android-v2-results.jpg" width="370" alt="Game over: a gold medal and Bot 3 wins, with every seat ranked by victory points, its settlements, cities, awards and the cards left in hand">
  <img src="docs/screenshots/landing-desktop.png" width="370" alt="The landing page served by the Go server: the home and dice screenshots beside the download button, the release line, the gallery and the art credits">
</p>

More in [docs/screenshots/](docs/screenshots/). The table art is CC0 / public-domain photos and textures plus two
CC BY photos (the grain and ore cards) and the Cinzel font (OFL): authors and licences in
[research/assets/05-art/CREDITS.md](research/assets/05-art/CREDITS.md), in the app under Art credits, and on the
landing page. The sound effects are our own, synthesised from sine tones and noise by a script in the repo
([research/assets/06-sound/CREDITS.md](research/assets/06-sound/CREDITS.md)); *Settings* on the home screen turns
them off.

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
| `docs/` | [Architecture](docs/ARCHITECTURE.md) · [Game rules](docs/GAME-RULES.md) · [Security](docs/SECURITY.md) · [Deployment](docs/DEPLOYMENT.md) · [Workpackages](docs/WORKPACKAGES.md) · [Glossary](docs/GLOSSARY.md) |
| `research/` | Official-rules study and competitor reports behind the rules and server rules ([index](research/README.md)) |
| `AGENTS.md`, `.agents/` | Conventions for coding agents: commands, rules, checklists, skills |

Contributing: [CONTRIBUTING.md](CONTRIBUTING.md).
