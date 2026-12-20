# Harbourmaster (admin): integration and verification report

The integration and verification run of 2026-12-20 for the admin feature ([ADMIN-DESIGN.md](ADMIN-DESIGN.md)).
It wired Tracks A (backend), B (SPA) and C (e2e) together, then verified functionality, stability and security on
the real server. Spec clarifications that came out of it are in ADMIN-DESIGN.md §18 (I-1…I-7).

**Verdict: SHIP.** Every gate is green, every planned case passes, the live security and stability checks found no
open issue, and the one validation weakness found was fixed (§4).

## 1. What was integrated

| Area | Change |
|---|---|
| Root `Makefile` | `admin` in `COMPONENTS` and `admin-check` in `check`; `setup`, `build` and `dist` build the SPA; `make dev` adds `CATAN_ADMIN_ADDR=127.0.0.1:8081 CATAN_ADMIN_PASSWORD=harbourmaster-dev CATAN_ADMIN_WEB_DIR=./dist/admin`; `clean` removes `dist/admin admin/dist` |
| Serving | The Go admin listener serves `dist/admin` from `CATAN_ADMIN_WEB_DIR` (D11): `/assets/*` immutable, the rest `no-cache`, CSP with `img-src 'self' data:` (checked live, §3.2) |
| Image | `deploy/docker/Dockerfile` gains an `admin` node stage; the image carries `/app/admin` with `CATAN_ADMIN_WEB_DIR=/app/admin`. The admin stays **off** (no `CATAN_ADMIN_ADDR`) |
| Compose / k8s | Commented admin env, a commented loopback-only port `127.0.0.1:8081:8081`, and a k8s comment (`kubectl port-forward`, never the Service or Ingress). Nothing is enabled |
| CI | The `check` job's pnpm cache covers `admin/pnpm-lock.yaml`; `make check` already runs `admin-check` and the admin e2e cases |
| Ignore files | `admin/dist` in `.gitignore` and `.dockerignore` |
| Docs | DEPLOYMENT §1 env rows and §8 (enable, tunnel, Docker CIDR, k8s); SECURITY §1 rows S-01…S-15, §2 boundary, §3 admin checklist; ARCHITECTURE §2/§3/§5; README section; WORKPACKAGES WP9 + status |
| Track A wire-up | `zz_debug_test.go` → `contract_test.go` (the old file was deleted by the release run, §7) |

## 2. Gates (all green)

| Command | Result |
|---|---|
| `make check` (root) | `GATE GREEN`: contracts ok; backend lint `0 issues` and race tests ok in all 12 packages with tests; web 24 tests + `verify-dist: ok`; admin 137 tests (7 files) + `verify-dist: ok (7 files)`; android `BUILD SUCCESSFUL`; e2e ok |
| `make -C backend test-pg` | ok on PostgreSQL 18: `store`, `room` (CATAN_SOAK_GAMES=100), `httpapi`, `auth`, `adminapi` |
| `make -C e2e run` (`CATAN_E2E_FULL=1`) | ok, 33 admin tests PASS (E-01…E-28 + the user-list, route-sweep and unknown-route tests), 0 SKIP, 0 FAIL |
| `make -C e2e run CATAN_E2E_DB_DSN=postgres://…` (E-29) | ok; the PostgreSQL DB held 60 users and 27 `admin_audit` rows afterwards (really exercised) |
| `docker build -f deploy/docker/Dockerfile .` | ok; container smoke in §3.3 |
| Fixture diff `admin/src/fixtures` vs `contracts/examples/Admin*` | no missing fields, no type clashes (only richer sample data: free-form audit `detail`, action-type keys, `fallback_games`) |

## 3. Security verification

### 3.1 Written pass (code review against SECURITY.md §3 and ADMIN-DESIGN §12.6)

