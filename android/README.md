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
| `make apk [SERVER_URL=https://…]` | release APK → `../dist/apk/catan-island.apk` + `.json` metadata (signing below) |

Setup: `../scripts/setup-android.sh` (idempotent, no sudo). The first test run downloads Robolectric's Android
runtime jar (once, into `~/.m2`); later runs work offline.

Versioning: `version.properties` (`VERSION_NAME`, `VERSION_CODE`) is the single source; Gradle reads it for
`versionName` / `versionCode`, `make apk` copies it into the `.json` metadata, and the server and landing page show
what that file says. Bump `VERSION_CODE` by one for every APK handed out (Android refuses to update to an equal or
lower code).

## Release signing and installing

Release signing comes from the environment only: `CATAN_KEYSTORE_PATH`, `CATAN_KEYSTORE_PASSWORD`,
`CATAN_KEY_ALIAS`, `CATAN_KEY_PASSWORD`. Without all four the release APK is debug-signed (fine for sideloading on
your own devices, but it cannot update a release-signed install).

1. Once per machine, create the keystore **outside the repo** (`*.keystore` / `*.jks` are gitignored anyway) with a
   random password, and keep the variables in a private file beside it:
   ```sh
   mkdir -p ~/.catan-island && chmod 700 ~/.catan-island
   PW=$(openssl rand -base64 24 | tr -d '/+=')
   keytool -genkeypair -keystore ~/.catan-island/release.keystore -storetype PKCS12 -alias catan-release \
     -keyalg RSA -keysize 4096 -validity 10000 -storepass "$PW" -keypass "$PW" -dname "CN=CatIsland"
   (umask 077; printf 'export %s="%s"\n' CATAN_KEYSTORE_PATH "$HOME/.catan-island/release.keystore" \
     CATAN_KEYSTORE_PASSWORD "$PW" CATAN_KEY_ALIAS catan-release CATAN_KEY_PASSWORD "$PW" \
     > ~/.catan-island/release.env)
   ```
   Back up both files somewhere safe: an APK signed with a new key cannot update an installed one, so losing the
   key means every player uninstalls first. The certificate's SHA-1 (`keytool -list -v -keystore …`) is what the
   Google Cloud *Android* OAuth client needs (docs/DEPLOYMENT.md §5).
2. Build: `. ~/.catan-island/release.env && make apk` from the repo root (add `SERVER_URL=https://…` for a real
   deployment). It writes `dist/apk/catan-island.apk` and `catan-island.apk.json` (`version_name`,
   `version_code`, `sha256`, `size_bytes`).
3. Check it:
   ```sh
   shasum -a 256 dist/apk/catan-island.apk && cat dist/apk/catan-island.apk.json
   $ANDROID_HOME/build-tools/35.0.0/apksigner verify --print-certs dist/apk/catan-island.apk
   ```
4. Install on an emulator or a USB-debugging phone (`adb devices` lists it):
   ```sh
   adb install -r dist/apk/catan-island.apk
   ```
   `-r` keeps the app's data on an update. `INSTALL_FAILED_UPDATE_INCOMPATIBLE` means the installed copy has a
   different signature (for example a debug build): `adb uninstall io.github.superfive666.catanisland` first.
   The default APK talks to `http://10.0.2.2:8080`, so on an emulator run `make dev` on the host; on a phone either
   build with `SERVER_URL` or use `adb reverse tcp:8080 tcp:8080` with an APK built for `http://localhost:8080`.
5. Without adb: run the server (`make dev` serves the APK), open `/` on the phone and tap *Download for Android*;
   compare the SHA-256 the page shows with the downloaded file.

## Layout

