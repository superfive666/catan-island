# Android client

Gradle project with a single `:app` module: Kotlin + Jetpack Compose, OkHttp, kotlinx.serialization and Credential
Manager (Google ID), the same toolchain as the sister monopoly project (AGP 8.7, Kotlin 2.0, SDK 35, JDK 17).

**Landscape-only.** `MainActivity` is locked with `android:screenOrientation="landscape"` and the manifest requires
`android.hardware.screen.landscape`. Every screen is laid out for a landscape phone through `LandscapeFrame` (stage
on the left, thumb-zone dock on the right). There is no portrait layout, and none may be added. Forms (create /
join room) replace the stage and dock instead of opening dialogs, since the keyboard takes most of a landscape
phone's height.

| Command | What it does |
|---|---|
| `make check` | ktlint, Android lint (warnings are errors), unit + Robolectric UI tests, debug APK; skips without JDK 17 / SDK |
| `make check STRICT=1` | the same, but a missing toolchain fails |
| `make live-smoke [LIVE_URL=…]` | the real client stack against a running dev server (default `http://localhost:8080`) |
| `make apk [SERVER_URL=https://…]` | release APK → `../dist/apk/catan-island.apk` + `.json` metadata |

Setup: `../scripts/setup-android.sh` (idempotent, no sudo). The first test run downloads Robolectric's Android
runtime jar (once, into `~/.m2`); later runs work offline.

Release signing comes from the environment only: `CATAN_KEYSTORE_PATH`, `CATAN_KEYSTORE_PASSWORD`,
`CATAN_KEY_ALIAS`, `CATAN_KEY_PASSWORD`. Without them the release APK is debug-signed (fine for sideloading).

## Layout

| Package | Contents |
|---|---|
| `data/net` | Wire models of `contracts/openapi.yaml` 1.0.0 (`ApiModels`, `GameModels`, `Actions`), codecs and request validation (`Wire`), `ApiClient` (every REST route, typed `ApiException`), `GameSocket` (Bearer WebSocket with backoff reconnect) |
| `data` | `CatIslandRepository` (session, room, game; single source of truth), pure `reduce` for room + game snapshots, Keystore-backed `SessionStore` |
| `domain` | Input rules mirrored from the contract (room number / password, dev username, nickname) |
| `ui` | `AppRoot` + pure `Navigation` back stack, Login / Home / Lobby / Profile screens with their ViewModels, the game placeholder |

Rules the client keeps (docs/ARCHITECTURE.md §6.3, §8):

- Server → client JSON ignores unknown fields and decodes unknown enum values, event types and WebSocket message
  types to `UNKNOWN`; a view missing `pending_trade`, `timer` or `legal_actions` is rejected as non-contract.
- Requests are validated before sending and carry no seat, dice or steal index; the server owns them.
- Every `game.state` replaces the held view (versions only move forward); events are animation hooks only.
- Errors map from the stable `code`, never from the server's message. Debug builds log method, path and status
  only; tokens, passwords and bodies never reach logcat. The session token is AES-GCM encrypted with an Android
  Keystore key.

## Tests

`make check` runs everything on the JVM, no emulator needed:

- **Contract fixtures** (`ContractFixturesTest`): every file in `../contracts/examples` decodes with a strict codec
  (an unmodelled contract field fails), request examples re-encode to identical JSON, and every file in
  `examples/invalid` has an explicit expectation: rejected by the client, or tolerated because the contract says so.
- **ApiClient / GameSocket** on OkHttp `MockWebServer`: every route's method, path, auth and body; error envelopes and
  HTTP semantics (403 / 404 / 409 / 422); retries; no secrets in logs; connect order, reconnect, 401.
- **Repository, ViewModels and Compose UI** against `FakeServer`, an in-memory server speaking the REST + WebSocket
  contract (dev login, rooms, owner rules, `room.state` pushes). Compose tests run under Robolectric on a landscape
  window: login gating, create / join (wrong password), lobby refreshed by a WebSocket push, bots, start, back
  without leaving, `room.closed` back home, profile.

## Run it against a local server

1. From the repo root, start the server with dev login on: `make dev` (listens on `:8080`, SQLite in
   `data/dev.db`).
2. Optional: `make -C android live-smoke` checks the client against it (two dev users, a private room, bots, start,
   a first setup move, strict decoding of every response).
3. Start an emulator (any landscape-capable AVD, API 26+) and install the debug build:
   ```sh
   make -C android build
   adb install -r android/app/build/outputs/apk/debug/app-debug.apk
   ```
   Debug builds point at `http://10.0.2.2:8080`, the emulator's alias for the host, and allow cleartext only for
   `10.0.2.2` and `localhost`. On a physical device, use `adb reverse tcp:8080 tcp:8080` and build with
   `-Pcatan.serverUrl=http://localhost:8080`.
4. On the login screen, under *Developer sign-in*, enter a username (3–20 of `a-z 0-9 _`) and sign in.
5. *Create room*: pick 3 or 4 seats, a round limit and optionally a 6-digit password. The lobby opens.
6. A second player: either a second emulator / dev user joining with *Join room* and the 6-digit number, or from
   the host shell:
   ```sh
   TOKEN=$(curl -s -X POST localhost:8080/api/v1/auth/dev -d '{"username":"bob"}' | jq -r .token)
   curl -s -X POST localhost:8080/api/v1/rooms/<number>/join -H "Authorization: Bearer $TOKEN" -d '{}'
   ```
   The seat appears in the lobby at once (WebSocket `room.state`).
7. As host: *Add bot* / remove a bot with its ✕, then *Start game* (open seats become bots). The game placeholder
   shows the setup phase; the island table is the next phase. *Home* keeps your seat (the home card returns to it),
   *Leave game* gives it to a bot for good.
8. Restart the app: the saved session and your room come back without signing in. *Profile* shows the record and
   renames you; *Sign out* revokes the session.

Google sign-in appears only when the server has `CATAN_OIDC_CLIENT_IDS` configured (docs/DEPLOYMENT.md); the app
uses the first client id from `GET /api/v1/auth/config` as Credential Manager's server client id.

Status: data layer, login, home, lobby, profile and the navigation shell are done. The island table, trade sheets,
countdowns and settings are the next phase of wp/android (docs/WORKPACKAGES.md).