| Check | Finding |
|---|---|
| SQL parameterized (S-07) | `grep -nE 'Sprintf\(.*(SELECT|WHERE|ORDER|INSERT|UPDATE|DELETE)' backend/internal` is empty. Every string concatenation into SQL in `internal/store` joins constant fragments only: column lists, a fixed `where` const, `ORDER BY` from `UserSorts`/`GameSorts` + `sortDirs` maps (`orderBy`), and fixed table names in `TableCounts`. All values are `?` parameters; `LIKE` uses `escapeLike` + `ESCAPE '\'` |
| Weak randomness (S-15) | `grep -rn math/rand` over `internal/admin`, `internal/adminapi` and `internal/store` is empty; admin tokens come from `auth.NewToken` (crypto/rand, 32 bytes), and request ids from crypto/rand |
| AuthN on every route | `routes()` wraps every admin route except `POST /session` in `requireAdmin`; the token is read from `Authorization: Bearer` only; anything else under `/api/` gets a JSON 404, so nothing falls through to the SPA |
| Player ↔ admin separation (S-05) | Admin sessions live in an in-memory map keyed by SHA-256 and never touch the `sessions` table. Player tokens therefore cannot authenticate there, and no admin route exists on the public mux |
| Banned users (S-12) | `newSession` refuses before writing; `SessionUser` adds `AND u.banned_at IS NULL`, so even a session that raced the ban never resolves (fail-closed) |
| Config gating (S-02) | `validateAdmin` covers address without credential, credential without address, plaintext outside development, hash + plaintext, cost < 12 in production, an unparsable hash, `/0`, the same port, and idle > TTL. Errors never contain the value |
| Errors (R26) | `toAPIError` maps to fixed messages; unexpected errors become `internal` and are logged server-side only. JSON decode errors become generic "malformed JSON body" (no `json:` text). Validation messages are fixed strings |
| Logs (R27) | Access log uses the route *pattern*; the login handler logs peer and session id8 only. Verified live (§3.2) |
| Hidden information (S-10) | Covered by A-40/A-65 and E-20; live: no `init_json`, `state_json`, `dev_deck`, `"hand"` or `"password"` key in any list or overview body |
| Rate limits / DoS (S-11) | Per-session read 20/s burst 60, write 1/s burst 10, login 5/min per IP, global lockout 20/15 min; bodies ≤ 16 KiB; every list/range param bounded. Limiter maps are keyed by session (≤ 5) or by IP behind the CIDR gate |

**Found and fixed:** a query string that `net/url` cannot parse used to be silently dropped (see §4, I-3).

### 3.2 Live checks against the real server (`dist/catan-server`, admin enabled, real data)

Run with `make -C backend run CATAN_ENV=development … CATAN_ADMIN_ADDR=127.0.0.1:18081 …` on a copy of
`data/dev.db` (34 users and 33 games at the start, 86 and 68 at the end). Harness: `dist/verify/admin_verify.py`
(stdlib Python, gitignored, see §6). **214 checks, 0 failures:**

- **401 everywhere:** all 15 read routes and 6 write routes without a token, with a *player* token, with malformed
  `Authorization` values (`Basic`, an extra or a missing character, no scheme) and with `?token=`. The admin token
  on public `/api/v1/me` is 401; `/api/admin/v1/*` on the public listener is a JSON 404 with or without a token.
- **Login:** wrong password 401 "wrong password" only; empty, truncated, numeric, unknown-field, 129-byte and
  two-value bodies are 400 with no `json:` internals.
- **IDOR / existence:** malformed ids (`0`, `-1`, `abc`, `1'`, 11 digits) are 404 exactly like unknown ids, on GET and
  on moderation and quarantine POSTs.
- **Validation:** 40 bad-type and out-of-range cases on `/users`, `/analytics/*`, `/games`, `/audit`, `/overview`
  (limit, offset, order, sort, status, kind, 41-rune / NUL / control-char `q`, tz_offset, from > to, a 400-day span,
  before 2020, after tomorrow, Feb 30) all give 400 `invalid_argument`, never 5xx, never SQL text.
