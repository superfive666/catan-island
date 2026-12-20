# Admin e2e (Track C): notes, derived expectations, deviations

Scope: the e2e cases E-01…E-29 of [ADMIN-DESIGN.md](ADMIN-DESIGN.md) §12.5, written against the spec while
Track A (backend) and Track B (frontend) were built in parallel. Nothing under `backend/`, `admin/` or `contracts/`
was touched.

## Files

| File | Content |
|---|---|
| `e2e/main_test.go` | Bootstrap adds `CATAN_ADMIN_ADDR=127.0.0.1:<free port>` and `CATAN_ADMIN_PASSWORD=<24 random chars>` (crypto/rand, `[A-Za-z0-9]`). Remote mode reads `CATAN_E2E_ADMIN_URL` + `CATAN_E2E_ADMIN_PASSWORD`. |
| `e2e/client_test.go` | `reqOpts` gains `base` (listener URL) and `header` (e.g. `Origin`); `loginName` (exact dev username). Existing behaviour unchanged. |
| `e2e/admin_client_test.go` | Admin helpers (shared session, 429/401 handling, report ranges) and response models. |
| `e2e/admin_auth_test.go` | E-01, E-02(a), E-03, E-04, E-05, E-23, E-24, E-26, E-27, route-wide 401 sweep, unknown routes / wrong methods. |
| `e2e/admin_users_test.go` | E-07…E-15, E-19, E-25, exact user-list seed test. |
| `e2e/admin_rooms_test.go` | E-16, E-17 (+ exact cross-report aggregation), E-20. |
| `e2e/admin_reports_test.go` | E-06, E-18, E-21, E-22, E-28 baseline. |
| `e2e/admin_zz_lockout_test.go` | E-02(b), the last admin test. |
| `e2e/fullgame_zz_admin_test.go` | E-28 after `TestFullGameHumansAndBots`. |
| `e2e/Makefile` | `run-admin` target. |

Run only the admin cases: `make -C e2e run-admin` (= `go test -count=1 -timeout 10m -v -run 'TestAdmin' ./...` in
`e2e/`). E-28 needs `CATAN_E2E_FULL=1` and the whole package (`make -C e2e run`).

## Case → test

| Case | Test |
|---|---|
| E-01 | `TestAdminCaseE01SessionLifecycle` |
| E-02 (a) / (b) | `TestAdminCaseE02aWrongPassword` / `TestAdminCaseE02bLoginRateLimit` |
| E-03 | `TestAdminCaseE03PublicListenerHasNoAdmin` |
| E-04 | `TestAdminCaseE04PlayerTokenRejected` |
| E-05 | `TestAdminCaseE05AdminTokenNotAPlayer` |
| E-06 | `TestAdminCaseE06OverviewLive` |
| E-07 | `TestAdminCaseE07UserSearch` (+ `TestAdminUserListExactCounts`) |
| E-08 | `TestAdminCaseE08UserDetail` |
| E-09 | `TestAdminCaseE09BanLobbyGuest` |
| E-10 | `TestAdminCaseE10BanLobbyOwner` |
| E-11 | `TestAdminCaseE11BanMidGame` |
| E-12 | `TestAdminCaseE12Unban` |
| E-13 | `TestAdminCaseE13RevokeSessions` |
| E-14 | `TestAdminCaseE14RemoveFromRoom` |
| E-15 | `TestAdminCaseE15ResetNickname` |
| E-16 | `TestAdminCaseE16LiveRoomsAndQuarantine` |
| E-17 | `TestAdminCaseE17DiceFromARealGame` |
| E-18 | `TestAdminCaseE18AllReports` |
| E-19 | `TestAdminCaseE19ValidationAndInjection` |
| E-20 | `TestAdminCaseE20AbandonedGameDetail` |
| E-21 | `TestAdminCaseE21AuditLog` |
| E-22 | `TestAdminCaseE22SystemRedacted` |
| E-23 | `TestAdminCaseE23ProductionRefusesPlaintext` |
| E-24 | `TestAdminCaseE24AdminOffByDefault` |
| E-25 | `TestAdminCaseE25BodyLimits` |
| E-26 | `TestAdminCaseE26CrossOriginWriteRefused` |
| E-27 | `TestAdminCaseE27SecurityHeaders` |
| E-28 | `TestAdminCaseE28Baseline` + `TestAdminCaseE28ReportsAfterFullGame` |
| E-29 | No dedicated test: the whole admin suite under `CATAN_E2E_DB_DSN=<postgres DSN> make -C e2e run-admin` (bootstrap mode, so the admin listener exists). |
| A-50/A-54 (black box) | `TestAdminRoutesNeedAToken` |
| §4.3 step 5 | `TestAdminUnknownRoutesAndMethods` |