| Package | Contents |
|---|---|
| `data/net` | Wire models of `contracts/openapi.yaml` 1.0.0 (`ApiModels`, `GameModels`, `Actions`), codecs and request validation (`Wire`), `ApiClient` (every REST route, typed `ApiException`), `GameSocket` (Bearer WebSocket with backoff reconnect) |
| `data` | `CatIslandRepository` (session, room, game; single source of truth), pure `reduce` for room + game snapshots (and the finished game kept for the results), Keystore-backed `SessionStore` |
| `domain` | Input rules mirrored from the contract (room number / password, dev username, nickname) |
| `audio` | `SoundBoard` (the sound switch in front of the device, persisted through `SettingsStore`), `SoundPoolOutput` (the platform player) |
| `ui` | `AppRoot` + pure `Navigation` back stack, Login / Home / Lobby / Profile / Results screens with their ViewModels |
| `ui/game` | The island table: pure `table(view, selection, tool)` (mode, legal targets, setup pass, build tool, trade modes), pure economy (`buildOptions`, `bankRates`, `cardRows`), `TradeDraft`, `standings`; `GameViewModel` (snapshot rendering, every command, 10 s stall rule, skew-corrected countdown, event flashes); seat rail, banner, dice, hand, the dock panels (setup, roll, main phase with the build menu, free roads, discard, robber, my offer, an offer to me), the sheets over the island (bank, offer / counter, cards, monopoly, invention) and the results (`GameOverContent`) |
| `ui/settings` | The settings screen (the sound switch) and its ViewModel |
| `ui/game/board` | `BoardGeometry` from `island.json`'s integer lattice, `Viewport` (pinch-zoom 1-3x, pan) + `BoardProjection`, legal-only `BoardHit`, and the Canvas `IslandBoard` in our own palette |

Rules the client keeps (docs/ARCHITECTURE.md §6.3, §8):

- Server → client JSON ignores unknown fields and decodes unknown enum values, event types and WebSocket message
  types to `UNKNOWN`; a view missing `pending_trade`, `timer` or `legal_actions` is rejected as non-contract.
- Requests are validated before sending and carry no seat, dice or steal index; the server owns them.
- Every `game.state` replaces the held view (versions only move forward); events are animation hooks only (a
  ≤ 1.5 s notice on the board, never over the hand or the dock, and the production show below). Only a *live*
  push animates: an action's own response or a push received while connected. The connect snapshot after a
  (re)connect, a REST re-read and the first snapshot a screen sees are catch-ups, so a missed roll is never replayed.
- The table is a pure function of the latest view plus what the player is composing (a picked target, a discard
  draft); a pick the new view no longer allows is dropped, so a reconnect redraws everything from the snapshot.
- Countdowns run to `timer.deadline_at` from the push's `server_time`, anchored at the moment the push arrived
  (stamped by the repository), so clock skew and a recreated screen never shift them.
- No `game.state` for 10 s while one is due (connection lost, or a reconnect that has not delivered its snapshot):
  the table offers *Retry* / *Home*; Home keeps the seat.
- Every control's *enabled* state comes from `legal_actions` (plus `pending_trade` and `timer`); the client only
  explains a greyed control (costs, pieces left, an empty deck, a card bought this turn, one card per turn, no offers
  left). Bank rates come from `legal_actions[bank_trade].trade_rates`; when it is not listed (not my turn, nothing
  affordable) the panel shows the same rule derived from my buildings on the port slots' corners, for display only.
- A read that overlapped a write of the same thing is dropped: a `GET /me` racing a nickname save, or a
  `rooms/current` racing a create / join / leave, could otherwise land last and undo it.
- `game_over` is followed at once by `room.closed` (reason `finished`). The reducer keeps that last view as the
  finished game, and navigation turns the Game screen into Results in place; Home dismisses them. An action's own
  response that lands after the close is dropped (no room is held).
- Errors map from the stable `code`, never from the server's message. Debug builds log method, path and status
  only; tokens, passwords and bodies never reach logcat. The session token is AES-GCM encrypted with an Android
  Keystore key.

## Island table: picking on a small phone

The design floor is an iPhone SE-class landscape phone (667 x 375 dp). With the seat rail (116 dp) and the dock
(212 dp), and the banner's row above it, the island gets about 339 x 329 dp: one hex radius (= the spacing between
corners) is about 32 dp at fit.
Three things together make corners and paths reliable to hit there:

1. **Legal targets only.** A tap picks the nearest *legal* target (from `legal_actions`) within a 28 dp finger radius
   (a 56 dp disc, above the 48 dp touch-target guideline). Legal setup corners obey the distance rule, so they are at
   least 1.73 radii (about 56 dp) apart, and a road's candidates are the 2-3 paths of one settlement: nearest-wins is
   never a coin toss, and an illegal target can never be picked.
2. **Select, then confirm.** A tap only selects (drawn in gold); the dock's *Place settlement* / *Place road* /
   *Rob …* button submits. A stray touch costs nothing.
3. **Pinch-zoom (1-3x) and drag**, with a *Fit* button, for crowded spots: the finger radius stays 28 dp on screen,
   so in board units it shrinks as you zoom in.

`BoardGeometryTest` checks it on the floor canvas: every corner is picked from anywhere within half the corner
spacing and every path from 0.35 radii around its midpoint (even with all of them legal), hits stay exact under
zoom and pan, and zoom narrows the finger.

## Main phase on a landscape phone

The dock (212 dp, thumb zone) holds the decision; anything that needs room opens as a sheet over the island, whose
submit button stays pinned below its scrolling body.

- **Build menu**: road / settlement / city / development card as a 2 x 2 grid with cost chips and pieces left.
  A tile is enabled exactly when `legal_actions` lists the build, otherwise greyed with the first reason that applies
  (*not now*, *none left*, *deck empty*, *need cards*, *no spot*). Road, settlement and city go through the same
  pick-and-confirm flow as setup (legal targets glow, a tap selects, *Build …* submits; Cancel puts the tool away);
  a city's targets are my settlements only. The card buys at once. A road builder's two free roads reuse the flow.
- **Bank**: pay row with my rate per resource and where it comes from (bank 4:1, 3:1 port, 2:1 port), get row with
  the supply; each tap of *Pay n X for 1 Y* is one `bank_trade`, and the choice stays for the next.
- **Offer** (my main phase, no offer open): per resource, how many I give (up to my hand) and how many I want; a
  resource is never on both sides. After 5 offers the entry greys with the reason. While my offer is open the turn
  is frozen: the dock lists each responder's answer (counter terms shown) with *Trade with …* for exactly the seats
  `legal_actions[confirm_trade]` lists, and *Cancel offer*; an all-declined offer closes by itself.
- **An offer to me** (out of turn): banner on the island for every seat, and in my dock its terms from my side, my
  current answer, answers left (3 per offer), *Accept* (greyed if I lack the cards), *Decline* and *Counter-offer…*,
  which opens the composer pre-filled from the offer. With no answers left the dock only shows the answers.
- **Cards**: one row per type with count, *new ×n* for cards bought this turn, the reason when not playable, and Play
  (knight → the robber flow; road builder → free roads; monopoly and invention ask for the resources first). Victory
  point cards only count. Playable before the roll too.
- **Results**: winner first, then by VP (revealed at game over), each seat's settlements, cities, awards, VP cards
  and hand; *Home* dismisses them.

## Production show after a roll

Every main-phase roll (ours, another human's, a bot's, a seven, a roll nobody collects from) gets a short show,
built from the push's `dice_rolled` and `produced` events; the hands in the view already hold the cards.

- **Timing**, from the push's arrival: the dice throw (1.15 s); as they settle (0.86 s) a parchment tally fades in over
  the island's middle (on a sea too narrow to centre it clear of the status banner, centred in the water below the
  banner, so the countdown is never covered) with *You rolled 8* / *Bot 2 rolled 8*, then one row per earning seat in turn order (its seat
  token and name, its cards with counts) dealt 0.14 s apart. All motion ends inside the 1.5 s animation grace. The
  tally then stays readable and fades out at 3 s. Each earning seat's card in the rail gets a "+n" tab in its colour
  as its row is dealt.
