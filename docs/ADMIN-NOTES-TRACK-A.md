# Admin (Harbourmaster), Track A notes: backend

Scope: `backend/**`, `contracts/openapi.yaml`, `contracts/CHANGELOG.md`, `contracts/examples/Admin*.json`,
`contracts/contracts_test.go`. The spec is docs/ADMIN-DESIGN.md. This file records where the build departs from the
design or settles something the design leaves open, and what integration still has to wire up.

## Status

- All 23 `/api/admin/v1` routes are implemented on the separate admin listener (`internal/adminapi`), backed by
  `internal/admin` (sessions, limiter, cache, reports, moderation) and `store.Analytics`, a read-only handle.
- Migration 0002 is written for SQLite and PostgreSQL.
- Contract 1.2.0 (openapi, CHANGELOG, examples, schema guard).
- `make -C backend check` and `make contracts-check` are green.
- **Not run here:** `make -C backend test-pg`, because Docker needs approval this agent does not have. Every new store,
  auth and adminapi test uses `storetest`, so all of them run on PostgreSQL unchanged. `test-pg` now also covers
  `./internal/auth/...` and `./internal/adminapi/...`.
  **Integration: run `make -C backend test-pg` once before merging.**

## Deviations and decisions (one line each)

1. **The ban audit records the *predicted* room effect.** The ban, the session purge and the audit row commit in one
   transaction, before the room actor runs the leave, so `detail.room_effect` comes from `AdminLeaveEffect`. The API
   response carries the actual effect.
2. **The remove-from-room audit row is written after the leave.** It cannot share a DB transaction with the room
   actor. If the leave fails, the row is written with outcome `error`.
3. **Admin sessions are swept lazily** on every Login and Authenticate instead of by a 1-minute goroutine. The result
   is the same, with nothing extra to run.
4. **Who counts as a winner.** A human who left mid-game and whose seat then won counts as a *bot* win, because a bot
   played the seat. `humans_per_game` and `by_humans` still count that seat as human. `top_players` counts only wins
   by humans who stayed.
5. **p90 uses the nearest-rank method** (`ceil(0.9·n)`-th value), with no interpolation.
6. **The `CATAN_ADMIN_*` shape rules apply even when the admin is off** (CIDRs, TTL, idle). Only cross-field
   credential and addr rules depend on it being on. A typo still fails at boot.
7. **`-admin-hash` accepts at most 72 bytes**, bcrypt's input limit; the design only states the 16-rune minimum.
8. **`store.Room` gained `CreatedAt`** (additive) for the live-rooms view, and `room.Manager.Create` sets it.
9. **`/system` `config.db_driver` comes from the open store** (`st.Driver()`), not the raw config field. It always
   matches the contract enum.
10. **The write limiter runs before body validation.** Invalid moderation posts spend the session's write burst,
    10 per session at 1 per second. This is deliberate, so validation can't be used to probe without limit.
11. **Contract choices made during the contract work:**
    - the example token is 43 characters (32-byte base64url; the design example had 44);
    - `maxItems` caps: overview recent games 8, user detail games and audit 20, points 500, days 366, fallback
      games 10, top players 10;
    - `AdminWinner` is nullable;
    - path ids are strings with a pattern;
    - `config.env`, `db_driver` and `log_level` are enums;
    - `session_id8` is `^[0-9a-f]{8}$`.
12. **The Origin check:** a POST or DELETE with an `Origin` whose host differs from `Host` gets a 403, and so does an
    unparsable Origin such as `null`. With no Origin header the request is allowed (A-60).
13. **The cache is cleared after every moderation write and quarantine**, so the next overview or report reflects it.

## Test notes

- Every response in `internal/adminapi` tests is validated against `contracts/openapi.yaml` (A-58).
  `TestRoutesAreInContract` asserts that every served route exists in the spec.
  - The file is named `backend/internal/adminapi/zz_debug_test.go`. **Please rename it to `contract_test.go` when
    committing.** This agent could not rename or delete files.
- **Existing gap found, not fixed (outside Admin scope):** `internal/httpapi/harness_test.go` calls
  `router.FindRoute` with the test server's absolute URL. kin-openapi's legacy router does not match that against the
  spec's server, so it returns "no matching operation". The harness treats that as "not a contract route" and
  **silently skips validation for every public API response**. The admin harness routes on path+query instead. The
  same one-line fix should be applied to `httpapi` in a separate change; it may surface existing drift.
- The A-cases covered by Go tests in Track A:

  | Area | Cases |
  |---|---|
  | config | A-01–A-11 |
  | cmd | A-12 |
  | admin sessions | A-13–A-20 |
  | store | A-21–A-26, A-30, A-34–A-39 |
  | reports | A-27–A-33 |
  | room | A-40–A-43 |
  | auth | A-44–A-46 |
  | public API | A-51 |
  | admin API | A-50, A-52–A-61, A-63, A-64, A-66–A-68 |
  | cache | A-62 |
  | contracts | A-65 |

## Integration must wire up (outside Track A paths)

- **Root `Makefile` / `make dev`:** export `CATAN_ADMIN_ADDR=127.0.0.1:8081` and a development
  `CATAN_ADMIN_PASSWORD` (≥ 12 characters) so the admin UI can be developed. Point `CATAN_ADMIN_WEB_DIR` at the built
  `admin/dist` when serving the SPA from Go.
- **e2e bootstrap:** the self-booted server needs `CATAN_ADMIN_ADDR` on a free port other than the HTTP port. It also
  needs `CATAN_ADMIN_PASSWORD` (`CATAN_ENV=development`) or a cost-12 `CATAN_ADMIN_PASSWORD_HASH`. The admin API is
  only on that port; the public port answers 404.
- **Dockerfile / deploy:**
  - copy the built admin SPA and set `CATAN_ADMIN_WEB_DIR`;
  - production needs `CATAN_ADMIN_PASSWORD_HASH` or `CATAN_ADMIN_PASSWORD_HASH_FILE` (generate with
    `catan-server -admin-hash < password`);
  - set `CATAN_ADMIN_ALLOWED_CIDRS` to the operator network, since the default is loopback only and `/0` is rejected;
  - never publish the admin port through the public ingress.
- **Docs:** `docs/DEPLOYMENT.md` and `docs/SECURITY.md` need sections on the env vars above, the `-admin-hash` flag,
  the threat-model rows S-01…S-14, and the `account suspended` 403 that players now get on login.
- **Clients:** `POST /api/v1/auth/google` and `/api/v1/auth/dev` can now return 403 `forbidden` "account suspended"
  (contract 1.2.0). Android and web should show it as-is.

## Environment variables (backend)

| Variable | Default | Notes |
|---|---|---|
| `CATAN_ADMIN_ADDR` | empty (admin off) | `host:port`; the port must differ from `CATAN_HTTP_ADDR` |
| `CATAN_ADMIN_PASSWORD_HASH` / `_FILE` | — | bcrypt, cost ≥ 12 in production |
| `CATAN_ADMIN_PASSWORD` | — | development only, 12+ characters, mutually exclusive with the hash |
| `CATAN_ADMIN_ALLOWED_CIDRS` | `127.0.0.0/8,::1/128` | TCP peer only; X-Forwarded-For is ignored |
| `CATAN_ADMIN_SESSION_TTL` | `8h` | 15m–24h |
| `CATAN_ADMIN_IDLE_TIMEOUT` | `30m` | 5m–4h, ≤ TTL |
| `CATAN_ADMIN_WEB_DIR` | empty | empty: API only, `/` returns a JSON 404 |