Go identifiers cannot contain `-`, so `AdminCase-E01` is spelled `TestAdminCaseE01…`.

## Conventions kept

- Sequential, like the rest of `e2e/` (no `t.Parallel`): the suite shares one server, the crash test restarts it,
  and exact deltas need quiet neighbours. Each test is self-contained (its own fresh users and rooms), so any single
  case also runs alone with `-run`.
- Every admin response is validated against `contracts/openapi.yaml` except deliberately malformed paths. After a
  429 retry loop only the final response is validated (the contract may not list 429 on reads).
- One shared admin login (§12.5 decision), behind a mutex. 429 is waited out (per-session read/write limiters,
  per-IP login limiter). A 401 on the shared token logs in again once, because the crash test restarts the server
  and admin sessions live in memory (A1).

## Derived expectations (the spec leaves them implicit)

- **Report caches vs before/after deltas.** Reports are cached 60 s per `(report, from, to, tz_offset)`. Every
  delta read uses `freshRange()`: `from` = the suite's UTC start date, `to` = UTC tomorrow (allowed by
  `to <= today + 1`), `tz_offset` = a new value 1…720 per call. The cache key is always new, and the window
  `[from − tz, to + 1d − tz)` always contains every event since the suite started. Activity deltas sum over all days
  of the range, so the per-day bucketing of a moving `tz_offset` does not matter.
- **Exact vs lower bound.** On the bootstrapped server the suite is the only client, so deltas are asserted
  exactly. Against a remote target (`CATAN_E2E_URL`) they are lower bounds (`expectDelta`).
- **E-17 exact aggregation of one known game.** One new user creates a 4-seat room (1 human, 3 bots), plays until
  ≥ 3 rolls are seen on its socket, and the room is quarantined (the game freezes). Then, with `G = /games/{id}`:
  dice `rolls` Δ = `G.dice.rolls` = `G.action_types.roll` = Σ`G.dice.sums`; economy `setup.settlements` Δ =
  `place_settlement`, `setup.roads` Δ = `place_road`, `builds.roads/settlements/cities/dev_cards_bought` Δ =
  `build_road/build_settlement/build_city/buy_dev_card`, `robber_moves` Δ = `move_robber`; actors Σ`totals` Δ =
  Σ`G.action_types` = Σ per-seat `actions`, `games` Δ 1, `seats.human` Δ 1, `seats.bot` Δ 3; games `abandoned` Δ 1,
  `finished` Δ 0, `playing` Δ 0, `table_size[4]` Δ 1, `humans_per_game[1]` Δ 1; activity `new_users`,
  `players_seated`, `rooms_created`, `games_started`, `games_abandoned` Δ 1 each, `games_finished` Δ 0,
  `totals.new_users` Δ 1. The user's detail has exactly one recent game, outcome `abandoned`.
- **Exact user-list seed** (`TestAdminUserListExactCounts`): three dev users `lx<runID>a|b|c` → `q=lx<runID>` has
  `total` 3 on any database. Ids ascend in creation order; `sort=nickname desc` gives c, b, a (also for an
  upper-case `q`, ASCII folding); pages of 2 give 2 + 1; `offset=3` gives `[]` with `total` 3; `kind=google` and
  `status=banned` give 0.
- **Repeated moderation is audited every time.** A second ban (`changed=false`) writes a second `ban` row (§5.2).
  Following A-66 ("each action writes exactly one audit row"), a repeated `remove-from-room` also writes a row:
  E-14 expects 2.
- **E-14 room effect.** The spec does not set up E-14's room. The test uses a lone lobby owner, so the effect is
  `room_closed` (player semantics, §7.3).