- **Injection:** seven `q` payloads (`%' OR 1=1 --`, `'; DROP TABLE users; --`, `UNION SELECT password_hash …`,
  `\`, `_`, `%`) return 200 with `total` ≤ all users; the users table is intact afterwards. `target_id` injection
  gives 400.
- **Write bodies:** 17 KiB, unknown field, number, empty, 201-rune, NUL, array and missing reason all give 400 (or
  429 once the write burst is spent, by design, Track A note 10).
- **CSRF layer:** `Origin` of `https://evil.example`, `null`, another port or `file://` on a POST, or on the logout
  DELETE, gives 403; the same origin is allowed.
- **Headers:** CSP with `frame-ancestors 'none'`, `script-src 'self'` and no `unsafe-*`, plus `nosniff`, `DENY`,
  `no-referrer` and COOP on the API, the SPA and errors; `no-store` on `/api/admin/*`; no CORS headers.
- **Static:** `/assets/` listing, `/.env`, `/.git/config`, `..` and `%2e%2e` traversal all give 404; `POST /` gives 405.
- **Secrets:** `/system` contains neither the password, `$2a$`/`$2b$`, `password_hash`, `postgres://`, `"dsn"`,
  `google_sub` nor `token_hash`; lists and the overview carry no `google_sub`, `token_hash` or hidden-game keys.
- **Logout:** the token is 401 right after `DELETE /session`.
- **Server log over the whole run:** 12,791 admin requests, 0 `ERROR` lines, 0 occurrences of the admin password,
  of `Bearer` or of `"token"`.

**Credential and exposure checks on the binary** (`dist/verify/config_checks.py`), **23 checks, 0 failures:**
`-admin-hash` refuses a short password and prints a `$2a$12$` hash without echoing; production refuses a real cost-4
bcrypt hash, a plaintext password, an address without a credential, `/0`, hash + plaintext, and the admin on the
HTTP port. Every error names the variable and never the value, and all errors are reported together. A production
server **without admin variables** binds no admin port, has no admin startup line, answers 404 for
`/api/admin/v1/session` and for `/api/v1/auth/dev` (so dev login cannot exist outside development). A production
server **with `CATAN_ADMIN_PASSWORD_HASH_FILE`** logs in with the real password (43-char token), rejects a wrong one,
reports `env=production` in `/system` without the hash or the file path, and logs neither. **Peer gate:** with
`CATAN_ADMIN_ALLOWED_CIDRS=192.0.2.0/24` a loopback peer gets 403 on reads and on a *correct* login (the gate runs
before the password check); `X-Forwarded-For` does not bypass it; the refusal is logged once.

### 3.3 Container

The built image with `CATAN_ADMIN_ADDR=:8081` and `127.0.0.1:18181:8081` serves the SPA (200) and logs in (200)
with `CATAN_ADMIN_ALLOWED_CIDRS=172.16.0.0/12`. With the default loopback CIDRs it answers 403 (design D4: a naive
`-p` is refused). Without admin variables the admin port is not bound (connection refused) and the public port 404s
the admin API.

## 4. Issues found and fixed

| # | Issue | Fix | Proof |
|---|---|---|---|
| 1 | Android `ContractFixturesTest` failed on the new `Admin*` examples (it iterates every example) | `Fixtures.valid()/invalid()` skip `Admin*`: the app never calls the admin API | android check green |
| 2 | `TestAppLatestWithAPK` failed: its second server inherited the bootstrap's admin port and could not bind | The second server runs with `CATAN_ADMIN_ADDR=` (admin off) | e2e green |
| 3 | E-16 expected a seat entry per `max_players`; the contract lists occupied seats only | Test fixed toward the contract (ADMIN-DESIGN I-2) | E-16 PASS |
| 4 | **Admin query strings that `net/url` cannot parse were silently ignored**: an unencoded `?sort=id;DROP TABLE users` ran with the default sort (200). Not an injection (the value never reached SQL), but validation failed open | `requireAdmin` refuses an unparsable query with 400 after authentication; regression cases in `TestUserParams` (I-3). The public API parses no query strings, so it has nothing similar (R34 sweep) | adminapi tests; live probe now 400 |
| 5 | Dashboard W8 legend "Finished" read like the W4 tile, but the series is a start-day cohort (per the spec) | Legend "Of those, finished" plus an accessible label (I-1) | admin check green; tie-out exact |
| 6 | `internal/httpapi` harness never validated public responses (Track A's finding, stretch goal) | Path+query routing as in the admin harness, plus a guard test | httpapi suite green on SQLite and PostgreSQL: **no public-contract drift** |

## 5. Stability (real server, fast clocks, games running in parallel)

| Run | Requests | Result | Latency |
|---|---|---|---|
| Burst: 600 GETs, 16 workers, 4 sessions, cache-busting reports | 600 in 0.86 s (695 rps) | 308 × 200, 292 × 429 (per-session limiter, by design), **0 × 5xx** | p50 4.1 ms, p95 106 ms, p99 325 ms (uncached reports queue on the 2-connection read-only handle) |
| Paced: 5 sessions (the maximum), 60 s, all 14 GET routes, cache-busting, 6 games started | 2,553 (42 rps) | **all 200** | p50 1.0 ms, p95 21.8 ms, p99 29.6 ms, max 101 ms; slowest p95 by route: economy 33 ms, actors 15 ms, dice 15 ms |
| Player API during that load (`GET /api/v1/me` every 50 ms) | 411 | all 200 | p50 0.6 ms, **p95 1.1 ms**, max 12.5 ms: the admin does not stall the game path (D5) |
| Soak: 255 s of paced admin load + 14 games played alongside | 8,548 | **all 200** | p95 25 → 33 ms as the tables grew (cache-busting reports rescan more rows) |

Soak samples (goroutines / heap / open fds of the server process, every ~18 s): goroutines stayed at 21–29, heap at
1.9–3.3 MB, and **open fds were flat at 19** across all 14 samples. Nothing grew monotonically, so there is no leak
symptom. **Clean shutdown:** SIGTERM gives "shutting down" → "websocket hub closed" → "shutdown complete", exit 0,
both listeners released (checked twice).

## 6. Functional walkthrough (admin UI over HTTP, real data)

On the same server after seeding (68 games: 48 finished, 19 abandoned; 86 users; 13,673 actions):

- `GET /` serves the SPA shell; both fingerprinted assets (JS 122.6 KB, CSS 58.6 KB) are 200 with `immutable`.
- Every API call the SPA makes (Track B notes) is 200: session, overview, rooms/live, the six analytics reports
  (`tz_offset=480`), users, user detail, games, game detail, audit and system. Moderation flows (ban, unban, revoke,
  remove from room, reset nickname, quarantine) are covered end to end by E-09…E-16 against the same backend.
- **Numbers tie to the database.** An independent SQL/Python re-implementation of §7 matched every value exactly:
  - overview `today`/`yesterday` (W3–W7) and `totals` (W13a);
  - all 14 days of `series_14d` (W8/W12, start-day cohort, I-1);
  - live room count (W2), `fallbacks_24h`/`abandoned_24h` (W9), recent games (W11) and recent admin activity (W13b);
  - games `outcomes`;
  - dice: rolls (3,870), all 11 sums and 6 faces, by-actor, and χ² (9.9054 recomputed);
  - wins: `finished_games`, human + bot = finished, Σ turn position;
  - actors totals and Σ days;
  - economy builds and robber moves;
  - activity `games_started`, `new_users` and `rooms_created` with Σ days = totals;
  - system table counts;
  - one game's action mix against its `game_actions` rows.
- Cache behaviour is as designed: a read within 60 s of a game finishing returns the cached report with
  `cache_age_seconds` > 0; after expiry, everything ties again.

## 7. Known limitations and gaps

| Item | Impact |
|---|---|
| `backend/internal/adminapi/zz_debug_test.go` could not be deleted in this run (file removal was not permitted); it held only a package clause plus a "DELETE THIS FILE" comment, and its test lives in `contract_test.go` | Resolved: the release run deleted it before committing |
| No real browser drove the SPA against the backend. The UI was verified by Track B (vitest + headless Chrome against the mock) and here through the exact HTTP calls it makes | Low: the fixture shapes match the contract, and every endpoint is contract-validated |
| README screenshots of the dashboard, dice tab and user detail (WP9 DoD) not taken | Docs only. Needs a scripted headless-browser login; left to the screenshot run |
| `make -C e2e compose-postgres` not run for the admin (admin off in compose); E-29 proven with the bootstrapped server on PostgreSQL instead (I-4) | None for the code path; compose itself is unchanged except comments |
| Peer gate proven from loopback with a non-loopback allowlist, not from a real LAN peer (the sandbox blocks LAN dials) | None: the gate only compares the parsed TCP peer address with the prefixes |
| Global lockout (20 failures / 15 min) proven by unit tests (A-18/A-19) and the per-IP limiter by E-02, not by a live run, to avoid locking the shared session | None |
| Harness scripts live in `dist/verify/` (gitignored), not in the repo | Reproduction uses §8 or the e2e suite; the scripts are ad-hoc and intentionally not shipped |
| `make check-vuln` not re-run (no new Go dependencies were added) | Runs in CI's `vuln` job |

## 8. How the owner verifies in 5 minutes

```sh
make check                      # 1. the whole gate, admin included: ends with "GATE GREEN"
make -C e2e run-admin           # 2. admin black-box cases on a fresh server: 31 PASS, 2 SKIP (E-28 needs `make -C e2e run`)
make dev                        # 3. server + admin (leave it running), then in another terminal:
```
```sh
A=http://127.0.0.1:8081/api/admin/v1
curl -s -o /dev/null -w '%{http_code}\n' $A/overview                       # 401: needs a session
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/api/admin/v1/overview   # 404: never on the public port
T=$(curl -s -X POST -d '{"password":"harbourmaster-dev"}' $A/session | sed 's/.*"token":"\([^"]*\)".*/\1/')
curl -s -H "Authorization: Bearer $T" "$A/overview?tz_offset=480" | head -c 300; echo   # live numbers
curl -s -o /dev/null -w '%{http_code}\n' -H "Authorization: Bearer $T" "$A/users?sort=id;DROP"  # 400
```
4. Open `http://127.0.0.1:8081/`, sign in with `harbourmaster-dev`, and click through Dashboard → Analytics (Dice
   tab) → Users → a user → Rooms → Games → Audit → System. Play a game from the landing or the app (or
   `make -C e2e run-full`) and watch the dashboard update within 15 s.
5. Production refusal: `CATAN_ENV=production CATAN_ADMIN_ADDR=127.0.0.1:8099 CATAN_ADMIN_PASSWORD=whatever-long-1
   ./dist/catan-server` must exit 1 naming `CATAN_ADMIN_PASSWORD`, without printing the value.