- **Tiles that paid**: with the tally, each tile that paid a seat (the rolled number, not under the robber, its
  resource actually dealt to a building on a corner) gets a warm wash, a gilt rim and a ring round its number; it
  flares as the dice land, settles, and fades with the tally. Read off the server's grants, never re-derived. It is
  drawn on its own layer, so only the glow redraws each frame.
- **Starved device**: the show's clock moves frame by frame, at most 64 ms a frame and never more than 1.2 s behind
  the wall clock. A phone that drops frames plays the tally a little slower (it ends by 4.2 s at the latest) instead
  of jumping past it; at a normal frame rate the pace is exactly the one above.
- **Shortage**: each resource the shortage rule withheld (two or more seats earned it, the supply could not cover
  them) gets a red line, *Not enough ore in the supply: none dealt*. A seven says *Seven: no harvest, the robber
  moves*; a dry roll *No one collects this roll*.
- **Skip**: tap the tally (*Tap to skip*) and it, the rail tabs and the lit tiles go at once. Choosing a build tool or opening a sheet
  (bank, offer, cards) also ends it. A new roll replaces it.
- **Never in the way**: nothing catches a tap before the dice land; the tally hides while you pick a spot on the board
  (robber, a build) and while a sheet is open; the dock is never locked, so you can act during the show. It does not
  touch any clock: the countdown is the server's.
- **Hidden information**: production is public, so every seat sees every seat's grant. The show adds nothing about
  hand contents or totals.

## Sound

Short effects at the table's key moments, all synthesised for the app by a script in the repo (no recordings or
third-party audio; research/assets/06-sound/CREDITS.md): 9 mono Ogg Opus files in `res/raw`, about 52 KB together.

- **What sounds** (pure `cuesOf`, one push at a time, each kind once per push): the dice as the throw starts,
  settling as the dice art lands; a harvest note per earning seat as its row of the production tally is dealt
  (0.86 s, then every 0.14 s, rising root, second, third, fifth); a piece set down (setup or built); a trade with a
  player or the bank; a knight; the robber moving; victory or defeat at game over. A light tick follows every
  material button press. Nothing else (no ambience, no music).
- **Same rule as the show**: only a live push sounds, timed from its arrival; a catch-up (reconnect snapshot, REST
  re-read, first snapshot of a screen) is silent, and a cue already 0.5 s late is dropped rather than played out of
  step. Skipping the tally (or a new roll) silences the harvest notes not yet dealt. The game-over sound also comes
  from the finished game when the room's close reaches the table before its last push does.
- **Platform conventions**: one `SoundPool` (4 streams) with `USAGE_GAME` / `CONTENT_TYPE_SONIFICATION`, never
  asking for audio focus, so music or a podcast keeps playing underneath; playback at 0.8 (a tap at 0.56) of the
  media volume, which the volume keys control on every screen. Nothing plays while the app is in the background.
- **The switch**: *Settings* on the home screen (also reachable from anywhere signed in, like Profile) has Sound
  effects *On* / *Off*. It applies at once, is kept in the app's private preferences (restart keeps it; a fresh
  install is *On*), and *Off* releases the `SoundPool`: while off no audio call is made at all. Turning it on answers
  with the first tick.
- **Server URL**: still a build property (`-Pcatan.serverUrl`, `make apk SERVER_URL=…`), not a setting. The app
  holds a bearer session token; a field that repoints it at another host is a phishing lever in a release build and
  would need its own cleartext and pinning rules, while debug builds, `make live-smoke` and the e2e suite (which
  drives the server directly) never needed one.

## Languages

English and Simplified Chinese. Every word a player reads is a string resource: English in `res/values`, Chinese in
`res/values-zh-rCN`, with the terms of [docs/GLOSSARY.md](../docs/GLOSSARY.md) (each tied to its GAME-RULES concept;
change a term there first). Proper names stay as they are: CatIsland, nicknames, the server's bot names
(*Bot 1*), licence names, artwork titles and authors. The server never sends player-facing text (error codes and
event types only), so nothing on the wire needs translating.