- **E-09 extras.** The banned token cannot reopen a WebSocket (401 on upgrade), and a second ban keeps the original
  reason.
- **E-26 extras (A-60).** The same write with the listener's own `Origin`, or with no `Origin`, succeeds (an unban,
  harmless on an active user).
- **E-06.** `live.online_players` is asserted to rise by ≥ 1, never by exactly 1: the hub may still count a socket
  from the previous test's cleanup.

## Deviations and ambiguities

1. **E-16 "the raw body has no `password`".** Taken literally this cannot hold, because the required field
   `has_password` contains the substring. The test asserts that no `"password"` key (with quotes) and no password
   value appear, plus `"password_hash"`, hand, deck and state keys.
2. **Wrong method on a real admin route** (e.g. `PUT /session`). Not specified. With a catch-all `/api/` → JSON 404
   (§4.3) the Go mux answers 404; the public API answers 405 `invalid_argument` for its own case. The test accepts
   404 or 405 if the body is a JSON error, and never 2xx.
3. **Password bounds (§4.2, empty / 129 bytes → 400).** The order of body validation vs the per-IP limiter is not
   fixed, so E-02(a) accepts 400 or 429 there.
4. **E-02(b) file order.** `admin_zz_lockout_test.go` is the last *admin* file, not the last file of the package
   (`fullgame_test.go`, `realtime_test.go`, … sort after it). No later test needs a fresh admin login except E-28,
   which waits out the limiter (and needs a new login anyway after the crash-test restart).
5. **E-28 file name.** It must run after `TestFullGameHumansAndBots`, so its second half lives in
   `fullgame_zz_admin_test.go`, not in `admin_*_test.go`.
6. **E-23 environment.** The child runs with no inherited `CATAN_*` variables. Other production requirements
   (Google config, …) may fail too; the test only needs exit ≠ 0, the name `CATAN_ADMIN_PASSWORD` in the output
   (config errors are reported together, §4.4) and no password echo.
7. **E-24 port check.** It reserves a free port, never configures it, and asserts that the connection is refused.
   The meaningful parts are that a server without admin variables starts and that its public listener 404s the
   admin API.
8. **E-22 extras.** Also asserts that neither the SQLite path, the PG DSN, `$2a$`/`$2b$` nor `password_hash`
   appear, that `migrations` contains `0002_admin.sql`, and that table counts cover the 7 tables.
9. **E-19 extras.** Also covers the A-55/A-56 bounds black box (`limit` 0/101, `offset` 10001/−1, `order`,
   `status`, `kind`, 41-rune and NUL `q`, `tz_offset` 900/abc/−721, `from` before 2020-01-01, `to` beyond
   tomorrow, `games`/`audit` enum and limit bounds) and asserts that no 400 body mentions SQL.
10. **Remote compose runs** (`scripts/compose-e2e.sh`): the admin stays off in shipped manifests, so the admin cases
    skip there unless `CATAN_E2E_ADMIN_URL` / `CATAN_E2E_ADMIN_PASSWORD` are exported. E-29 is therefore proven
    with the bootstrapped server on PostgreSQL (`CATAN_E2E_DB_DSN`), not through compose.

## Expected to fail until integration

All `TestAdmin*` cases fail (connection refused on the admin port, or "no route in openapi.yaml" contract errors)
until Track A lands the admin listener and the contract 1.2.0 admin paths/schemas. In particular:
- all cases need the admin listener and `contracts/openapi.yaml` 1.2.0 (`/api/admin/v1/*` paths, `Admin*`
  schemas);
- E-09/E-10/E-11/E-12 also need `auth.ErrBanned` → 403 on `POST /api/v1/auth/dev`, plus the 403 response in the
  contract;
- E-23 needs the production config check;
- E-22 needs migration `0002_admin.sql` reported by `/system`.

`TestAdminCaseE24AdminOffByDefault` and `TestAdminCaseE03PublicListenerHasNoAdmin` (apart from its `adminToken`
precondition) already describe the behaviour of today's server.

The rest of the e2e suite is unaffected when the admin is absent: the bootstrap only adds two env vars, which an old
server ignores, and does not wait for the admin port.
