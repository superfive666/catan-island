# CatIsland

An online island-trading board game for 3–4 players, played on a phone held sideways: settle the coast of a hex
island, collect resources when the dice hit your numbers, trade with the table, and build your way to 10 points.
Play happens in rooms you share by a 6-digit number, and bots take every empty seat (and anyone who leaves), so a
game never waits for a fourth player. A Go game server, a **landscape-only** Android app, and a landing page that
hands out the APK. Personal project; the rules are the base game adapted for phones, online play and bots
([docs/GAME-RULES.md](docs/GAME-RULES.md)), and every player-facing name, art and copy is our own.

**v0.2.0** (code 3): sound, Simplified Chinese, a host-picked turn clock, the harvest after every roll, and reworked
resource art, over contract 1.1.0. What it includes and leaves out, item by item:
[docs/WORKPACKAGES.md](docs/WORKPACKAGES.md#v020-release-status).

- **Sound effects** for the dice, each harvest, building, trades, knights, the robber and the end of a game, mixed
  quietly under the player's own music; *Settings* on the home screen turns them off.
- **English or 简体中文**: *Settings* switches the language at once (or follows the phone), mid-game included.
- **Turn timer**: before starting, the host picks Quick 30 s, Standard 60 s, Relaxed 90 s or Long 120 s per turn.
- **The harvest**: after every roll (yours, a bot's, a seven) a tally shows who collected what, the paying tiles
  light up and the seat rail shows "+n"; a tap skips it and it never blocks the table. Sounds and the show only
  play for live moves, never on a reconnect.
- **Resource art reworked** so brick, lumber, wool, grain and ore and their terrains tell apart at a glance, in
  greyscale and for colour-blind players.
- Fixes: going Back and reopening the app no longer drops the game 30 s later; lobby taps and late answers no longer
  race each other on a slow network.

**v0.1.0**: the first release. Server, contract 1.0.1, the whole Android table and the black-box e2e suite (a full
human + bot game, crash recovery) ([v0.1.0 status](docs/WORKPACKAGES.md#v010-release-status)).

The game as a whole:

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
- **Fair clocks**: the host picks the turn length, every turn has a hard cap; a reconnecting phone redraws the whole
  table from one push (docs/ARCHITECTURE.md §6).
- **Profile**: nickname and win/loss record. **Settings**: sound on/off, English / 简体中文.

## Screenshots

Captured from the v0.2.0 release build on the `catan-island` AVD (Pixel 7 profile, API 35, landscape 2400 × 1080, 4 GB
of memory, so the app picks its high graphics tier) against `make dev` with bots in the other seats. The dice and
harvest shots are frames from a screen recording, since a screenshot is too slow to catch them. Shorter turn clocks
and bot delays for staging were set through the server's `CATAN_*` variables; the app is unmodified.

<p>
  <img src="docs/screenshots/android-v2-production.jpg" width="370" alt="The harvest after a roll: You rolled 6, a parchment tally with You collecting 1 lumber and Bot 3 1 grain, the two paying tiles lit with gilt rims, +1 tabs on the seat rail, and the build menu live beside it">
  <img src="docs/screenshots/android-v2-dice-roll.jpg" width="370" alt="A turn on the island: two ivory dice tumbling across the sea beside the hex board with its brick, timber, meadow, rock and wheat tiles, and the build menu with photo cost chips in the dock">
</p>
<p>
  <img src="docs/screenshots/android-v2-home.jpg" width="370" alt="Home: the CatIsland title over a sunlit sea, Welcome mira with games, wins and losses, a small island of textured hexes, and Create room, Join room, Profile, Settings and Art credits on a wooden panel">
  <img src="docs/screenshots/android-v2-lobby.jpg" width="370" alt="Room lobby: mira as host, Bot 1 and Bot 2 with remove crosses and an open seat, and the host's turn timer set to Relaxed, 90 s, with 30, 60, 90 and 120 s tiles above Start game">
</p>
<p>
  <img src="docs/screenshots/android-v2-setup.jpg" width="370" alt="Setup pass 1 of 2: every legal corner glows around the island, harbours on wooden jetties, the robber on the desert, and a 0:27 countdown under 90 s turns to pick a corner for a settlement">
  <img src="docs/screenshots/android-v2-trade.jpg" width="370" alt="The offer-to-all sheet on parchment: give 2 ore, get 1 wool and 1 grain, with gold plus and minus buttons beside each resource's photo card and Send offer at the top">
</p>
<p>
  <img src="docs/screenshots/android-v2-production-zh.jpg" width="370" alt="The same table in Simplified Chinese: 你掷出 8 点 with Bot 1, Bot 2 and 你 each collecting, the round and turn banner, the seat rail in points, and the build menu, bank and trade buttons in Chinese">
  <img src="docs/screenshots/android-v2-settings.jpg" width="370" alt="Settings on parchment: Sound effects On or Off, and Language System, English or 简体中文, with Back on the wooden panel">
</p>
<p>
  <img src="docs/screenshots/android-v2-results.jpg" width="370" alt="Game over: a gold medal and Bot 2 wins, with every seat ranked by victory points, its settlements, cities, awards and the photo cards left in hand">
  <img src="docs/screenshots/landing-desktop.png" width="370" alt="The landing page served by the Go server: the home and dice screenshots beside the download button, version 0.2.0 with size and SHA-256, the features, the gallery and the art credits">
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