- **The choice**: *Settings* → Language: *System* / *English* / *简体中文* (each language named in its own words).
  *System* follows the phone: Chinese on any Simplified-Chinese locale, English for every other language. The default
  is *System*; the choice is kept in the app's private preferences next to the sound switch.
- **At once, no restart**: `ProvideLanguage` (in `AppRoot`) gives the UI a `LocalContext` whose resources carry the
  chosen locale and a matching `LocalConfiguration`. The context underneath is still the activity, so sharing and
  sign-in work, and the tree keeps its shape, so a switch keeps every remembered state and the game's socket.
- **Packaging**: `resourceConfigurations` keeps only `en` and `zh-rCN` from the libraries (a third language would mix
  into Material's own strings), and `bundle.language.enableSplit = false`, because an in-app switch needs every
  language on the device (lint's `AppBundleLocaleChanges`).
- **Adding a string**: put it in both files. Counted phrases are `<plurals>`; Chinese has only `other`. Lists join
  with `list_separator` (`, ` / `、`). Placeholders are positional (`%1$s`), so a translation may reorder them.
- **Guards in `make check`**: lint's `MissingTranslation` and `StringFormat*` checks (warnings are errors);
  `StringResourcesTest` (same keys and placeholders, Chinese plurals have `other`, nothing left over, no Chinese in
  the English file); `HardcodedTextTest`, which fails on any string literal under `ui/` that reads as text rather
  than a test tag or key. A literal that is truly not text (the medal's Roman numeral) says why on its line with
  `// i18n-exempt: <reason>`; previews (after a file's first `@Preview`) and the credits table are not scanned.
- **Adding a language**: a `values-<locale>` file, an `AppLanguage` entry and its button label, the locale in
  `resourceConfigurations`, and a column in the glossary; `StringResourcesTest` reads the Chinese file today and would
  take the new one the same way.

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
- **The island table.** `BoardGeometryTest` (lattice, projection, hit testing, see above); `TableTest` (modes,
  legal picks, setup pass, discard bounds, flashes, countdown) over the contract fixtures; `GameViewModelTest` and
  `GameFlowTest` against `FakeServer(scripted = true)`, whose `FakeGame` plays a scripted game (snake draft, dice
  chosen by the test, production, sevens with discards and the robber, bots acting at once): the whole draft, roll,
  end turn, a seven with a multi-seat discard and a steal, the stall prompt, and a reconnect that heals the table.
  `GameFlowTest` taps the real board through the same projection on an SE-class window: both settlements and roads,
  roll, end turn. `GameContentTest` renders the discard and robber panels, watching, badges and the stall prompt.
- **The main phase.** `FakeGame` also builds, deals development cards, trades with the bank and between players
  (offer limit 5 per turn, 3 answers per responder, the responder timeout as a hook, bots that accept when they
  hold the cards) and ends at 10 VP, after which `FakeServer` closes the room with the result like the real server.
  `EconomyTest` covers the pure rules over the fixtures (build reasons, tool picks, trade modes, listed and
  port-derived rates, drafts, card rows, standings, the trade flash). `MainPhaseViewModelTest` plays sequences
  through the real client stack: offer → accept → confirm, counter → confirm, timeout → all declined → closed, the
  offer limit, three answers ending on a counter that is then confirmed, knight / monopoly / road builder /
  invention one per turn, a card bought this turn, road / settlement / city / card, bank trades at the listed rate,
  and a winning buy whose results outlive the room. `GameFlowTest` taps a whole main-phase turn in the app (roads
  and a settlement from the build menu and the board, an offer a bot accepts and we confirm, end turn) and a win
  into the Results screen and back home; `GameContentTest` renders the build menu, bank, counter, both sides of an
  offer, the cards sheet and the results. `RepositoryTest` reproduces both read-after-write races.
- **The production show.** `HarvestTest` covers the pure model over the fixtures (many seats in turn order, one
  seat, a seven, a shortage, no dice, timing, and which pushes stage a show: only newer live ones, in time).
  `HarvestViewModelTest` plays sequences through the real client stack (`FakeGame` applies the shortage rule and takes
  dice for bots too): our roll with many seats collecting and a skip, one seat and the show ending by itself, a seven,
  a drained supply's shortage, the bots' rolls after a timed-out turn, a sheet ending the show, and a roll made for us
  while offline that the reconnect does not replay. `GameContentTest` renders the tally, the rail tabs and a tap that
  skips it, the shortage and seven lines, and no panel before the dice land; `GameFlowTest` rolls in the whole app,
  steps the frame clock until the tally shows, skips it with a tap and ends the turn.
- **Sound.** `CueTest` covers the pure mapping over the fixtures (dice, harvest notes on the tally's clock and scale,
  one cue per kind per push, knight vs robber, victory vs defeat, quiet events). `SoundBoardTest`: on by default,
  off releases at once and persists, a saved *off* never touches the device, background is silent.
  `SettingsStoreTest` (real SharedPreferences): a fresh install is on and *off* survives a restart.
  `SoundCueViewModelTest` against the scripted `FakeServer` with a recording output: our roll (dice, then a rising
  note per earning seat), a skip silencing the notes, setup pieces, a winning buy's victory, a reconnect that does
  not replay a missed roll, and a muted board making **no** audio call through a whole turn and the bots' turns,
  then sounding again at once when turned on. `SettingsScreenTest`: the switch's choice and taps, and through the
  whole app on the 667 x 375 dp floor: Home → Settings → Off (released, persisted), a muted button press makes no
  call, the choice is kept, On answers with a tick. `NavigationTest` and `CreditsScreenTest` cover the entry and the
  sound credit.
- **Languages.** `LanguageSettingTest`: a fresh install follows the phone (and so does an unknown stored tag); each of
  *System* / *English* / *简体中文* survives a restart in real SharedPreferences; switching rewords a string and a
  plural at once while a remembered counter keeps its value, on an English phone and on a Chinese one (where *System*
  is Chinese and *English* still wins); and through the whole app: Home → Settings → 简体中文 rewords the settings and
  home screens and is stored, *English* switches back. `StringResourcesTest` and `HardcodedTextTest` are the
  completeness and no-hardcoded-text guards (*Languages* above).

## Run it against a local server

1. From the repo root, start the server with dev login on: `make dev` (listens on `:8080`, SQLite in
   `data/dev.db`).
2. Optional: `make -C android live-smoke` checks the client against it: two dev users, a private room, bots, start,
   a first setup move, strict decoding of every response; then a table run through `GameViewModel` (two dev users,
   two bots): the whole snake draft, turns until our seats have rolled a non-seven and a seven and moved the robber
   (about a minute with the default bot delay); then a whole game with three bots and `max_rounds` 20, our seat
   building, buying and playing cards, trading with the bank and offering to the bots, until `game_over` and the
   room's close, checking the revealed final view and the result (about 3 minutes; `CATAN_BOT_DELAY=100ms make dev`
   shortens it).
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
7. As host: *Add bot* / remove a bot with its ✕, then *Start game* (open seats become bots). The island table
   opens: tap a glowing corner, *Place settlement*, tap a glowing path, *Place road*; then roll, end the turn, and on
   a seven discard and move the robber. *Home* keeps your seat (the home card returns to it), *Leave game* gives it
   to a bot for good.
8. Main phase (verified on the `pixel_7` landscape AVD, API 35, against `make dev`): after the roll the dock shows
   the build menu with cost chips (greyed tiles say *need cards* / *no spot*), *Bank*, *Offer*, *Cards n* and
   *End turn*, all within the landscape height. *Bank* opens the rates sheet (4:1 per resource, 2:1 / 3:1 where you
   have a port). *Offer*: give 1 brick, ask 1 grain, *Send offer*; the dock lists Bot 1-3 as *waiting* and turns
   them to *accepts* / *declines* at the bot pace (`CATAN_BOT_DELAY`), with *Trade with …* on an accept; an offer
   everyone declines closes with "Everyone declined your offer". The island's banner shows the open offer to every
   seat. Bots never propose (GAME-RULES §6.2), so an offer *to* you needs a second dev user (step 6) on a second
   emulator; the answer, counter and answer-limit paths are covered by the JVM tests. Play a game to the end (or set a low
   `max_rounds`): the results replace the table, stay after the server closes the room, and *Home* returns.
9. Production show (verified on the `catan-island` landscape AVD, API 35, against
   `CATAN_SETUP_TIMEOUT=5s make dev`, so the server places our setup pieces): after *Roll dice* the dice land and the
   tally rises over the island (*You rolled 4* with Bot 1, Bot 3, You and Bot 2 and their cards, "+1" tabs in the
   rail) while the build menu is already live; left alone it fades at 3 s, and a tap on it removes it at once. After
   *End turn* each bot's roll gets its own tally (*Bot 2 rolled 4*, *Bot 3 rolled 6*). Record with
   `adb shell screenrecord` and pull frames with ffmpeg; `screencap` is too slow for the 3 s window.
10. Sound (verified on the `catan-island` landscape AVD, API 35, against
   `CATAN_SETUP_TIMEOUT=5s CATAN_BOT_DELAY=400ms make dev`, a fresh install). Sound is *On* and the app's
   `SoundPool` shows in `adb shell dumpsys audio` (`usage=USAGE_GAME`); every Opus sample decodes
   (`c2.android.opus.decoder`, no errors). The setup pieces sound as the bots place them; *Roll dice* gives a tap,
   the dice, then three harvest notes about 0.12 s apart as the tally deals; *End turn* gives 15 sounds over the
   bots' turns. *Home* → *Settings* → *Off* mid-game releases the player at once; back in the room a roll and a
   whole bot round make no player and no event, and nothing crashes. Force-stop and relaunch: *Off* is kept and no
   player is created; *On* creates it and the tick plays (39 ms later). The focus stack never holds the app. Read
   the evidence with `adb shell dumpsys audio | grep -E "new player|player piid|releasing"` (event log) and the
   `Audio Focus stack entries` section.
11. Chinese (verified on the `catan-island` landscape AVD, API 35, on the 667 x 375 dp floor, `wm size 1922x1080`,
   `wm density 461`, against `CATAN_SETUP_TIMEOUT=5s CATAN_BOT_DELAY=400ms make dev`, a fresh install on an English
   phone). *Settings* → *简体中文* rewords the settings card at once; *English* and back again likewise; relaunching
   keeps the choice. In Chinese, with nothing clipped or ellipsized: home, the create form, the lobby with the turn
   timer tiers (快速 · 标准 · 宽松 · 长考), the setup banner (*开局 · 第 1/2 轮*), the player rail (*2 分*, *手牌 4 · 发展卡 0*),
   *掷骰子*, the production show (*你掷出 6 点*, a row per seat, "+n" tabs, *点一下跳过*), a seven and the robber,
   the build menu (*资源不足*, *剩 24*), the bank and offer sheets, and the credits. Drive it with
   `uiautomator dump` + `input tap` on the Chinese labels; tap by coordinates right after a roll, or the 60 s turn
   clock (and the 20 s robber clock) runs out while the dump is taken.
12. Restart the app: the saved session and your room come back without signing in. *Profile* shows the record and
   renames you; *Sign out* revokes the session.

Google sign-in appears only when the server has `CATAN_OIDC_CLIENT_IDS` configured (docs/DEPLOYMENT.md); the app
uses the first client id from `GET /api/v1/auth/config` as Credential Manager's server client id.

Status (v0.1.0): data layer, login, home, lobby, profile, the navigation shell and the whole island table are done:
board, snake draft, roll, production, discard, robber, building, bank and player trades (offer, answers, counters,
confirm), development cards, end turn, countdowns, reconnect, and the results. A settings screen (server URL in
debug builds) is not in v0.1.0 (docs/WORKPACKAGES.md, v0.1.0 release status); after it, WP7 added sound effects and
a settings screen with the sound switch only (the server URL stays a build property, see *Sound* above), and WP8
Simplified Chinese with a language choice on that screen (*Languages* above).
