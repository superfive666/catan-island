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
make dev            # server with dev login at http://localhost:8080 (landing page at /),
                    # Harbourmaster admin at http://127.0.0.1:8081 (password harbourmaster-dev)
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

## Harbourmaster (admin)

**Harbourmaster** is the private operator console for the CatIsland server: who is playing right now, how the
games are going, and the tools to deal with a bad actor, without opening a SQL shell on the server. It is a dark
"night harbour" dashboard in the game's gold, parchment and sea colours, built as a small single-page app
(Vite + vanilla TypeScript, no runtime dependencies, in-house SVG charts) that the Go server itself serves on a
**separate listener**. It is **off unless you turn it on**.

- **Dashboard (看板)**: players online with a 24-hour concurrency sparkline, tables in play, today's players
  seated, games started, finished and abandoned and new players (each against yesterday), 14-day charts of games
  and new players, server health (database ping, memory, watchdog fallbacks), live tables, recent games, all-time
  totals and recent admin activity. It refreshes itself every 15 s.
- **Analytics** over a date range you pick, as distributions rather than single averages, in six tabs:
  *Activity* (new and returning players, players seated, rooms and games per day, concurrency), *Games* (outcomes,
  histograms of duration (with median and p90) and rounds, victory vs round cap, table size, humans per game, leavers),
  *Dice* (all 11 sums and 6 faces against the expected counts, sevens, and a χ² fairness verdict), *Wins* (human vs
  bot winners, win rate by turn position and by table mix, top players), *Economy* (builds, a bank-trade matrix,
  discards, development cards played, the player-trade funnel, robber moves) and *Bots & pace* (moves by human, bot,
  turn clock and watchdog per day, timeout share, the games that needed a fallback).
- **Users**: search, filter and sort every player; a detail page with stats, recent games, action mix, sessions
  and audit history; and the moderation actions **ban** (with a reason), **unban**, **force logout**, **remove from
  room** and **reset nickname**. A banned player is signed out everywhere, leaves their table the way a player who
  quits does (a bot takes the seat), and gets "account suspended" on the next sign-in.
- **Rooms & games**: live tables (auto-refreshing) with a **quarantine** to stop a stuck or abusive table; the
  game history; and a game detail with seats, outcome, dice and action mix. Hidden information (hands, the
  development deck) is never shown, and final points only once a game is over.
- **Audit log** of every sign-in, sign-out and moderation action, and **System**: build, uptime, database health,
  sizes and migrations, live connections, and the effective config with secrets redacted.
- A **command palette** (⌘K / Ctrl+K) to jump to any page or player.

**Run it locally.** `make dev` starts it next to the game at `http://127.0.0.1:8081/`; sign in with
`harbourmaster-dev`. For UI work, `pnpm -C admin dev` proxies to that listener, and `pnpm -C admin dev:mock` runs
the UI on fixtures with no server at all ([admin/README.md](admin/README.md)).

**Turn it on in a deployment** (full recipe:
[docs/DEPLOYMENT.md §8](docs/DEPLOYMENT.md#8-harbourmaster-admin-console)):

```sh
printf '%s\n' "$(openssl rand -base64 24)" | tee /dev/tty | ./dist/catan-server -admin-hash > admin_hash
# then run the server with:
#   CATAN_ADMIN_ADDR=127.0.0.1:8081  CATAN_ADMIN_PASSWORD_HASH_FILE=./admin_hash  CATAN_ADMIN_WEB_DIR=./dist/admin
ssh -L 8081:127.0.0.1:8081 <host>   # and open http://127.0.0.1:8081/ on your laptop
```

The Docker image already carries the UI (`/app/admin`); Compose and Kubernetes ship with the admin commented out,
and DEPLOYMENT §8 shows the loopback port publish and `kubectl port-forward` for each.

**How it is secured.** Exposing it takes three deliberate steps: an address, a credential, and a way to reach the
port. It never shares the public port (which answers 404 under `/api/admin/`), and Caddy and the Ingress only proxy
the public one. Production refuses to start with a plaintext password or a bcrypt cost below 12. Only loopback
peers are let in by default (`CATAN_ADMIN_ALLOWED_CIDRS`, checked on the TCP peer, never on `X-Forwarded-For`).
Sessions are in memory with a 30-minute idle and 8-hour absolute expiry; sign-ins are rate-limited with a global
lockout; a player's token is never valid there. Analytics read through a separate read-only database handle with
timeouts and a cache, so the console cannot slow a game down.

**What the numbers rest on.** Everything is computed from the game's own records. "Players" per day means players
who took a seat that day, the closest the records come to daily actives. Concurrency history and "last sign-in"
are new in this release, so they start empty on an existing database and fill from the upgrade on. Very long
ranges are capped and say so rather than time out.

**Known gaps** (details in the verification report, §7): no browser has yet driven the UI against a real server
(it was tested against fixtures, and every call it makes was checked over HTTP), and there are no admin
screenshots in this README yet.

Design and every decision behind it: [docs/ADMIN-DESIGN.md](docs/ADMIN-DESIGN.md) (visual direction:
[ADMIN-UI-RESEARCH.md](docs/ADMIN-UI-RESEARCH.md)). How it was verified (the full gate on SQLite and PostgreSQL,
214 live security probes, a load and soak run, and every dashboard number re-derived from the database), its known
gaps, and a 5-minute check you can run yourself: [docs/ADMIN-VERIFICATION.md](docs/ADMIN-VERIFICATION.md).

## Repo map

| Path | What |
|---|---|
| `backend/` | Go server: pure rules engine, bots, REST + WebSocket, SQLite or PostgreSQL; the admin API on its own listener |
| `android/` | Kotlin + Jetpack Compose client, landscape-only |
| `web/` | Landing page (Vite + TypeScript) with the APK download and a screenshot gallery |
| `admin/` | Harbourmaster operator SPA (Vite + vanilla TypeScript, in-house SVG charts), served by the server |
| `contracts/` | `openapi.yaml` (REST + WS), `island.json` (generated topology + rule constants), examples, contract tests |
| `e2e/` | Black-box tests; boot their own server, or target one via `CATAN_E2E_URL` |
| `deploy/` | Dockerfile, Compose, Kustomize manifests |
| `docs/` | [Architecture](docs/ARCHITECTURE.md) · [Game rules](docs/GAME-RULES.md) · [Security](docs/SECURITY.md) · [Deployment](docs/DEPLOYMENT.md) · [Workpackages](docs/WORKPACKAGES.md) · [Glossary](docs/GLOSSARY.md) · [Admin design](docs/ADMIN-DESIGN.md) · [Admin verification](docs/ADMIN-VERIFICATION.md) |
| `research/` | Official-rules study and competitor reports behind the rules and server rules ([index](research/README.md)) |
| `AGENTS.md`, `.agents/` | Conventions for coding agents: commands, rules, checklists, skills |

Contributing: [CONTRIBUTING.md](CONTRIBUTING.md).
