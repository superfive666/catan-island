# CatIsland Harbourmaster: admin backend design (v1)

Status: **approved design, build tonight.** This is the only spec for the admin feature. Three tracks build from it
in parallel (A backend, B frontend, C e2e, §15), and a final integration run then wires the parts together and updates
the shared docs. The visual direction and the reasoning behind it are in
[`ADMIN-UI-RESEARCH.md`](ADMIN-UI-RESEARCH.md). The tokens and component specs in §11 below are what you implement.

Product name: the admin is **CatIsland Harbourmaster** (short: *Harbourmaster*). It is our own naming, like every other
player- or operator-visible string (AGENTS.md: CatIsland only, never the official game's name, art or copy).

## 0. Decisions at a glance

| # | Decision | One-line justification |
|---|---|---|
| D1 | The admin runs on a **second listener** (`CATAN_ADMIN_ADDR`), off by default. The public listener never serves admin routes. | Exposing it takes three deliberate steps: set the address, set a credential, publish the port. Caddy only proxies the public port, so the admin cannot leak through the existing ingress. |
| D2 | **Dedicated admin credential**: a bcrypt hash from server config, with in-memory admin sessions. Not an allowlist of Google accounts. | Google sign-in on the web needs either Google's external GSI script, which breaks CSP `'self'`, or a full server-side code flow with a client secret and redirect URIs. A solo operator gains nothing from either. A stolen player session can never become admin. |
| D3 | **Plaintext `CATAN_ADMIN_PASSWORD` only in `CATAN_ENV=development`.** Startup refuses it in production. | e2e and `make dev` can drive the admin without generating a hash, and production is no weaker. This mirrors the dev-login gate. |
| D4 | Peer-IP allowlist `CATAN_ADMIN_ALLOWED_CIDRS`, default loopback only, checked on the **TCP peer address only** (no XFF). | Defence in depth. A naive `docker -p 8081:8081` gets 403 until the operator deliberately allows the Docker gateway subnet. |
| D5 | Analytics run on a **separate read-only DB handle** (SQLite `mode=ro` + `query_only`, max 2 conns; PostgreSQL its own pool of 2, read-only transactions), with 5 s query timeouts, a 60 s result cache and row caps. | The game's SQLite store has a single connection (`store.go`). Admin scans on it would stall `AppendAction`, and so the game. |
| D6 | **JSON is parsed in Go, never in SQL.** SQL uses only portable columns, and a `LIKE ?` prefix filter on `action_json`. | `json_extract` and `->>` differ between SQLite and PostgreSQL. The store forbids dialect-branching queries (ARCHITECTURE §3). |
| D7 | The admin **never reads `games.init_json`**. It decodes only *public* fields of `state_json` into narrow structs. Hands, dev cards and `dev_deck` are never decoded into anything that leaves the server. | SECURITY.md §1: only the room actor reads `init_json`, and the deck order never leaves the server. Full VP is shown only for finished games, when everyone sees it in the game too. |
| D8 | Ban = flag + revoke all sessions + close the socket + leave the room with **player semantics** (`room.Manager.Leave`). Logins of a banned user get 403 `forbidden`. | It reuses tested lifecycle code (lobby seat removed / owner closes room / game seat becomes a bot for good) and adds no new WS reasons or error codes. |
| D9 | Force-closing a live room **reuses the quarantine path** (reason `quarantined`). | It is an existing contract reason, so existing clients already render it. No records are written, which is right for an operator stop. |
| D10 | Frontend: new top-level **`admin/`** app, **Vite + vanilla TypeScript, zero runtime dependencies**, hash router, an in-house **SVG chart module**. | It matches `web/` (same toolchain, CSP and verify-dist guard), keeps the bundle tiny and the supply chain empty (R32), and gives full visual control over charts. |
| D11 | Admin SPA files are served by the Go binary on the admin listener from `CATAN_ADMIN_WEB_DIR` (like `CATAN_WEB_DIR`). | One binary and one image, the same caching rules as the landing page, nothing new to deploy. |
| D12 | Admin token: a **bearer header, kept in `sessionStorage`, no cookies**. | Consistent with SECURITY.md ("no cookies"). No ambient credential, so there is no CSRF surface. Strict CSP plus `textContent`-only rendering covers XSS. |
| D13 | New history that only accrues from now on: `users.last_login_at`, an `ops_samples` table (online/rooms every 5 min), and an `admin_audit` table. | The concurrency and last-seen history the operator wants does not exist today (§6.3). |
| D14 | Contract **1.2.0, additive**: `/api/admin/v1/*` paths plus a 403 response on the two login routes. | This is the frozen-contract rule (WORKPACKAGES.md). No new error codes, WS types or enum values are added. |

## 1. Goals, non-goals, assumptions

**Goals**
1. The solo operator sees the health of the game at a glance: who is online, live tables, today's activity, server
   and database health.
2. The analytics are meaningful and honest about the data behind them: activity, game length, dice fairness, win
   balance (bots vs humans, turn position), resource economy, and bot/timeout impact.
3. User management: find, inspect, ban/unban, force logout, remove from room, reset an offensive nickname. Every
   action is audited.
4. Room operations: list live tables, quarantine a stuck or abusive table, browse game history and game details.
5. Secure by default: off unless deliberately enabled, a separate listener, a strong credential, audit trail,
   fail-closed config.
6. A UI that looks impressive: dark "night harbour" glass dashboard in CatIsland's gold, parchment and sea palette.
7. Zero impact on game latency.

**Non-goals (v1)**
- Multiple admins, roles or RBAC. There is one operator, so there is one credential.
- Editing game state, granting stats or resources, or replaying games. The admin never writes to `games`,
  `game_actions` or user stats.
- Account deletion (still a manual DB operation, SECURITY.md §1). Email or PII lookups: none is stored.
- Exporting data (CSV), alerting and notifications, Prometheus. All of these are in §2.2 (future).
- A mobile layout. Desktop and laptop are the target (≥ 1280 px ideal, usable from 1024 px; §11.8).
- Localisation. The admin UI is English in v1, with strings centralised for a later 简体中文.

**Assumptions** (each one is a decision, not an open question)
- A1. One server process and one replica (DEPLOYMENT.md). In-memory admin sessions and caches are therefore enough.
  A restart logs the admin out.
- A2. Day buckets use a fixed UTC offset that the browser sends (`tz_offset` in minutes). DST shifts inside a range
  are ignored. The owner's zone (UTC+8) has no DST.
- A3. Data volume for the next year is ≤ 100 k games and ≤ 30 M actions. Caps (§8.3) keep worst-case requests
  bounded beyond that, and responses say `truncated: true`.
- A4. The operator reaches the admin over an SSH tunnel or a private network to the admin port (DEPLOYMENT update,
  §15 integration run). Exposing it over the internet is possible, but needs deliberate CIDR config.
- A5. Rows that predate this release have `last_login_at = NULL` and no `ops_samples`. The UI shows "—" and
  "sampling since …".

## 2. Scope

### 2.1 Tonight's v1 (complete, polished, shippable)

| Area | v1 features |
|---|---|
| Access | Login (password), session info, logout, idle and absolute expiry, lockout, peer allowlist, audit of logins |
| Dashboard | 13 widgets (§7.1): live KPIs with sparkline, today's KPIs with deltas, 14-day games chart, health, live tables, recent games, new players, totals, recent admin activity |
| Analytics | 6 reports with range picker (§7.2): Activity, Games, Dice, Wins, Economy, Bots & pace. 22 charts/tiles |
| Users | Search/filter/sort/paginate list. Detail with stats, recent games, action mix, sessions, audit. Actions: ban (reason), unban, revoke sessions, remove from room, reset nickname |
| Rooms & games | Live tables (auto-refresh) with quarantine. Game history list. Game detail (seats, outcome, VP when finished, dice, action mix) |
| Audit | Filterable log of every admin action and login |
| System | Build, process, DB (driver, ping, size, table counts, migrations), realtime, redacted effective config, sampler status |
| UX | Command palette (⌘K / Ctrl+K), skeleton loading, empty/error states, toasts, reduced-motion and reduced-transparency support |

### 2.2 Future ideas (explicitly not v1)
- Daily rollup tables (`daily_stats`) so analytics stay O(days) at any scale. Today's raw scans are capped instead.
- Persisting the room close reason (`rooms.close_reason`) for a full funnel (idle vs owner-left).
- Offline replay worker: VP race per game, opening-placement pip strength, steal statistics. It needs `init_json`
  and runs out of process.
- Client app version adoption: record `X-App-Version` at login.
- TOTP second factor for the admin login. A second admin. Read-only "viewer" role.
- CSV export, alert rules (fallback spike, dice verdict "suspicious", DB ping), Prometheus `/metrics` on the admin
  listener.
- Broadcast message / maintenance banner to players (needs a contract and Android change).
- Simplified Chinese admin UI. A light theme.
- Board heatmaps (robber and settlement positions on the island silhouette).

## 3. Architecture

```
                         ┌──────────────────────── catan-server (one process) ─────────────────────────┐
 players (app/landing) ─▶│ public listener  CATAN_HTTP_ADDR :8080   httpapi  (/api/v1/*, ws, landing)  │
                         │   /api/admin/*  → JSON 404 (catch-all /api/, unchanged)                      │
                         │                                                                              │
 operator (tunnel) ─────▶│ admin listener   CATAN_ADMIN_ADDR (off by default)   adminapi                │
                         │   peer CIDR gate → headers → /api/admin/v1/* (bearer admin session)           │
                         │                     → / static SPA from CATAN_ADMIN_WEB_DIR                   │
                         │                                                                              │
                         │  admin.Service ──┬─▶ store.Store (main, 1 SQLite conn)   writes: ban, audit… │
                         │                  ├─▶ store.Analytics (read-only handle, ≤2 conns)  reports   │
                         │                  ├─▶ room.Manager (AdminSnapshot, AdminQuarantine, Leave)    │
                         │                  └─▶ realtime.Hub (Count, Connected, Disconnect)             │
                         │  housekeeping: + ops sampler every 5 min (always on)                         │
                         └──────────────────────────────────────────────────────────────────────────────┘
```

New Go packages (Track A):
- `backend/internal/admin`: the service layer. Admin sessions and lockout, moderation orchestration, report
  aggregation math (pure functions: buckets, median, chi-square), result cache, system snapshot.
- `backend/internal/adminapi`: the HTTP surface of the admin listener: routes, middleware, param parsing, JSON
  writer, static SPA.

Changed packages (Track A): `config`, `store` (+ migration 0002, admin repositories, analytics handle), `auth`
(banned users), `room` (admin snapshot/quarantine/user room lookup), `httpapi` (403 mapping for `auth.ErrBanned`
only), `cmd/catan-server` (second listener, sampler, `-admin-hash` flag).

## 4. Admin authentication & authorization

### 4.1 Identity model
- One principal, "the operator", authenticated by a password checked against
  `CATAN_ADMIN_PASSWORD_HASH` (bcrypt). In development only, the plaintext `CATAN_ADMIN_PASSWORD` is accepted
  instead.
- Admin identity is **completely separate** from player identity. Player session tokens are never accepted on
  the admin listener (they are looked up in a different store and fail as 401). Admin tokens are never accepted on
  the public listener (no admin routes exist there, so the answer is 404).
- Authorization is binary: a valid admin session may call every admin route. There is no per-resource ownership
  (single tenant, single operator). Every target id in a path is still checked to exist, and unknown → 404.

### 4.2 Login and sessions
- `POST /api/admin/v1/session {password}`. The password is 1–128 bytes, otherwise 400.
- Order of checks: peer CIDR (403) → global lockout (429) → per-IP limiter, 5 attempts/min, burst 5 (429) →
  constant-time verify (bcrypt `CompareHashAndPassword`; dev plaintext: `subtle.ConstantTimeCompare` of SHA-256
  digests) → 401 `unauthenticated` on mismatch.
- **Global lockout:** 20 failed attempts within a rolling 15 min → every login is refused with 429 for 15 min
  from the 20th failure. The correct password is not even compared. One audit entry `login_locked` is written at
  the moment of lockout. Failed attempts during the lockout are not audited, which bounds audit writes.
- Success: token = 32 bytes from `crypto/rand`, base64url without padding (43 chars), the same as player tokens
  (`auth.NewToken`, reused). The server stores only the SHA-256, in memory:
  `{hash, id8 (first 8 hex of hash), created_at, last_seen, expires_at, ip}`.
- Absolute TTL `CATAN_ADMIN_SESSION_TTL` (default 8h). Idle timeout `CATAN_ADMIN_IDLE_TIMEOUT` (default 30m):
  every authenticated request slides `last_seen`. Expired sessions are removed lazily on lookup and by a sweep
  every minute.
- At most **5** live admin sessions. A 6th login evicts the oldest (by `created_at`).
- `DELETE /api/admin/v1/session` revokes the calling session (204). Audited as `logout`.
- The token is accepted **only** from `Authorization: Bearer …`. A `?token=` query parameter is ignored, which
  yields 401. Tokens, passwords and hashes are never logged. The access log uses the matched route pattern, as
  `observe` does today.

### 4.3 Request pipeline on the admin listener (outermost first)
1. `observe` (request id, panic recovery, access log). Reuse the same behaviour as httpapi: copy or move the
   unexported helper, Track A's choice.
2. **Peer gate**: `net.SplitHostPort(r.RemoteAddr)` must be inside `CATAN_ADMIN_ALLOWED_CIDRS`, otherwise 403
   `forbidden` ("admin access is not allowed from this address") and a single `warn` log per distinct IP per
   10 min (bounded map). `X-Forwarded-For` is **never** consulted on this listener.
3. **Security headers** (all responses):
   `Content-Security-Policy: default-src 'self'; img-src 'self' data:; font-src 'self'; style-src 'self'; script-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'`,
   `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, `X-Frame-Options: DENY`,
   `Cross-Origin-Opener-Policy: same-origin`, `Cross-Origin-Resource-Policy: same-origin`,
   `X-Robots-Tag: noindex, nofollow`. Under `/api/admin/`, also `Cache-Control: no-store`.
4. **Origin check** on `POST`/`DELETE`: if an `Origin` header is present and its host:port differs from `r.Host`,
   answer 403 `forbidden`. A missing Origin is allowed (curl, e2e).
5. Route mux: `/api/admin/v1/...` explicit routes. Anything else under `/api/` → JSON 404. `/` → static SPA
   (or JSON 404 when `CATAN_ADMIN_WEB_DIR` is empty).
6. `requireAdmin` (all admin routes except `POST /session`) → 401 `unauthenticated` if the token is missing,
   unknown, expired or idle.
7. Per-session limits: reads 20 req/s burst 60; writes (`POST` moderation/quarantine) 1 req/s burst 10 → 429
   `rate_limited`.
8. Body: JSON ≤ 16 KiB, unknown fields rejected, single value (same `decodeJSON` rules). Empty body accepted as `{}`
   on routes whose body is optional.

### 4.4 Config surface (new env vars; Track A implements, integration run adds them to DEPLOYMENT.md §1)

| Variable | Default | Rules |
|---|---|---|
| `CATAN_ADMIN_ADDR` | *(empty)* | Empty = admin **off**: no listener, no sampler change, nothing reachable. `host:port` or `:port`. Must not use the same port as `CATAN_HTTP_ADDR`. |
| `CATAN_ADMIN_PASSWORD_HASH` | *(empty)* | bcrypt hash (`$2a$`/`$2b$`/`$2y$`). Parsed at startup (`bcrypt.Cost`). In production the cost must be **≥ 12**. Generate with `catan-server -admin-hash`. Never echoed in errors. |
| `CATAN_ADMIN_PASSWORD_HASH_FILE` | *(empty)* | File holding the hash (secret mount). Mutually exclusive with the variable (same `secret()` helper as the DSN). |
| `CATAN_ADMIN_PASSWORD` | *(empty)* | Plaintext, **development only**: startup error unless `CATAN_ENV=development`. At least 12 characters. Mutually exclusive with the hash. |
| `CATAN_ADMIN_ALLOWED_CIDRS` | `127.0.0.0/8,::1/128` | Comma list of CIDRs for the TCP peer. `/0` rejected ("would allow every client"). Invalid CIDR rejected. |
| `CATAN_ADMIN_SESSION_TTL` | `8h` | 15m–24h. |
| `CATAN_ADMIN_IDLE_TIMEOUT` | `30m` | 5m–4h and ≤ session TTL. |
| `CATAN_ADMIN_WEB_DIR` | *(empty)* | Built admin SPA (`dist/admin`). Empty = API only. |

Validation (fail-closed, all errors reported together, as `config.Load` does today):
- `ADMIN_ADDR` set and no credential → error "CATAN_ADMIN_ADDR requires CATAN_ADMIN_PASSWORD_HASH (or
  CATAN_ADMIN_PASSWORD in development)".
- A credential (any of the three) without `ADMIN_ADDR` → error "admin credential set but CATAN_ADMIN_ADDR is empty".
  A contradictory config is a mistake, not something to silently ignore.
- `CATAN_ADMIN_PASSWORD` with `CATAN_ENV=production` → error. Hash plus plaintext together → error.
- Production and hash cost < 12 → error. Unparseable hash → error (the value is never printed).
- The admin vars are ignored only when all of them are empty.

The startup log has one line: `admin listener enabled addr=… allowed_cidrs=… web=true|false`. In development with
the plaintext password it adds a `warn`: "ADMIN DEV PASSWORD IN USE: never expose this server".

`catan-server -admin-hash` reads one line from stdin (the password), requires ≥ 16 characters, prints
`bcrypt.GenerateFromPassword(pw, 12)`, and exits 0. It never echoes the password.

### 4.5 Dev-login interaction
- Dev login (`CATAN_AUTH_DEV_LOGIN`) is unrelated to admin access. Dev users are *players* and never admins.
- `make dev` (integration run) adds `CATAN_ADMIN_ADDR=127.0.0.1:8081 CATAN_ADMIN_PASSWORD=harbourmaster-dev
  CATAN_ADMIN_WEB_DIR=./dist/admin`. This is legal only because `make dev` already sets `CATAN_ENV=development`.
- The e2e bootstrap (Track C) generates a random 24-char password per run and starts the server with
  `CATAN_ADMIN_ADDR=127.0.0.1:<free port>` and `CATAN_ADMIN_PASSWORD=<it>`.
- Production cannot be weakened by any of this. The plaintext path is a startup error outside development, and
  the admin is off unless `CATAN_ADMIN_ADDR` is set.

### 4.6 Threat model additions (integration run appends to SECURITY.md §1/§3)

| Asset | Threat | Control |
|---|---|---|
| Admin access | Exposure through the ingress | Separate listener. Caddy proxies only `app:8080`. The public mux 404s `/api/admin/*`. |
| Admin credential | Brute force | bcrypt cost ≥ 12, per-IP 5/min, global lockout 20/15 min, ≥ 16-char generated passwords, peer CIDR allowlist |
| Admin session | Theft via XSS | CSP without inline or eval, `textContent`-only rendering, `sessionStorage` (tab-scoped), 30 min idle, 8 h absolute |
| Admin session | CSRF | No cookies (bearer only). Origin check on writes as a second layer. |
| Hidden game info | Operator (also a player) peeking at live hands or the deck | Admin never reads `init_json`. Narrow public structs from `state_json`. Full VP only at `game_over`. |
| Player privacy | Leaking identities | No `google_sub`, no session hashes, no password hashes in any response. Room passwords → `has_password` bool only. |
| Availability | Heavy analytics stalling the game | Read-only handle, 2 conns, 5 s timeout, caps, 60 s cache, single-flight |
| Accountability | Silent moderation | `admin_audit` row in the same transaction as the change, append-only (no API to edit or delete) |

## 5. Persistence

### 5.1 Migration `0002_admin.sql` (both dialects, identical object names; Track A)

SQLite (`backend/internal/store/migrations/sqlite/0002_admin.sql`):
```sql
-- Admin backend (docs/ADMIN-DESIGN.md §5). Keep in step with postgres/0002_admin.sql.
ALTER TABLE users ADD COLUMN banned_at INTEGER;
ALTER TABLE users ADD COLUMN ban_reason TEXT;
ALTER TABLE users ADD COLUMN last_login_at INTEGER;

CREATE INDEX users_created_at ON users (created_at);
CREATE INDEX sessions_user ON sessions (user_id);
CREATE INDEX rooms_created_at ON rooms (created_at);
CREATE INDEX room_seats_user ON room_seats (user_id);
CREATE INDEX room_seats_joined_at ON room_seats (joined_at);
CREATE INDEX games_started_at ON games (started_at);
CREATE INDEX games_finished_at ON games (finished_at);
CREATE INDEX game_actions_created_at ON game_actions (created_at);

CREATE TABLE admin_audit (
  id           INTEGER PRIMARY KEY,
  at           INTEGER NOT NULL,
  action       TEXT    NOT NULL,
  target_type  TEXT    NOT NULL CHECK (target_type IN ('user', 'room', 'session', 'system')),
  target_id    TEXT,
  outcome      TEXT    NOT NULL CHECK (outcome IN ('ok', 'denied', 'error')),
  ip           TEXT    NOT NULL,
  session_id8  TEXT,
  detail_json  TEXT    NOT NULL DEFAULT '{}'
);
CREATE INDEX admin_audit_at ON admin_audit (at);
CREATE INDEX admin_audit_target ON admin_audit (target_type, target_id);

CREATE TABLE ops_samples (
  at            INTEGER PRIMARY KEY,
  online        INTEGER NOT NULL,
  rooms_open    INTEGER NOT NULL,
  rooms_playing INTEGER NOT NULL
);
```
PostgreSQL (`.../postgres/0002_admin.sql`): identical, except `BIGINT` for `banned_at`, `last_login_at`, `at`
columns, and `admin_audit.id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY`. `ops_samples.at BIGINT
PRIMARY KEY`. `TestMigrationParity` must pass unchanged.

Notes:
- `ALTER TABLE … ADD COLUMN` with a nullable column without a default is instant on both engines. The new indexes
  are built once at startup: seconds at most at A3 volume.
- `admin_audit.detail_json` is a JSON object ≤ 2 KiB, built by the server from fixed keys only: `reason`,
  `old_nickname`, `new_nickname`, `room_number`, `room_effect`, `sessions_revoked`, `game_id`. It never holds a
  password, token or hash.
- Retention: `ops_samples` rows older than 400 days are deleted by the sampler. `admin_audit` is kept forever
  (small).

### 5.2 Store API additions (main handle, `*store.Store`; Track A)
- `store.User` gains `BannedAt *time.Time` (scanned in `userCols`; `SessionUser` adds `AND u.banned_at IS NULL`).
- `TouchLogin(ctx, userID, now)`: `UPDATE users SET last_login_at = ? WHERE id = ?`. Called by `auth.Service`
  after a successful session creation.
- `BanUser(ctx, id, reason, audit AuditEntry) (changed bool, sessionsRevoked int, err)`: one transaction.
  `UPDATE users SET banned_at=?, ban_reason=?, updated_at=? WHERE id=? AND banned_at IS NULL`. If 0 rows: return
  `ErrNotFound` if the user is missing, else `changed=false` (sessions are still deleted, the audit is still
  written with `detail.changed=false`). Then `DELETE FROM sessions WHERE user_id=?`, `INSERT INTO admin_audit …`.
- `UnbanUser(ctx, id, audit)`: the mirror. Sets both fields `NULL`.
- `RevokeUserSessions(ctx, id, audit) (n int, err)`.
- `ResetNickname(ctx, id, nickname, audit) (old string, err)`.
- `AppendAudit(ctx, AuditEntry)`, `ListAudit(ctx, AuditFilter, limit, offset)`.
- `InsertOpsSample(ctx, at, online, open, playing)`, `DeleteOpsSamplesBefore(ctx, t)`.

### 5.3 Analytics handle (`store.OpenAnalytics(ctx, Options) (*Analytics, error)`; Track A)
- SQLite: `sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=busy_timeout(5000)&_pragma=query_only(1)")`,
  `SetMaxOpenConns(2)`. WAL lets these readers run alongside the single writer, and the game's connection is
  never borrowed.
- PostgreSQL: a second `sql.DB` from the same DSN, `SetMaxOpenConns(2)`. Every report runs in
  `BeginTx(ctx, &sql.TxOptions{ReadOnly: true})`.
- It reuses the `conn`/`dialect` rebinding. It never runs migrations (opened after `store.Open`).
- Every call gets `context.WithTimeout(ctx, 5s)`. A timeout → 503 `unavailable` "report took too long; narrow the
  range".
- Row caps (constants, overridable in tests): action scans **1 000 000 rows**, game scans **20 000 games**, state
  decode **20 000 games**. Hitting a cap stops the scan and sets `truncated: true` and `scanned: n`. Scans read
  **newest first** (`ORDER BY … DESC`) so a truncated answer covers the most recent data.
- All methods are listed with their SQL in §7.

### 5.4 Ops sampler (going-forward history)
In `housekeeping` (`cmd/catan-server`), every **5 minutes**, regardless of whether the admin is enabled (so the
history exists when it is turned on): `InsertOpsSample(now truncated to the minute, hub.Count(), open, playing)`
with `open/playing` from `room.Manager.AdminCounts()`. Then `DeleteOpsSamplesBefore(now-400d)`. Errors are a `warn`
log only. Cost: 288 tiny rows/day.

## 6. Data inventory: what exists, what we use, what is missing

### 6.1 Sources (verified against `data/dev.db` and the migrations)

| Table / field | Holds | Used for |
|---|---|---|
| `users.created_at`, `games_played/wins/losses`, `gender`, `google_sub IS NOT NULL` | account age, lifetime record, identity kind | new users/day, leaderboard, user list, kind/gender split |
| `sessions(user_id, created_at, expires_at)` | live sessions (expired ones purged hourly) | "active sessions" per user. **Not** history. |
| `rooms(number, owner_id, status, password_hash, max_players, max_rounds, created_at, updated_at)` | every room ever | rooms created/day, history, max_rounds setting split |
| `room_seats(room_id, seat, kind, user_id, bot_name, left_game, joined_at)` | seats of rooms. Lobby leavers' rows are **deleted** (`RemoveSeat`) | players seated/day, humans vs bots per game, leavers, user's games |
| `games(room_id, status, winner_seat, started_at, finished_at, version)` | one per started room | started/finished/abandoned, duration, winner seat, action count |
| `games.state_json` (public subset) | `phase`, `round`, `turn_order`, `config{players,max_rounds}`, `winner`, `longest_route`, `largest_army`, per player `knights`, `route_length`, `buildings[].seat/kind` | rounds, end reason (round cap), turn position of the winner, awards, final VP (finished only, via engine view) |
| `game_actions(game_id, version, seat, actor, action_json, created_at)` | every applied action. `action_json` is the **engine** form: `{"type","seat",…}` with `omitempty` | dice, economy, actor mix, timeouts, fallbacks |

Engine action JSON as stored (not the wire form): `roll {"dice":[a,b]}`, `bank_trade {"give_one","get_one"}`,
`discard {"cards":{res:n}}`, `play_monopoly {"resource"}`, `play_invention {"a","b"}`,
`propose_trade {"give","get"}`, `respond_trade {"response"}`, `confirm_trade {"target"}`, `move_robber {"hex",
"victim","steal_index"}`, plus `place_settlement`, `place_road`, `build_road`, `build_settlement`, `build_city`,
`buy_dev_card`, `play_knight`, `play_road_building`, `cancel_trade`, `end_turn`. The key order is fixed by the Go
struct, so `type` is always first: the prefix filter `LIKE '{"type":"roll",%'` is exact.
**Decode rule:** fields equal to their zero value are omitted (`hex:0`, `victim:0`, `steal_index:0`), so never infer
"absent" from a missing key.

### 6.2 What each analytic needs vs what history supports

| Analytic | Supported for past data? | Notes |
|---|---|---|
| New users, rooms, games per day | Yes | indexed `created_at` / `started_at` |
| Players seated per day ("active players" proxy) | Yes, as a proxy | Humans who took a seat that day. Lobby leavers vanish (rows deleted), so it slightly under-counts. Labelled "Players seated". |
| Concurrency over time | **No** → `ops_samples` from now on | The UI shows "sampling since <first sample>" |
| Last seen / last login | **No** → `users.last_login_at` from now on | Logins last 30 days per session, so it is "last sign-in", not "last seen" |
| Game duration, rounds, end reason, table size | Yes | `state_json` decode for rounds and end reason |
| Dice fairness | Yes | `roll` actions |
| Win balance (bot vs human, turn position) | Yes | `winner_seat` + `room_seats.kind` + `state_json.turn_order` |
| Resource economy | Partly | Counts of bank trades (rate 4:1/3:1/2:1 **not recorded**), discards, monopoly/invention picks, builds, player trade funnel. Production per resource needs a replay → future. |
| Robber steals | **No** | The `victim`/`steal_index` zero-omission makes steals ambiguous. Only robber moves are counted. |
| Bot impact / AFK | Yes | `actor` = human/bot/timeout/fallback, `left_game` |
| Room close reason (idle vs owner left) | **No** | Not persisted. Future `rooms.close_reason`. |
| Turn clock picks | Not used | Stored only in `init_json`, which is off-limits (D7) |
| Client versions, devices, geography | **No** | Never recorded (by design for geo) |

### 6.3 New logging introduced by v1
`users.last_login_at`, `ops_samples`, `admin_audit` (§5). Nothing else: the game server's hot path gets no new
writes (`TouchLogin` happens once per login, not per request).

## 7. Features

Conventions for every SQL sketch below: portable SQL, `?` placeholders (rebound for PostgreSQL), no string building
except whitelisted constant fragments, and all run on the **analytics handle** unless marked *(main)*.
`[a, b)` = `?` params `rangeStart`, `rangeEnd` (unix seconds). `off` = `tz_offset * 60`. Day bucket expression:
`(col + ?) / 86400`, integer division on both engines, turned into `YYYY-MM-DD` in Go. Every day in the range is
present in the output, **zero-filled in Go**.

### 7.1 Dashboard (`GET /api/admin/v1/overview?tz_offset=`)

"Today" = the local day of `tz_offset` containing now. "Yesterday" = the day before (for deltas). Cached 10 s,
except `live`, which is always fresh (in memory, no DB).

| # | Widget | Shows | Source |
|---|---|---|---|
| W1 | **Online now** (hero) | `live.online_players` + 24 h concurrency sparkline + live pulse | `hub.Count()`. Sparkline: `SELECT at, online, rooms_open, rooms_playing FROM ops_samples WHERE at >= ? ORDER BY at` (≤ 288 rows) |
| W2 | Tables in play | `live.rooms_playing` / `rooms_open`, humans vs bots seated | `room.Manager.AdminCounts()` (in memory) |
| W3 | Players seated today | `today.players_seated` + delta vs yesterday | `SELECT COUNT(DISTINCT user_id) FROM room_seats WHERE kind = 'human' AND joined_at >= ? AND joined_at < ?` |
| W4 | Games finished today | `today.games_finished` + delta | `SELECT COUNT(*) FROM games WHERE status = 'finished' AND finished_at >= ? AND finished_at < ?` |
| W5 | New players today | `today.new_users` + delta | `SELECT COUNT(*) FROM users WHERE created_at >= ? AND created_at < ?` |
| W6 | Games started today | `today.games_started` + delta | `SELECT COUNT(*) FROM games WHERE started_at >= ? AND started_at < ?` |
| W7 | Abandoned today | `today.games_abandoned` (danger tint if > 0) | `SELECT COUNT(*) FROM games WHERE status = 'abandoned' AND finished_at >= ? AND finished_at < ?` |
| W8 | Games per day, 14 days | area chart: started (sea) vs finished (gold) | `SELECT (started_at + ?) / 86400, status, COUNT(*) FROM games WHERE started_at >= ? AND started_at < ? GROUP BY 1, 2` |
| W9 | Health | status badge, DB ping ms, uptime, goroutines, heap, fallbacks 24 h, abandoned 24 h | `store.Ping` timed, `runtime`, `SELECT COUNT(*) FROM game_actions WHERE actor = 'fallback' AND created_at >= ?`, `SELECT COUNT(*) FROM games WHERE status = 'abandoned' AND finished_at >= ?` |
| W10 | Live tables (≤ 6) | room number, status, seat chips with online dots, round | `room.Manager.AdminSnapshot()` (first 6 by `updated_at` desc) |
| W11 | Recent games (8) | room, players, winner, duration, status | §7.4 games list query, `LIMIT 8` |
| W12 | New players, 14 days | bar chart | `SELECT (created_at + ?) / 86400, COUNT(*) FROM users WHERE created_at >= ? AND created_at < ? GROUP BY 1` |
| W13 | Totals + recent admin activity | users, banned, finished, abandoned, actions; last 6 audit entries | `SELECT COUNT(*), SUM(CASE WHEN banned_at IS NOT NULL THEN 1 ELSE 0 END) FROM users`; `SELECT status, COUNT(*) FROM games GROUP BY status`; `SELECT COUNT(*) FROM game_actions`; `ListAudit(limit 6)` |

The 14-day series also carries `new_users` and `players_seated`, so W8 and W12 share one array.
Health `status`: `"degraded"` if `db_ping_ms > 200` or `fallbacks_24h >= 5`, else `"ok"`.

### 7.2 Analytics (`GET /api/admin/v1/analytics/{report}?from&to&tz_offset`)

Range semantics: **game-level** reports (games, wins) take games whose `started_at` is in `[a,b)`.
**Action-level** reports (dice, economy, actors) take actions whose `created_at` is in `[a,b)`. The activity
report buckets each source by its own timestamp. Each report is cached 60 s per `(report, from, to, tz_offset)`,
with single-flight. The response carries `generated_at` and `cache_age_seconds`.

**R1 Activity** (`activity`)

| Chart | Type | SQL sketch |
|---|---|---|
| Totals strip | 6 stat tiles | sums of the series below, plus `returning_players` |
| New users vs players seated per day | dual line + area | `SELECT (created_at + ?)/86400, COUNT(*) FROM users WHERE created_at >= ? AND created_at < ? GROUP BY 1`; `SELECT (joined_at + ?)/86400, COUNT(DISTINCT user_id) FROM room_seats WHERE kind = 'human' AND joined_at >= ? AND joined_at < ? GROUP BY 1` |
| Rooms and games per day | stacked bars (finished/abandoned/playing) + line (rooms created) | `SELECT (started_at + ?)/86400, status, COUNT(*) FROM games WHERE started_at >= ? AND started_at < ? GROUP BY 1, 2`; `SELECT (created_at + ?)/86400, COUNT(*) FROM rooms WHERE created_at >= ? AND created_at < ? GROUP BY 1` |
| Concurrency | area (online) + line (rooms playing) | `SELECT at, online, rooms_open, rooms_playing FROM ops_samples WHERE at >= ? AND at < ? ORDER BY at`, downsampled in Go to ≤ 500 points by taking the **max** per bucket |
| Returning players | tile | `SELECT COUNT(DISTINCT rs.user_id) FROM room_seats rs JOIN users u ON u.id = rs.user_id WHERE rs.kind = 'human' AND rs.joined_at >= ? AND rs.joined_at < ? AND u.created_at < ?` |

**R2 Games** (`games`). One scan: `SELECT g.id, g.status, g.winner_seat, g.started_at, g.finished_at, g.version,
r.max_players, r.max_rounds, g.state_json FROM games g JOIN rooms r ON r.id = g.room_id WHERE g.started_at >= ? AND
g.started_at < ? ORDER BY g.started_at DESC` (cap 20 000), plus the seat aggregate `SELECT rs.room_id,
SUM(CASE WHEN rs.kind = 'human' THEN 1 ELSE 0 END), COUNT(*), SUM(rs.left_game) FROM room_seats rs JOIN games g ON
g.room_id = rs.room_id WHERE g.started_at >= ? AND g.started_at < ? GROUP BY rs.room_id`. `state_json` is decoded
into `struct{ Phase string; Round int; Config struct{Players, MaxRounds int}; Winner *int; TurnOrder []int }` only.

| Chart | Type | Definition |
|---|---|---|
| Outcomes | donut | finished / abandoned / playing counts |
| Duration (finished) | histogram, 7 buckets | minutes `[0,10) [10,20) [20,30) [30,45) [45,60) [60,90) [90,∞)`, plus `median`, `p90`, `mean` (seconds) |
| Rounds (finished) | histogram, 6 buckets | `1–10, 11–20, 21–30, 31–40, 41–60, 61–100`, plus `median`, `mean` |
| End reason (finished) | donut | `round_cap` if `round >= config.max_rounds`, else `victory` |
| Table size | 2 bars | `config.players` 3 vs 4 |
| Humans per game | 4 bars | humans 1–4 from the seat aggregate |
| Max-rounds setting | bars (top 6 values) | `rooms.max_rounds` |
| Leavers | tile | `left_game` sum / human seats |

**R3 Dice** (`dice`). `SELECT ga.actor, ga.action_json FROM game_actions ga WHERE ga.created_at >= ? AND
ga.created_at < ? AND ga.action_json LIKE ? ORDER BY ga.created_at DESC` with param `{"type":"roll",%` (cap 1 M).
Each row is decoded into `struct{ Type string; Dice [2]int }`. A row that does not decode, or a face outside 1..6,
counts as `skipped`.

| Chart | Type | Definition |
|---|---|---|
| Sum distribution | bars 2..12 + **expected** overlay (dotted line/markers) | `expected(s) = rolls * ways(s)/36` |
| Face distribution | bars 1..6 + expected line | each roll contributes 2 faces. `expected = 2 * rolls / 6` |
| Fairness verdict | badge + 2 gauges | χ² for sums (df 10, crit .05 = 18.307, .01 = 23.209) and faces (df 5, crit .05 = 11.070, .01 = 15.086). `insufficient_data` if rolls < 180. `suspicious` if either χ² > crit .01. `watch` if either > crit .05. Else `ok`. |
| Sevens | tile | observed, expected (rolls/6), rate |
| Who rolled | stacked bar | counts by `actor` |

**R4 Wins** (`wins`). Same game scan as R2 restricted to `status = 'finished' AND winner_seat IS NOT NULL`, plus
seats `SELECT rs.room_id, rs.seat, rs.kind, rs.user_id, u.nickname FROM room_seats rs JOIN games g ON g.room_id =
rs.room_id LEFT JOIN users u ON u.id = rs.user_id WHERE g.status = 'finished' AND g.started_at >= ? AND
g.started_at < ?`.

| Chart | Type | Definition |
|---|---|---|
| Winner kind | donut | kind of the winner seat: human / bot |
| Seat win rates | 2 tiles | human seats' wins / human seats; bot seats' wins / bot seats (finished games) |
| Win rate by turn position | 4 bars | position = index of `winner_seat` in `state_json.turn_order` (1st..4th); `rate = wins / games where that position exists` |
| Bots vs humans by table mix | grouped bars | per humans-in-game 1..4: games, human wins, bot wins |
| Round-cap wins | tile | finished games ending by round cap |
| Top players (range) | leaderboard (10) | wins per user in the range from winner seats; tie → more games, then lower id |

**R5 Economy** (`economy`). `SELECT ga.action_json FROM game_actions ga WHERE ga.created_at >= ? AND
ga.created_at < ? ORDER BY ga.created_at DESC` (cap 1 M), decoded into
`struct{ Type string; Resource, A, B, GiveOne, GetOne string; Give, Get, Cards map[string]int; Response string }`.
Resource order everywhere: `brick, lumber, wool, grain, ore`. Unknown resource names count under `skipped`.

| Chart | Type | Definition |
|---|---|---|
| Builds | 4 tiles | `build_road`, `build_settlement`, `build_city`, `buy_dev_card` counts (setup `place_*` reported separately) |
| Bank trades | 5×5 heat matrix | rows = `give_one`, cols = `get_one` |
| Discards | resource bars | sum of `cards` per resource, plus discard events count |
| Dev cards played | donut | `play_knight`, `play_road_building`, `play_monopoly`, `play_invention` |
| Monopoly / invention picks | 2 resource bar charts | `resource`; `a` and `b` each +1 |
| Player trade funnel | funnel bars | proposed (`propose_trade`) → responses by `response` (`accept`/`reject`/`counter`/`other`) → confirmed (`confirm_trade`), cancelled (`cancel_trade`), `acceptance_rate = confirmed / proposed` (0 if none) |
| Robber moves | tile | `move_robber` count |

**R6 Bots & pace** (`actors`). `SELECT (created_at + ?)/86400, actor, COUNT(*) FROM game_actions WHERE created_at
>= ? AND created_at < ? GROUP BY 1, 2`; fallback games: `SELECT ga.game_id, r.number, g.started_at, COUNT(*) FROM
game_actions ga JOIN games g ON g.id = ga.game_id JOIN rooms r ON r.id = g.room_id WHERE ga.actor = 'fallback' AND
ga.created_at >= ? AND ga.created_at < ? GROUP BY ga.game_id, r.number, g.started_at ORDER BY 4 DESC LIMIT 10`;
seat mix: `SELECT kind, COUNT(*) FROM room_seats rs JOIN games g ON g.room_id = rs.room_id WHERE g.started_at >= ?
AND g.started_at < ? GROUP BY kind`; games in range: `SELECT COUNT(*), SUM(version) FROM games WHERE started_at >= ?
AND started_at < ?`.

| Chart | Type | Definition |
|---|---|---|
| Actions by actor per day | stacked area (human gold, bot teal, timeout amber, fallback red) | from the first query |
| Timeout share | tile + mini donut | `timeout / (human + timeout)`. Share of human-seat moves the clock made. |
| Watchdog fallbacks | tile (danger if > 0) + table of top 10 games | second query |
| Seats | tile | human seats vs bot seats |
| Actions per game | tile | `SUM(version) / COUNT(*)` |

### 7.3 User management

**List** (`GET /users`), *(analytics handle)*:
```sql
SELECT u.id, u.nickname, u.gender, CASE WHEN u.google_sub IS NOT NULL THEN 'google' ELSE 'dev' END,
       u.games_played, u.wins, u.losses, u.created_at, u.last_login_at, u.banned_at
FROM users u
WHERE (? = '' OR LOWER(u.nickname) LIKE ? ESCAPE '\' OR u.id = ?)
  AND (? = 'all' OR (? = 'banned' AND u.banned_at IS NOT NULL) OR (? = 'active' AND u.banned_at IS NULL))
  AND (? = 'all' OR (? = 'google' AND u.google_sub IS NOT NULL) OR (? = 'dev' AND u.google_sub IS NULL))
ORDER BY <whitelisted column> <ASC|DESC>, u.id <same direction>
LIMIT ? OFFSET ?
```
plus the same `WHERE` with `SELECT COUNT(*)` for `total`.
- `q`: trimmed, 0–40 runes, no control characters. The LIKE pattern is `%` + escape(`\`→`\\`, `%`→`\%`, `_`→`\_`)
  + `%` on the **lowercased** query. A `q` of the form `123` or `#123` also matches `u.id = 123`; otherwise the id
  param is `-1`. SQLite `LOWER` folds ASCII only, which is acceptable: CJK has no case.
- `sort` whitelist → fragment: `id`→`u.id`, `created_at`→`u.created_at`, `last_login_at`→`u.last_login_at`,
  `nickname`→`u.nickname`, `games`→`u.games_played`, `wins`→`u.wins`,
  `win_rate`→`CASE WHEN u.games_played = 0 THEN 0 ELSE u.wins * 1.0 / u.games_played END`. `order` ∈ `asc|desc` →
  `ASC|DESC`. Default `created_at desc`. Anything else → 400.
- NULL `last_login_at` sorts last in both directions: the fragment is
  `CASE WHEN u.last_login_at IS NULL THEN 1 ELSE 0 END, u.last_login_at`.
- `online` and `in_room` come from memory (`hub.Connected(id)`, `rooms.UserRoomNumber(id)`) per returned row.

**Detail** (`GET /users/{id}`): the row above plus `updated_at`, `ban_reason`;
`sessions_active = SELECT COUNT(*) FROM sessions WHERE user_id = ? AND expires_at > ?`;
recent games:
```sql
SELECT g.id, r.number, g.status, g.winner_seat, g.started_at, g.finished_at, rs.seat, rs.left_game
FROM room_seats rs JOIN games g ON g.room_id = rs.room_id JOIN rooms r ON r.id = rs.room_id
WHERE rs.user_id = ? AND rs.kind = 'human' ORDER BY g.started_at DESC LIMIT 20
```
`outcome`: `playing` if the game status is playing, `abandoned` if abandoned, `left` if `left_game = 1` (and
finished), `won` if `winner_seat = seat`, else `lost`. Action mix:
```sql
SELECT ga.actor, COUNT(*) FROM game_actions ga JOIN games g ON g.id = ga.game_id
JOIN room_seats rs ON rs.room_id = g.room_id AND rs.seat = ga.seat
WHERE rs.user_id = ? AND rs.kind = 'human' GROUP BY ga.actor
```
(`bot` here means moves the bot made for the seat after the human left). Audit: `ListAudit(target_type='user',
target_id=id, limit 20)`.

**Actions** (all *(main)* writes, each audited in the same transaction, each answering `AdminModerationResult`):

| Action | Route | Exact semantics |
|---|---|---|
| **Ban** | `POST /users/{id}/ban {reason}` | 1) `reason`: trimmed, 1–200 runes, no control characters. 2) `BanUser` tx: set `banned_at=now`, `ban_reason`, delete **all** sessions, audit `ban`. Already banned → `changed=false`, original ban kept, sessions still purged. 3) `hub.Disconnect(id)`: the WebSocket closes and a reconnect fails with 401. 4) If `rooms.UserRoomNumber(id)` is set → `rooms.Leave(ctx, id, number)`, the exact player leave: **lobby, not owner** → seat removed (`room_effect: seat_removed`); **lobby, owner** → room closed for everyone with reason `owner_left` (`room_closed`); **running game** → seat bot-played for good, `left_game = 1`, owner role passes on, the loss is recorded at game end (GAME-RULES §10) (`seat_to_bot`); if they were the last human the game is abandoned (`room_closed`). A failure of step 4 is logged at error and reported as `room_effect: "error"`; the ban itself stands. 5) From then on: `SessionUser` excludes banned users (401 everywhere, WS included), and `LoginGoogle`/`LoginDev` return `auth.ErrBanned` **before** a session is created → HTTP 403 `forbidden`, message `account suspended`. Records and history are unchanged. Race: one request that passed `requireAuth` before the ban may still complete; nothing after the ban response does. |
| **Unban** | `POST /users/{id}/unban {reason?}` | Clears `banned_at` and `ban_reason`, audit `unban` (with optional note ≤ 200 runes). No sessions are restored: the user signs in again. Not banned → `changed=false`. |
| **Revoke sessions** | `POST /users/{id}/revoke-sessions` | Deletes every session and disconnects the socket. The seat and room are untouched: a running game's clocks auto-play until they sign in again. Audit `revoke_sessions` with the count. |
| **Remove from room** | `POST /users/{id}/remove-from-room` | `rooms.Leave` with player semantics (same effects as ban step 4), not banned. Not in a room → 200 with `changed=false`, `room_effect: none` (idempotent, never 409). Audit `remove_from_room`. |
| **Reset nickname** | `POST /users/{id}/reset-nickname` | `nickname = "Player " + id` (valid per `ValidateNickname`, ≤ 20 runes for ids < 10¹³), `updated_at=now`, then `rooms.ProfileChanged(id, nick)` so tables update at once. Audit `reset_nickname` with old and new. |

### 7.4 Rooms & games

**Live tables** (`GET /rooms/live`): `room.Manager.AdminSnapshot(ctx)` visits every actor with `a.call` (5 s
bound) and copies **public** fields only: number, status, `PasswordHash != ""` → `has_password`, max players and
rounds, owner id and nickname, created/updated, seats (kind, user id, nickname, bot name, `left_game`, online via
`hub.Connected`), and for a running game `phase`, `round`, `current_seat`, `version`, `public_vp` per seat (from
`game.ViewFor(state, anySeat).Players[i].PublicVP`). Hands, dev cards and VP cards are never copied. A test marshals
the snapshot and asserts no `resources`, `dev_cards`, `hand`, `dev_deck` keys. Sorted by `updated_at` desc. Stopped
actors are skipped.

**Quarantine** (`POST /rooms/{number}/quarantine {reason}`): `room.Manager.AdminQuarantine(number, cause)` posts to
the actor, which runs the existing `a.quarantine(cause)`: an open room is closed, a playing game is abandoned
without records, members get `room.closed` with reason `quarantined`, every seat is freed, rows are kept. The number
is not live → 404. `reason` 1–200 runes. Audit `quarantine_room` with `room_number`, `game_id`.

**Games list** (`GET /games?status&from&to&tz_offset&sort&order&limit&offset`):
```sql
SELECT g.id, r.number, g.status, g.winner_seat, g.started_at, g.finished_at, g.version, r.max_players, g.state_json
FROM games g JOIN rooms r ON r.id = g.room_id
WHERE g.started_at >= ? AND g.started_at < ? AND (? = 'all' OR g.status = ?)
ORDER BY <started_at | duration | actions> <ASC|DESC>, g.id <dir> LIMIT ? OFFSET ?
```
`duration` → `COALESCE(g.finished_at, ?) - g.started_at` (param = now). `actions` → `g.version`. Seats load with one
query per listed game (`SELECT rs.seat, rs.kind, rs.user_id, u.nickname, rs.bot_name, rs.left_game FROM room_seats rs
LEFT JOIN users u ON u.id = rs.user_id WHERE rs.room_id = (SELECT room_id FROM games WHERE id = ?) ORDER BY rs.seat`,
≤ 100 per page). `rounds` comes from the narrow `state_json` decode. Default range when `from`/`to` are absent: the
last 30 days.

**Game detail** (`GET /games/{id}`): list fields plus, per seat, `turn_position`, `outcome`, `knights_played`,
`route_length`, `public_vp`, `vp` (**only when status = finished and phase = game_over**, from
`game.ViewFor(state, seat).Players[seat].VP`; else `null`), and actions by actor (`SELECT seat, actor, COUNT(*) FROM
game_actions WHERE game_id = ? GROUP BY seat, actor`). Also: awards (`longest_route`, `largest_army` seats, `-1` →
`null`), `action_types` (`SELECT action_json FROM game_actions WHERE game_id = ?`, decoded type only, ≤ 5 000 rows,
the game's whole log) and dice sums for this game. A playing game gets `public_vp` only. Unknown id → 404.

### 7.5 Audit log (`GET /audit?action&target_type&target_id&limit&offset`)
`SELECT id, at, action, target_type, target_id, outcome, ip, session_id8, detail_json FROM admin_audit WHERE (? = ''
OR action = ?) AND (? = '' OR target_type = ?) AND (? = '' OR target_id = ?) ORDER BY at DESC, id DESC LIMIT ?
OFFSET ?` + `COUNT(*)`. Actions enum: `login_ok`, `login_failed`, `login_locked`, `logout`, `ban`, `unban`,
`revoke_sessions`, `remove_from_room`, `reset_nickname`, `quarantine_room`. Append-only: there is no update or
delete route.

### 7.6 System (`GET /system`)
Build (`debug.ReadBuildInfo`: Go version, `vcs.revision`, `vcs.time`, `vcs.modified`). Process (start time, uptime,
`runtime.NumGoroutine`, `MemStats.HeapAlloc/Sys/NumGC`, `NumCPU`). Database: driver, ping ms (main handle), size
bytes (SQLite: `os.Stat` of the db file + `-wal`; PostgreSQL: `SELECT pg_database_size(current_database())` via a
`dialect.sizeSQL` field, the only dialect-specific statement added), `schema_migrations` names, row counts per
table (`SELECT COUNT(*) FROM <constant table name>` for the 7 fixed tables). Realtime connections. Rooms
open/playing. Sampler (interval 300 s, retention 400 d, last sample). **Effective config, redacted**: `env`,
`http_addr`, `admin_addr`, `google_login_enabled`, `oidc_client_id_count` (the ids themselves are not listed),
`dev_login`, `session_ttl_seconds`, all timers in seconds, `web_dir_set`, `apk {configured, version_name}`,
`trusted_proxies`, `admin_allowed_cidrs`, `admin_session_ttl_seconds`, `admin_idle_timeout_seconds`,
`log_level`, `db_driver`, `db_max_conns`. **Never**: DSN, DB path, password, hash, client ids, tokens. Cached 15 s.

### 7.7 Command palette (frontend only)
⌘K / Ctrl+K anywhere when signed in. Items: every page, every analytics tab, plus "User #id" when the query is
digits or `#digits` (navigates to `#/users/:id`), plus up to 6 user matches from `GET /users?q=…&limit=6`
(debounced 200 ms, min 2 chars), plus "Room 123456" when the query is 6 digits (navigates to `#/rooms?highlight=`).
Arrow keys move, Enter opens, Esc closes, focus is trapped while open.

## 8. API

### 8.1 Conventions
- Prefix **`/api/admin/v1`**, on the **admin listener only**. JSON (`application/json`). Errors are always the
  contract's `{"error":{"code","message"}}` with the existing codes only: `invalid_argument` 400,
  `unauthenticated` 401, `forbidden` 403, `not_found` 404, `rate_limited` 429, `internal` 500, `unavailable` 503.
  Messages are fixed strings (no SQL, no err.Error()).
- Timestamps are RFC 3339 UTC strings (`2026-12-20T13:35:00Z`). Dates are `YYYY-MM-DD` (local to `tz_offset`).
  Durations are integer seconds. Counts are integers. Rates are floats rounded to 4 decimals in Go.
- Arrays are never `null`: an empty list is `[]`. Optional scalars are `null`, not omitted (so the TS types stay
  simple).
- **Range params** (`from`, `to`, `tz_offset`): `tz_offset` is an integer -720..840, default 0. `from`/`to` are
  `YYYY-MM-DD`, inclusive, both or neither. Default: the 30 local days ending today. `from <= to`, span ≤ 366 days,
  `from >= 2020-01-01`, `to <= today + 1 day`. Violations → 400. Computed bounds:
  `a = unix(from 00:00) - tz_offset*60`, `b = unix(to 00:00) + 86400 - tz_offset*60`.
- **Pagination**: `limit` 1–100 (default 25), `offset` 0–10 000 (default 0). Response `{total, limit, offset, …}`.
- Path ids: `{id}` must match `^[1-9][0-9]{0,18}$` and `{number}` must match `^[1-9][0-9]{5}$`, else 404 (no
  existence oracle difference between malformed and unknown).
- Every report response has `range {from, to, tz_offset, days}`, `generated_at`, `cache_age_seconds`, and the scan
  reports have `truncated` + `scanned`.

### 8.2 Endpoint table

| # | Method | Path | Query / body | 200 response | Errors |
|---|---|---|---|---|---|
| 1 | POST | `/session` | `{password}` | `AdminSession` | 400, 401, 403 (peer), 429 |
| 2 | GET | `/session` | – | `AdminSession` (token omitted: `null`) | 401 |
| 3 | DELETE | `/session` | – | 204 | 401 |
| 4 | GET | `/overview` | `tz_offset` | `AdminOverview` | 400, 401, 503 |
| 5 | GET | `/analytics/activity` | range | `AdminActivityReport` | 400, 401, 503 |
| 6 | GET | `/analytics/games` | range | `AdminGamesReport` | 400, 401, 503 |
| 7 | GET | `/analytics/dice` | range | `AdminDiceReport` | 400, 401, 503 |
| 8 | GET | `/analytics/wins` | range | `AdminWinsReport` | 400, 401, 503 |
| 9 | GET | `/analytics/economy` | range | `AdminEconomyReport` | 400, 401, 503 |
| 10 | GET | `/analytics/actors` | range | `AdminActorsReport` | 400, 401, 503 |
| 11 | GET | `/users` | `q, status(all\|active\|banned), kind(all\|google\|dev), sort, order, limit, offset` | `AdminUserList` | 400, 401 |
| 12 | GET | `/users/{id}` | – | `AdminUserDetail` | 401, 404 |
| 13 | POST | `/users/{id}/ban` | `{reason}` | `AdminModerationResult` | 400, 401, 404, 429 |
| 14 | POST | `/users/{id}/unban` | `{reason?}` or empty | `AdminModerationResult` | 400, 401, 404, 429 |
| 15 | POST | `/users/{id}/revoke-sessions` | empty or `{}` | `AdminModerationResult` | 400, 401, 404, 429 |
| 16 | POST | `/users/{id}/remove-from-room` | empty or `{}` | `AdminModerationResult` | 400, 401, 404, 429 |
| 17 | POST | `/users/{id}/reset-nickname` | empty or `{}` | `AdminModerationResult` | 400, 401, 404, 429 |
| 18 | GET | `/rooms/live` | – | `AdminLiveRooms` | 401 |
| 19 | POST | `/rooms/{number}/quarantine` | `{reason}` | `AdminRoomActionResult` | 400, 401, 404, 429 |
| 20 | GET | `/games` | range, `status(all\|playing\|finished\|abandoned)`, `sort(started_at\|duration\|actions)`, `order`, `limit`, `offset` | `AdminGameList` | 400, 401 |
| 21 | GET | `/games/{id}` | – | `AdminGameDetail` | 401, 404 |
| 22 | GET | `/audit` | `action`, `target_type`, `target_id` (≤ 32 chars, `[0-9a-z_]`), `limit`, `offset` | `AdminAuditList` | 400, 401 |
| 23 | GET | `/system` | – | `AdminSystem` | 401 |

Every route above also returns 403 for a peer outside the CIDR allowlist and for a cross-origin write (§4.3).
Public-listener changes: `POST /api/v1/auth/google` and `POST /api/v1/auth/dev` gain **403** `forbidden`
("account suspended") for banned users. Every `/api/admin/*` path on the public listener keeps answering 404, as
today.

### 8.3 Response shapes and examples

These examples are normative. Track A adds each one to `contracts/examples/` (file name in brackets), and Track B
copies them into `admin/src/fixtures/`. Every field shown is required in the schema (nullable where shown as `null`).

**AdminSession** [`AdminSession.json`]
```json
{ "token": "q3Zl0d1nQm9fZ2o2N1pYc3hQcW5yS1N0dVZ3eHl6QUJD", "created_at": "2026-12-20T13:35:00Z",
  "expires_at": "2026-12-20T21:35:00Z", "idle_timeout_seconds": 1800, "ip": "127.0.0.1", "session_id8": "9f2c41aa" }
```

**AdminOverview** [`AdminOverview.json`]
```json
{
  "generated_at": "2026-12-20T13:35:10Z", "tz_offset": 480,
  "live": { "online_players": 7, "rooms_open": 1, "rooms_playing": 2, "humans_seated": 6, "bots_seated": 5 },
  "today": { "date": "2026-12-20", "new_users": 3, "players_seated": 9, "games_started": 5, "games_finished": 3,
             "games_abandoned": 1 },
  "yesterday": { "date": "2026-12-19", "new_users": 1, "players_seated": 12, "games_started": 8,
                 "games_finished": 6, "games_abandoned": 0 },
  "totals": { "users": 34, "banned_users": 1, "games_finished": 20, "games_abandoned": 13, "actions": 5952 },
  "series_14d": [
    { "date": "2026-12-07", "games_started": 0, "games_finished": 0, "new_users": 0, "players_seated": 0 },
    { "date": "2026-12-20", "games_started": 5, "games_finished": 3, "new_users": 3, "players_seated": 9 }
  ],
  "concurrency_24h": [ { "at": "2026-12-20T13:30:00Z", "online": 7, "rooms_open": 1, "rooms_playing": 2 } ],
  "health": { "status": "ok", "uptime_seconds": 86400, "db_ping_ms": 0.4, "goroutines": 41,
              "heap_bytes": 18350080, "fallbacks_24h": 0, "abandoned_24h": 1 },
  "recent_games": [ { "id": 33, "room_number": "482913", "status": "finished",
    "started_at": "2026-12-20T12:01:00Z", "finished_at": "2026-12-20T12:39:20Z", "duration_seconds": 2300,
    "rounds": 21, "players": 4, "humans": 1, "bots": 3, "actions": 289,
    "winner": { "seat": 2, "kind": "bot", "user_id": null, "nickname": null, "bot_name": "Bot 2" } } ],
  "recent_audit": [ { "id": 12, "at": "2026-12-20T13:35:00Z", "action": "login_ok", "target_type": "session",
    "target_id": "9f2c41aa", "outcome": "ok", "ip": "127.0.0.1", "session_id8": "9f2c41aa", "detail": {} } ]
}
```
(`series_14d` always has exactly 14 entries. The example is shortened.)

**AdminDiceReport** [`AdminDiceReport.json`]
```json
{
  "range": { "from": "2026-11-21", "to": "2026-12-20", "tz_offset": 480, "days": 30 },
  "generated_at": "2026-12-20T13:36:00Z", "cache_age_seconds": 0, "truncated": false, "scanned": 1702,
  "rolls": 1702, "skipped": 0,
  "sums": [ { "sum": 2, "observed": 45, "expected": 47.2778 }, { "sum": 7, "observed": 290, "expected": 283.6667 } ],
  "faces": [ { "face": 1, "observed": 571, "expected": 567.3333 } ],
  "sevens": { "observed": 290, "expected": 283.6667, "rate": 0.1704 },
  "chi_square": {
    "sums": { "statistic": 7.1203, "df": 10, "critical_05": 18.307, "critical_01": 23.209 },
    "faces": { "statistic": 3.0411, "df": 5, "critical_05": 11.07, "critical_01": 15.086 } },
  "verdict": "ok",
  "by_actor": { "human": 151, "bot": 1340, "timeout": 211, "fallback": 0 }
}
```
(`sums` always has 11 entries 2..12 and `faces` 6 entries. The example is shortened.)

**AdminActivityReport** [`AdminActivityReport.json`]
```json
{ "range": { "from": "2026-12-19", "to": "2026-12-20", "tz_offset": 480, "days": 2 },
  "generated_at": "2026-12-20T13:36:00Z", "cache_age_seconds": 12,
  "totals": { "new_users": 4, "players_seated": 15, "returning_players": 9, "rooms_created": 15,
              "games_started": 13, "games_finished": 9, "games_abandoned": 1 },
  "days": [
    { "date": "2026-12-19", "new_users": 1, "players_seated": 12, "rooms_created": 9, "games_started": 8,
      "games_finished": 6, "games_abandoned": 0, "games_playing": 0 },
    { "date": "2026-12-20", "new_users": 3, "players_seated": 9, "rooms_created": 6, "games_started": 5,
      "games_finished": 3, "games_abandoned": 1, "games_playing": 1 } ],
  "concurrency": { "sampling_since": "2026-12-20T09:00:00Z",
    "points": [ { "at": "2026-12-20T09:00:00Z", "online": 2, "rooms_open": 0, "rooms_playing": 1 } ] } }
```
(`totals.players_seated` = distinct users over the whole range, not the sum of the days.)

**AdminGamesReport** [`AdminGamesReport.json`]
```json
{ "range": { "from": "2026-11-21", "to": "2026-12-20", "tz_offset": 480, "days": 30 },
  "generated_at": "2026-12-20T13:36:00Z", "cache_age_seconds": 0, "truncated": false, "scanned": 33,
  "outcomes": { "finished": 20, "abandoned": 13, "playing": 0 },
  "duration": { "buckets": [ { "label": "<10m", "from_minutes": 0, "to_minutes": 10, "count": 4 },
      { "label": "90m+", "from_minutes": 90, "to_minutes": null, "count": 1 } ],
    "median_seconds": 1520, "p90_seconds": 4100, "mean_seconds": 1890 },
  "rounds": { "buckets": [ { "label": "1–10", "from": 1, "to": 10, "count": 2 } ], "median": 19, "mean": 21.4 },
  "end_reasons": { "victory": 17, "round_cap": 3 },
  "table_size": [ { "players": 3, "count": 6 }, { "players": 4, "count": 27 } ],
  "humans_per_game": [ { "humans": 1, "count": 25 }, { "humans": 2, "count": 6 }, { "humans": 3, "count": 2 },
                       { "humans": 4, "count": 0 } ],
  "max_rounds_setting": [ { "max_rounds": 60, "count": 18 }, { "max_rounds": 30, "count": 9 } ],
  "leavers": { "human_seats": 43, "left_game": 24, "rate": 0.5581 } }
```
(`duration.buckets` always has 7 entries and `rounds.buckets` 6. Medians are `null` when there are no finished games.)

**AdminWinsReport** [`AdminWinsReport.json`]
```json
{ "range": { "from": "2026-11-21", "to": "2026-12-20", "tz_offset": 480, "days": 30 },
  "generated_at": "2026-12-20T13:36:00Z", "cache_age_seconds": 0, "truncated": false, "scanned": 20,
  "finished_games": 20, "winner_kind": { "human": 4, "bot": 16 },
  "seat_win_rates": { "human": 0.16, "bot": 0.2909 },
  "by_turn_position": [ { "position": 1, "games": 20, "wins": 7, "rate": 0.35 },
    { "position": 2, "games": 20, "wins": 5, "rate": 0.25 }, { "position": 3, "games": 20, "wins": 4, "rate": 0.2 },
    { "position": 4, "games": 17, "wins": 4, "rate": 0.2353 } ],
  "by_humans": [ { "humans": 1, "games": 15, "human_wins": 2, "bot_wins": 13 } ],
  "round_cap_wins": 3,
  "top_players": [ { "user_id": 5, "nickname": "emu_ada", "games": 3, "wins": 2, "win_rate": 0.6667 } ] }
```

**AdminEconomyReport** [`AdminEconomyReport.json`]
```json
{ "range": { "from": "2026-11-21", "to": "2026-12-20", "tz_offset": 480, "days": 30 },
  "generated_at": "2026-12-20T13:36:00Z", "cache_age_seconds": 0, "truncated": false, "scanned": 5952, "skipped": 0,
  "resources": ["brick", "lumber", "wool", "grain", "ore"],
  "builds": { "roads": 417, "settlements": 186, "cities": 127, "dev_cards_bought": 176 },
  "setup": { "settlements": 212, "roads": 209 },
  "dev_cards_played": { "knight": 69, "road_building": 13, "monopoly": 12, "invention": 9 },
  "bank_trades": { "total": 555, "matrix": [[0, 30, 22, 41, 18], [12, 0, 25, 51, 20], [10, 21, 0, 60, 33],
                                             [8, 19, 14, 0, 27], [5, 9, 11, 19, 0]] },
  "discards": { "events": 174, "cards": [120, 98, 143, 131, 110] },
  "monopoly": [3, 2, 1, 4, 2], "invention": [2, 3, 1, 6, 6],
  "player_trades": { "proposed": 32, "responses": { "accept": 4, "reject": 5, "counter": 0, "other": 0 },
                     "confirmed": 0, "cancelled": 29, "acceptance_rate": 0 },
  "robber_moves": 333 }
```
(All per-resource arrays use the `resources` order. `matrix[give][get]`.)

**AdminActorsReport** [`AdminActorsReport.json`]
```json
{ "range": { "from": "2026-12-19", "to": "2026-12-20", "tz_offset": 480, "days": 2 },
  "generated_at": "2026-12-20T13:36:00Z", "cache_age_seconds": 0,
  "totals": { "human": 587, "bot": 4479, "timeout": 886, "fallback": 0 },
  "days": [ { "date": "2026-12-19", "human": 300, "bot": 2100, "timeout": 400, "fallback": 0 },
            { "date": "2026-12-20", "human": 287, "bot": 2379, "timeout": 486, "fallback": 0 } ],
  "timeout_share": 0.6015,
  "fallback_games": [],
  "seats": { "human": 43, "bot": 89 },
  "games": 33, "actions_per_game": 180.36 }
```
(`fallback_games` items: `{ "game_id", "room_number", "started_at", "fallbacks" }`.)

**AdminUserList** [`AdminUserList.json`]
```json
{ "total": 34, "limit": 25, "offset": 0,
  "users": [ { "id": 5, "nickname": "emu_ada", "kind": "dev", "gender": "unspecified",
    "created_at": "2026-12-17T07:38:54Z", "last_login_at": null,
    "stats": { "games_played": 1, "wins": 0, "losses": 1, "win_rate": 0 },
    "status": "active", "online": false, "in_room": null } ] }
```

**AdminUserDetail** [`AdminUserDetail.json`]: an `AdminUserSummary` plus:
```json
{ "id": 6, "nickname": "curl_bob", "kind": "dev", "gender": "unspecified",
  "created_at": "2026-12-17T07:39:18Z", "last_login_at": "2026-12-20T11:02:00Z",
  "stats": { "games_played": 1, "wins": 0, "losses": 1, "win_rate": 0 },
  "status": "banned", "online": false, "in_room": null,
  "updated_at": "2026-12-20T13:40:00Z",
  "ban": { "at": "2026-12-20T13:40:00Z", "reason": "abusive nickname, repeated" },
  "sessions_active": 0,
  "recent_games": [ { "game_id": 4, "room_number": "731902", "status": "finished", "seat": 0, "outcome": "lost",
    "started_at": "2026-12-17T08:59:51Z", "duration_seconds": 7798 } ],
  "action_mix": { "human": 40, "bot": 12, "timeout": 9, "fallback": 0 },
  "audit": [ { "id": 14, "at": "2026-12-20T13:40:00Z", "action": "ban", "target_type": "user", "target_id": "6",
    "outcome": "ok", "ip": "127.0.0.1", "session_id8": "9f2c41aa",
    "detail": { "reason": "abusive nickname, repeated", "sessions_revoked": 1, "room_effect": "none" } } ] }
```

**AdminModerationResult** [`AdminModerationResult.ban.json`, plus `.unban.json`]
```json
{ "user": { "id": 6, "nickname": "curl_bob", "kind": "dev", "gender": "unspecified",
    "created_at": "2026-12-17T07:39:18Z", "last_login_at": "2026-12-20T11:02:00Z",
    "stats": { "games_played": 1, "wins": 0, "losses": 1, "win_rate": 0 },
    "status": "banned", "online": false, "in_room": null },
  "changed": true,
  "effects": { "sessions_revoked": 1, "disconnected": true, "room_number": "482913", "room_effect": "seat_to_bot" } }
```
`room_effect` ∈ `none | seat_removed | room_closed | seat_to_bot | error`.

**AdminRoomActionResult** [`AdminRoomActionResult.json`]
```json
{ "room_number": "482913", "game_id": 34, "effect": "quarantined" }
```

**AdminLiveRooms** [`AdminLiveRooms.json`]
```json
{ "generated_at": "2026-12-20T13:36:00Z",
  "rooms": [ { "number": "482913", "status": "playing", "has_password": true, "max_players": 4, "max_rounds": 60,
    "owner": { "user_id": 30, "nickname": "mira" },
    "created_at": "2026-12-20T13:01:00Z", "updated_at": "2026-12-20T13:35:40Z", "idle_seconds": 20,
    "seats": [ { "seat": 0, "kind": "human", "user_id": 30, "nickname": "mira", "bot_name": null, "online": true,
                 "left_game": false },
               { "seat": 1, "kind": "bot", "user_id": null, "nickname": null, "bot_name": "Bot 1", "online": null,
                 "left_game": false } ],
    "game": { "id": 34, "phase": "main", "round": 7, "current_seat": 1, "version": 96, "public_vp": [3, 4] } } ] }
```
(`game` is `null` for an open room. `public_vp` has one entry per seat in seat order.)

**AdminGameList** [`AdminGameList.json`]: `{ "total", "limit", "offset", "games": [AdminGameSummary] }` where
`AdminGameSummary` is exactly the `recent_games` item of the overview.

**AdminGameDetail** [`AdminGameDetail.json`]
```json
{ "id": 4, "room_number": "731902", "status": "finished", "started_at": "2026-12-17T08:59:51Z",
  "finished_at": "2026-12-17T11:09:49Z", "duration_seconds": 7798, "rounds": 21, "max_rounds": 60, "players": 4,
  "humans": 1, "bots": 3, "actions": 289, "phase": "game_over",
  "winner": { "seat": 2, "kind": "bot", "user_id": null, "nickname": null, "bot_name": "Bot 2" },
  "awards": { "longest_route_seat": 2, "largest_army_seat": null },
  "seats": [ { "seat": 0, "kind": "human", "user_id": 6, "nickname": "curl_bob", "bot_name": null,
    "left_game": false, "turn_position": 4, "outcome": "lost", "vp": 3, "public_vp": 3, "knights_played": 2,
    "route_length": 6, "actions": { "human": 40, "bot": 0, "timeout": 9, "fallback": 0 } } ],
  "dice": { "rolls": 84, "sums": [2, 4, 7, 9, 11, 15, 12, 10, 7, 5, 2] },
  "action_types": { "roll": 84, "end_turn": 84, "bank_trade": 31, "build_road": 22 } }
```
(`dice.sums` is indexed 2..12. `outcome` ∈ `won | lost | left | abandoned | playing` for humans, and the same
minus `left` for bots.)

**AdminAuditList** [`AdminAuditList.json`]: `{ "total", "limit", "offset", "entries": [AdminAuditEntry] }`
(entry shape as in the overview's `recent_audit`).

**AdminSystem** [`AdminSystem.json`]
```json
{ "generated_at": "2026-12-20T13:36:00Z",
  "build": { "go_version": "go1.26.12", "vcs_revision": "8e9c00e", "vcs_time": "2026-12-19T22:10:00Z",
             "vcs_modified": false },
  "process": { "started_at": "2026-12-19T13:36:00Z", "uptime_seconds": 86400, "goroutines": 41,
               "heap_alloc_bytes": 18350080, "sys_bytes": 41943040, "gc_cycles": 212, "num_cpu": 4 },
  "database": { "driver": "sqlite", "ping_ms": 0.3, "size_bytes": 4194304,
                "migrations": ["0001_init.sql", "0002_admin.sql"],
                "tables": { "users": 34, "sessions": 19, "rooms": 34, "games": 33, "game_actions": 5952,
                            "admin_audit": 12, "ops_samples": 48 } },
  "realtime": { "connections": 7 }, "rooms": { "open": 1, "playing": 2 },
  "sampler": { "interval_seconds": 300, "retention_days": 400, "last_sample_at": "2026-12-20T13:35:00Z" },
  "config": { "env": "production", "http_addr": ":8080", "admin_addr": ":8081", "db_driver": "postgres",
    "db_max_conns": 10, "google_login_enabled": true, "oidc_client_id_count": 2, "dev_login": false,
    "session_ttl_seconds": 2592000, "log_level": "info", "web_dir_set": true,
    "apk": { "configured": true, "version_name": "0.2.0" },
    "timers": { "turn_seconds": 60, "setup_seconds": 30, "discard_seconds": 20, "robber_seconds": 20,
                "trade_seconds": 20, "turn_hard_cap_seconds": 180, "anim_grace_ms": 1500, "bot_delay_ms": 800,
                "bot_deadline_ms": 3000 },
    "trusted_proxies": ["172.16.0.0/12"], "admin_allowed_cidrs": ["127.0.0.0/8", "::1/128"],
    "admin_session_ttl_seconds": 28800, "admin_idle_timeout_seconds": 1800 } }
```

### 8.4 OpenAPI changes (Track A, `contracts/openapi.yaml` → **1.2.0**)
- `info.version: 1.2.0`. Description gains one paragraph: "Admin API (`/api/admin/v1`) is served only on the admin
  listener (`CATAN_ADMIN_ADDR`, off by default, docs/ADMIN-DESIGN.md); the public listener answers 404 there.
  Admin routes use `adminBearer`; player sessions are not valid there."
- `tags`: append `admin`. `components.securitySchemes.adminBearer: {type: http, scheme: bearer, description:
  "Admin session token from POST /api/admin/v1/session (admin listener)."}`.
- `paths`: the 23 routes of §8.2, each with `tags: [admin]`, `security: [{adminBearer: []}]` (route 1:
  `security: []`), `operationId` `admin` + PascalCase (`adminLogin`, `adminSessionInfo`, `adminLogout`,
  `adminOverview`, `adminActivityReport`, `adminGamesReport`, `adminDiceReport`, `adminWinsReport`,
  `adminEconomyReport`, `adminActorsReport`, `adminListUsers`, `adminGetUser`, `adminBanUser`, `adminUnbanUser`,
  `adminRevokeSessions`, `adminRemoveFromRoom`, `adminResetNickname`, `adminLiveRooms`, `adminQuarantineRoom`,
  `adminListGames`, `adminGetGame`, `adminListAudit`, `adminSystem`), query params with the bounds of §8.1 (so e2e
  request validation catches out-of-range values in tests), and the error responses of §8.2.
- `components.schemas`: `AdminLoginRequest`, `AdminReasonRequest` (`reason` 1–200 chars, used by ban and
  quarantine), `AdminOptionalReasonRequest`, `AdminSession`, `AdminRange`, `AdminOverview`, `AdminActivityReport`,
  `AdminGamesReport`, `AdminDiceReport`, `AdminWinsReport`, `AdminEconomyReport`, `AdminActorsReport`,
  `AdminUserSummary`, `AdminUserList`, `AdminUserDetail`, `AdminModerationResult`, `AdminRoomActionResult`,
  `AdminLiveRooms`, `AdminGameSummary`, `AdminGameList`, `AdminGameDetail`, `AdminAuditEntry`, `AdminAuditList`,
  `AdminSystem`. All objects `additionalProperties: false` except `AdminAuditEntry.detail` and
  `AdminGameDetail.action_types` (string → integer maps).
- `/api/v1/auth/google` and `/api/v1/auth/dev`: add `"403": { $ref: "#/components/responses/Error" }`.
- Examples per §8.3 in `contracts/examples/Admin*.json`. `contracts_test.go` `TestKeySchemasHaveExamples` gains
  every `Admin*` response schema above. Add one invalid example `invalid/AdminReasonRequest.empty-reason.json` if
  the invalid-examples mechanism applies to request schemas.
- Hidden-information guard: extend `TestHiddenInformationNeverDeclared` so no `Admin*` schema declares
  `resources`, `dev_cards`, `dev_deck`, `hand`, `init_json`, `state_json`, `google_sub`, `token_hash`,
  `password_hash`.

**`contracts/CHANGELOG.md` entry (verbatim, newest first):**
```markdown
## 1.2.0
- Admin API (additive). New `/api/admin/v1/*` routes (tag `admin`, security `adminBearer`) for the operator's
  Harbourmaster: session login/info/logout, overview, six analytics reports (activity, games, dice, wins, economy,
  actors), users (list, detail, ban, unban, revoke sessions, remove from room, reset nickname), live rooms and
  quarantine, games (list, detail), audit log and system info, with their `Admin*` schemas and examples. They are
  served only on the separate admin listener (`CATAN_ADMIN_ADDR`, off by default; docs/ADMIN-DESIGN.md); the public
  listener keeps answering 404 under `/api/admin/`, and player sessions are never valid there. Game clients are
  unaffected.
- `POST /api/v1/auth/google` and `POST /api/v1/auth/dev` gain a 403 `forbidden` response ("account suspended") for
  a banned account. Clients already show unknown errors generically; no new error code, event or enum value.
```

## 9. Backend implementation layout (Track A)

| File | Content |
|---|---|
| `backend/internal/config/config.go` (+ test) | `Admin` sub-struct and validation of §4.4; `Config.AdminEnabled()` |
| `backend/internal/store/migrations/{sqlite,postgres}/0002_admin.sql` | §5.1 |
| `backend/internal/store/users.go` | `BannedAt` in `User`/`userCols`, `SessionUser` excludes banned, `TouchLogin` |
| `backend/internal/store/admin.go` | ban/unban/revoke/reset (main handle), audit, ops samples |
| `backend/internal/store/analytics.go` | `OpenAnalytics`, every read query of §7 returning plain row structs (no JSON decoding here beyond scanning text) |
| `backend/internal/store/*_test.go` | both dialects via `storetest` |
| `backend/internal/auth/service.go` | `ErrBanned`, checks in `LoginGoogle`/`LoginDev`, `TouchLogin` call |
| `backend/internal/room/admin.go` (+ test) | `AdminSnapshot`, `AdminCounts`, `AdminQuarantine`, `UserRoomNumber` |
| `backend/internal/admin/` | `sessions.go` (token store, idle/absolute expiry, max 5, lockout, per-IP limiter), `service.go` (moderation orchestration of §7.3), `reports.go` (pure: zero-fill, buckets, median/p90, χ², verdict, decode structs), `cache.go` (TTL + single-flight, max 64 entries), `system.go` |
| `backend/internal/adminapi/` | `server.go` (`NewHandler(Deps)`, routes of §8.2, middleware of §4.3), `params.go` (range/pagination/sort/q parsing), `respond.go` (same error shape as httpapi), `static.go` (SPA from `CATAN_ADMIN_WEB_DIR`, same no-listing and caching rules as `landing`), handlers per area, `contract_test.go` (validates handler responses against `contracts/openapi.yaml`, like `wire/contract_test.go`) |
| `backend/internal/httpapi/respond.go` | add `{auth.ErrBanned, apiError{403, "forbidden", "account suspended"}}` to `domainErrors` |
| `backend/cmd/catan-server/main.go` | `-admin-hash` flag; when admin is enabled: `store.OpenAnalytics`, `admin.NewService`, a second `http.Server` (same timeouts) on its own `net.Listen`, shut down together with the public server; sampler tick in `housekeeping` |

Rules: `adminapi` depends on `admin`, never on `store` directly (mirrors httpapi). `game` and `bot` stay untouched and
pure. No new Go module dependencies: bcrypt is already in `golang.org/x/crypto`. The game hot path (actor,
`AppendAction`) gets no new work.

## 10. Frontend architecture (Track B, `admin/**` only)

### 10.1 Stack
- **Vite + TypeScript (vanilla), no runtime dependencies.** devDependencies are exactly those of `web/`
  (`vite ~8.2.6`, `typescript ^7.0.2`, `vitest ^5.1.2`, `prettier ^3.10.3`) plus **`happy-dom`** (vitest DOM
  environment; a well-known package, pinned by `pnpm-lock.yaml`). `packageManager: pnpm@11.5.0`. No UI framework,
  no chart library, no icon font, no CSS framework.
- Rendering uses a 60-line hyperscript helper `h(tag, attrs, ...children)` built on `document.createElement`,
  `textContent` and `setAttribute`. **Forbidden** (enforced by `verify-dist.mjs`, §10.6): `innerHTML`, `outerHTML`,
  `insertAdjacentHTML`, `document.write`, `eval`, `new Function`, `setAttribute('style', …)` and `style=` in markup.
  Inline styles only through `el.style.setProperty()` (CSSOM, allowed by CSP). SVG presentation attributes (`fill`,
  `stroke`, `opacity`, `transform`) are fine.
- Hash routing (`#/…`): deep links survive a refresh without any server fallback rule.

### 10.2 Directory layout
```
admin/
  .gitignore                 # dist/, node_modules/
  Makefile                   # setup fmt lint test build check (copy of web/Makefile, OUT ?= ../dist/admin)
  README.md                  # what, commands, dev proxy, CSP rules, fixtures (§13 tone)
  package.json  pnpm-lock.yaml  tsconfig.json  .prettierrc (same as web)  .prettierignore
  vite.config.ts             # CSP meta (prod only), dev proxy /api/admin -> http://127.0.0.1:8081, base "/"
  index.html                 # <div id="app">, module script, favicon, no inline anything
  public/
    favicon.svg              # gold hex outline + anchor
    fonts/Cinzel-Bold.ttf    # copied from research/assets/05-art/fonts (OFL), display face only
    fonts/OFL.txt            # its licence
  scripts/verify-dist.mjs    # §10.6
  src/
    main.ts                  # boot: tokens, session check, shell, router.start()
    app/router.ts            # route table, params, query, guards, navigate(), onChange
    app/shell.ts             # sidebar, topbar, content outlet, toasts host, palette host
    app/session.ts           # token in sessionStorage key "harbourmaster.token"; login(), logout(), expiry UX
    app/store.ts             # createStore<T>(initial): get/set/subscribe (≈30 lines)
    app/poll.ts              # interval polling that pauses on document.hidden and stops on unmount
    api/client.ts            # fetch wrapper (§10.4)
    api/types.ts             # TS interfaces = §8.3 shapes, names identical to the schemas
    api/endpoints.ts         # one typed function per route of §8.2
    ui/dom.ts  ui/format.ts  ui/strings.ts (all English copy)  ui/icons.ts (inline SVG paths as data, built with h)
    ui/components/           # card, stat-tile, chart-card, table, badge, pill, button, input, select, segmented,
                             # tabs, range-picker, drawer, modal, toast, skeleton, empty-state, error-state,
                             # avatar (hex initial), seat-chip, live-pulse, kv-list, pagination, palette
    charts/                  # scale.ts axis.ts tooltip.ts bar.ts line.ts donut.ts stacked.ts matrix.ts
                             # sparkline.ts gauge.ts table-fallback.ts
    pages/                   # login dashboard analytics users user-detail rooms games game-detail audit system
                             # not-found (one module each: export function mount(el, ctx): () => void)
    styles/                  # tokens.css base.css layout.css components.css charts.css pages.css motion.css
    fixtures/                # §8.3 examples as JSON (+ empty variants: overview.empty.json etc.)
    **/*.test.ts
```

### 10.3 Routes and pages

| Route | Page | Data | Refresh |
|---|---|---|---|
| `#/login?next=` | Login | `POST /session` | – |
| `#/` | Dashboard | `GET /overview` | poll 15 s (paused when hidden) |
| `#/analytics/:tab` (`activity\|games\|dice\|wins\|economy\|bots`) `?from&to` | Analytics | `GET /analytics/{report}` (`bots` → `actors`) | manual + on range change |
| `#/users?q&status&kind&sort&order&page` | Users | `GET /users` | on change |
| `#/users/:id` | User detail | `GET /users/{id}` + actions | after each action |
| `#/rooms?highlight=` | Live tables | `GET /rooms/live`, quarantine | poll 10 s |
| `#/games?status&from&to&sort&order&page` | Game history | `GET /games` | on change |
| `#/games/:id` | Game detail | `GET /games/{id}` | – |
| `#/audit?action&target_type&target_id&page` | Audit | `GET /audit` | on change |
| `#/system` | System | `GET /system` | poll 30 s |
| anything else | Not found | – | – |

Guard: no token → `#/login?next=<current hash>`. `next` is accepted only if it matches `^#/[A-Za-z0-9/_?=&%-]*$`
(never `//`, no scheme), otherwise `#/`. Page size is fixed at 25 (`page` 1-based → `offset = (page-1)*25`).

### 10.4 Data fetching and state
- `client.ts`: base `/api/admin/v1`. Header `Authorization: Bearer <token>`. Timeout 15 s via `AbortController`.
  Every navigation aborts the previous page's in-flight requests. On error it parses `{"error":{code,message}}`,
  falling back to "Unexpected response". **401** → clear token and go to `#/login?next=…` with the banner "Session
  expired". **429** → toast "Too many requests, slow down". **503** on reports → inline error card with the server
  message and "Narrow the range". **0/network** → error card with retry.
- Overview and report calls always send `tz_offset = -new Date().getTimezoneOffset()`.
- GET cache: an in-memory map keyed by URL, 20 s fresh (stale-while-revalidate: show the cached value, refetch in
  the background). Invalidated on any POST.
- State lives in each page's closure. Cross-page state is only the session (`app/store.ts`) and toasts. No global
  framework store.
- Writes: buttons go into a `busy` state, there is no optimistic UI, the page refetches after success, and a toast
  confirms ("Banned curl_bob · 1 session revoked · seat now played by a bot").

### 10.5 Charts (in-house SVG)
- `scale.ts`: linear scale with nice ticks (1-2-5 steps, 4–6 ticks), band scale, time-by-day scale (labels
  `Dec 14`, at most 8 labels).
- Renderers return an `SVGSVGElement` with `viewBox` and responsive width (`width: 100%`, height from the card).
  Inputs are plain arrays. **No NaN ever reaches an attribute**: guard divisions by zero (max = 0 → empty-state
  overlay "No data in this range").
- Types: `bar` (vertical, grouped, histogram with optional `expected` overlay as dotted line + hollow markers),
  `line` (multi-series, optional area gradient fill), `stacked` (vertical stacked bars and 100 % horizontal bar),
  `donut` (≤ 6 segments, centre label), `matrix` (5×5 heat cells with value labels), `sparkline` (no axes),
  `gauge` (semi-circle for χ² vs critical values).
- Shared tooltip: one glass `div` in the shell, positioned with `style.setProperty('transform', …)`. It shows the
  series colour dot, label and tabular-num value. Keyboard: chart containers are focusable, left/right moves the
  active point and announces it through `aria-live="polite"`.
- Accessibility: every chart gets `role="img"` + `aria-label` with a one-sentence summary, and a "Table" toggle on
  each chart card that swaps in a `table-fallback` with the same data.
- Motion: bars grow from the baseline (`transform: scaleY` with `transform-origin: bottom`), lines draw in via
  `stroke-dasharray/dashoffset` over 600 ms, donuts sweep. All of it is disabled under `prefers-reduced-motion`.

### 10.6 Build, checks and serving
- `make -C admin check` = `lint` (tsc --noEmit + prettier --check) + `test` (vitest, happy-dom) + `build` (tsc +
  vite build + `verify-dist.mjs dist`), then the build is copied to `../dist/admin`.
- `verify-dist.mjs` = the web guard (index.html: no inline script/style/style attributes/handlers, CSP meta present,
  no cross-origin loads; JS: no HTML sinks, no external URLs except `http://www.w3.org/`; CSS: no external `url()`
  or `@import`) **plus**: no `setAttribute("style"` in JS, no word `catan` (case-insensitive) anywhere in `dist/`,
  `fonts/OFL.txt` present, budgets: total JS ≤ 180 KB raw, total CSS ≤ 68 KB raw (60 KB until §18 M-2).
- CSP meta (prod builds) = the header of §4.3 minus `frame-ancestors` (header-only directive).
- Served by the Go binary on the admin listener from `CATAN_ADMIN_WEB_DIR`: `/assets/*` immutable, everything else
  `no-cache`, no directory listings, no dotfiles.
- Dev loop: `make dev` (integration run adds the admin env), then `pnpm -C admin dev`, which proxies
  `/api/admin` to `127.0.0.1:8081`.
- Root `make check` picks it up once the integration run adds `admin` to `COMPONENTS` (§15).

## 11. Design system

The rationale and references are in `ADMIN-UI-RESEARCH.md`. This section is the contract: use these tokens and
nothing ad hoc. Theme name: **"Night Harbour"**, the island after sunset: deep sea, lantern gold, parchment text,
warm wood.

### 11.1 Colour tokens (`styles/tokens.css`, `:root`)

| Token | Hex / value | Use |
|---|---|---|
| `--abyss` | `#05101A` | page base (bottom of the gradient) |
| `--deep` | `#0A1A26` | sidebar, topbar base |
| `--tide` | `#0E2433` | solid surface (glass fallback), table header |
| `--reef` | `#143247` | raised surface, inputs, hovered rows |
| `--shoal` | `#1C4560` | active/selected surface, pressed buttons |
| `--glass` | `rgba(20, 50, 71, 0.55)` | card fill (over the page gradient) |
| `--glass-strong` | `rgba(16, 40, 56, 0.78)` | modals, palette, tooltip |
| `--line` | `rgba(214, 236, 246, 0.08)` | hairline borders, dividers, grid lines |
| `--line-strong` | `rgba(214, 236, 246, 0.16)` | input borders, focused table rows |
| `--line-gold` | `rgba(232, 196, 106, 0.28)` | hero border, active nav item edge |
| `--parchment` | `#F6ECD2` | primary text (landing `--sand`) |
| `--parchment-2` | `#C9C2AE` | secondary text |
| `--mist` | `#8FA3AC` | tertiary text, axis labels (≥ 4.5:1 on `--tide`) |
| `--gold` | `#E8C46A` | primary accent, primary button, focus ring, "finished" |
| `--gold-bright` | `#F3D78B` | hover of gold, highlights |
| `--gold-deep` | `#B8913A` | gold text on light, gradient stop |
| `--sea` | `#0E5A78` | brand sea (landing), "started" series fill base |
| `--lagoon` | `#2FB3C9` | secondary accent, live pulse, bots, links |
| `--foam` | `#9FE7EC` | "expected" overlays, focus on charts |
| `--wood` | `#7A4A2A` | dividers in the sidebar brand block, timber accents |
| `--wood-deep` | `#3B2314` | wood gradient stop |
| `--ok` | `#5FCB8B` | success, "active", healthy |
| `--warn` | `#F0A84A` | warnings, timeouts, "watch" |
| `--danger` | `#E5675A` | destructive, banned, fallbacks, "suspicious" |
| `--info` | `#6DB7EA` | neutral info badges |

Resource colours (charts, matrix axes): `--res-brick #C8553D`, `--res-lumber #4E8A3E`, `--res-wool #A8D672`,
`--res-grain #E8C46A`, `--res-ore #8C9BAB`.
Actor colours: human `--gold`, bot `--lagoon`, timeout `--warn`, fallback `--danger`.
Seat colours (admin-only seat chips): seat 0 `#D9473B`, seat 1 `#3B6FD8`, seat 2 `#EDE6D6`, seat 3 `#8E5BD6`.
Categorical series order (when more than one non-semantic series): `--gold`, `--lagoon`, `#C98BE0`, `--ok`,
`--warn`, `--info`.
Soft fills: any semantic colour at 14 % alpha for badge backgrounds (`color-mix(in srgb, var(--ok) 14%,
transparent)`), 22 % for hovered.

**Page background** (`body`):
```css
background:
  radial-gradient(1200px 600px at 85% -10%, rgba(243, 215, 139, 0.16), transparent 60%),   /* sun-glow */
  radial-gradient(900px 600px at 0% 110%, rgba(47, 179, 201, 0.14), transparent 60%),      /* sea-glow */
  url("data:image/svg+xml,…hex-grid…") 0 0 / 56px 97px,                                     /* hex motif, 3.5% */
  linear-gradient(180deg, #08192A 0%, var(--abyss) 70%);
background-attachment: fixed;
```
The hex grid is an inline SVG data URI (allowed: `img-src data:`) of hexagon outlines in `rgba(214,236,246,0.035)`.
A 2 % SVG `feTurbulence` grain layer is optional (data URI) and **off under `prefers-reduced-transparency`**.

### 11.2 Typography
- Display: **Cinzel Bold** (self-hosted TTF, `font-display: swap`), used only for the brand wordmark, page titles
  (`h1`) and the login title. Letter-spacing 0.04em, `font-variant: small-caps` is **not** used (the face is
  already capitals).
- UI: `system-ui, -apple-system, "Segoe UI", Roboto, "Noto Sans SC", "PingFang SC", sans-serif`.
- Numbers: `font-variant-numeric: tabular-nums` on every number (tiles, tables, axes).
- Mono (ids, hashes, IPs): `ui-monospace, "SF Mono", Menlo, Consolas, monospace`.
- Scale (px / line-height / weight): `--t-xs 12/16/500` (labels, axis), `--t-sm 13/18/400` (table), `--t-base
  14/20/400`, `--t-md 16/24/500`, `--t-lg 20/28/600` (card titles), `--t-xl 24/32/600`, `--t-2xl 32/36/700` (KPI
  numbers), `--t-3xl 44/48/700` (hero KPI), `--t-display 28/34/700 Cinzel` (page `h1`). KPI numbers use
  letter-spacing −0.02em. Small caps labels: 11 px, uppercase, letter-spacing 0.08em, `--mist`.

### 11.3 Spacing, radii, shadows, blur, z
- Spacing (4 px base): `--s-1 4`, `--s-2 8`, `--s-3 12`, `--s-4 16`, `--s-5 20`, `--s-6 24`, `--s-8 32`, `--s-10 40`,
  `--s-14 56`. Card padding 20 (`--s-5`). Grid gap 16. Page gutters 32 (≥ 1280 px), 20 below.
- Radii: `--r-xs 6` (badges, chips), `--r-sm 10` (buttons, inputs), `--r-md 16` (cards), `--r-lg 22` (hero, modal),
  `--r-pill 999`.
- Shadows:
  `--shadow-1: inset 0 1px 0 rgba(255,255,255,0.05), 0 1px 2px rgba(0,0,0,0.35), 0 8px 24px -12px rgba(0,0,0,0.55)`
  (cards).
  `--shadow-2: inset 0 1px 0 rgba(255,255,255,0.06), 0 24px 48px -20px rgba(0,0,0,0.7)` (hover-lifted cards,
  drawers).
  `--shadow-3: 0 40px 80px -24px rgba(0,0,0,0.8), 0 0 0 1px var(--line-strong)` (modals, palette).
  `--glow-gold: 0 0 0 1px rgba(232,196,106,0.35), 0 10px 40px -12px rgba(232,196,106,0.35)` (hero, primary hover).
  `--glow-lagoon: 0 0 0 1px rgba(47,179,201,0.35), 0 10px 32px -12px rgba(47,179,201,0.35)` (live).
- Blur: `--blur-card: 16px` (+ `saturate(140%)`), `--blur-overlay: 24px`. **At most one blurred layer under any
  pixel**: cards blur, but content inside cards never blurs again.
- Focus ring: `outline: 2px solid var(--gold); outline-offset: 2px` on `:focus-visible` everywhere.
- z-index: content 0, sticky header 10, sidebar 20, drawer 40, modal 50, palette 60, toast 70, tooltip 80.

### 11.4 Motion
- Durations: `--d-instant 80ms` (press), `--d-fast 140ms` (hover, colour), `--d-base 220ms` (state changes,
  tabs), `--d-enter 360ms` (cards, drawers), `--d-chart 600ms` (chart draw), `--d-count 900ms` (number count-up).
- Easings: `--e-out: cubic-bezier(0.22, 1, 0.36, 1)` (default enter), `--e-in-out: cubic-bezier(0.65, 0, 0.35, 1)`
  (moves), `--e-pop: cubic-bezier(0.34, 1.56, 0.64, 1)` (small pops: badges, toasts), `--e-in: cubic-bezier(0.4, 0,
  1, 1)` (exits, 0.7× duration).
- Patterns: card enter = opacity 0→1 + translateY(8px→0) over `--d-enter`, staggered 40 ms by DOM order, max 10
  items, then all at once. Hover lift = translateY(−2px) + `--shadow-2` over `--d-fast`. Count-up = ease-out from
  the previous value (first load from 0). Live pulse = a 1.6 s infinite ring scaling 1→2.4 with opacity .6→0. Skeleton
  shimmer = a 1.4 s linear gradient sweep. Route change = content cross-fade 160 ms. Drawer = slide 24 px + fade.
- `@media (prefers-reduced-motion: reduce)`: every transition and animation duration is 0.01 ms, count-ups jump,
  the pulse becomes a static dot, the shimmer becomes static `--reef`.
- `@media (prefers-reduced-transparency: reduce)` and `@supports not (backdrop-filter: blur(1px))`: `--glass` →
  `--tide`, no blur, grain off.
- Interaction effects (the signature motion pass, springs `--spring` / `--spring-soft`): see §18 M-1.

### 11.5 Component specs

| Component | Spec |
|---|---|
| **Glass card** | `background: var(--glass); backdrop-filter: blur(var(--blur-card)) saturate(140%); border: 1px solid var(--line); border-radius: var(--r-md); box-shadow: var(--shadow-1); padding: 20px`. **Spotlight**: a `::before` radial gradient `radial-gradient(400px circle at var(--mx) var(--my), rgba(243,215,139,0.08), transparent 40%)`, with `--mx/--my` set on `pointermove` of the grid container via `style.setProperty` (throttled with rAF), opacity 0→1 on grid hover. Header: title `--t-md` parchment, optional subtitle `--t-xs` mist, right slot for actions (icon buttons, "Table" toggle). |
| **Hero card** | Glass card + `--r-lg` + gradient border: `border: 1px solid transparent; background: linear-gradient(var(--glass), var(--glass)) padding-box, linear-gradient(135deg, rgba(243,215,139,0.55), rgba(47,179,201,0.25) 50%, rgba(243,215,139,0.1)) border-box` + `--glow-gold`. An inner top-right sun-glow `radial-gradient(240px at 100% 0, rgba(243,215,139,0.18), transparent)`. |
| **Stat tile** | Card variant, min-height 112. Label (11 px caps mist) + icon at top-right in a 28 px rounded square (`--reef`, icon in the semantic colour). Value `--t-2xl` parchment tabular with count-up. Delta row: ▲/▼ + absolute and % vs yesterday. Good = `--ok`, bad = `--danger`, neutral = mist. The direction of "good" is per tile: abandoned up = bad. Optional sparkline (40 px high, lagoon line with 20 % area). |
| **Chart card** | Glass card. Header: title + subtitle with source/semantics (e.g. "Games started in range · by local day"). Body: chart at a fixed height (`--h-chart-sm 160`, `md 240`, `lg 320`). Footer: legend chips (8 px dot + label, clickable to toggle series). States: skeleton (shimmer bars), empty (centred icon + "No data in this range"), error (danger icon + message + Retry). The `truncated` banner is a warn pill "Showing most recent N rows". |
| **Table** | Full-width inside a card, no outer border. Header row `--tide`, 11 px caps mist, sticky. Rows 44 px, `--t-sm`, hairline `--line` separators, hover `--reef` + a 2 px gold left inset (`box-shadow: inset 2px 0 0 var(--gold)`). Numbers right-aligned tabular. Sortable headers show ↑/↓ in gold when active. Empty row = empty state. Row click = navigate (whole row is a link with `tabindex=0`, Enter opens). Pagination footer: "1–25 of 340" + prev/next buttons. |
| **Badge / pill** | Height 22, padding 0 8, `--r-xs` (badge) or pill. Soft fill 14 % + text in the semantic colour + 1 px border at 30 %. Status mapping: active `--ok`, banned `--danger`, playing `--lagoon` (with pulse dot), open `--info`, finished `--gold`, abandoned `--warn`, quarantined `--danger`, google `--info`, dev `--mist`, ok/watch/suspicious/insufficient_data → ok/warn/danger/mist. |
| **Button** | Height 36 (sm 30), radius `--r-sm`, `--t-base` 600. **Primary**: gold gradient `linear-gradient(180deg, #F3D78B, #E0B65A)` with text `#2A1C08`, inset highlight, `--glow-gold` on hover. **Secondary**: `--reef` + `--line-strong` border, parchment text. **Ghost**: transparent, parchment-2 text, `--reef` on hover. **Danger**: `--danger` 14 % fill + danger text + danger border, solid danger with dark text on hover. Disabled 40 % opacity, `cursor: not-allowed`. Busy state: an inline 14 px spinner replaces the icon, label kept. |
| **Input / select / segmented** | Height 36, `--reef`, 1 px `--line-strong`, radius `--r-sm`, placeholder mist. Focus: gold border + ring. The search input has a ⌕ icon and a `⌘K` hint chip. The segmented control is a pill group on `--tide` with a sliding `--shoal` thumb (transform transition `--d-base`). |
| **Range picker** | Segmented presets `7D 30D 90D 1Y` + "Custom" opening a popover with two `<input type="date">`. Spans over 366 days disable Apply. Shows "Dec 1 – Dec 20 · UTC+8". |
| **Tabs** | Text tabs with a 2 px gold underline that slides between tabs (`--d-base`, `--e-in-out`). |
| **Drawer / modal** | Modal 480 px wide, `--glass-strong` + `--blur-overlay`, `--r-lg`, `--shadow-3`. Backdrop `rgba(3,9,14,0.6)`. Focus trapped, Esc closes, first field focused. Destructive modals have a danger header icon, an **effects preview list** (from user detail: "Revoke 2 active sessions", "Disconnect live socket", "Leave room 482913: seat becomes a bot for the rest of the game"), the reason textarea with a 0/200 counter, and a Confirm button disabled until the reason is valid. |
| **Toast** | Bottom-right stack, max 3, `--glass-strong`, a 3 px left bar in the semantic colour, auto-dismiss 5 s (errors 8 s), pop-in with `--e-pop`. |
| **Avatar** | 32 px hexagon (CSS `clip-path: polygon(...)`) filled with a gradient picked by `id % 6` from the categorical colours at 70 %, containing the first grapheme of the nickname (via `Intl.Segmenter` when available, else the first code point), parchment, 600. |
| **Seat chip** | 26 px rounded rect: seat colour dot, name (truncated 12 chars), bot icon if bot, online dot (`--ok`) or offline ring, strikethrough + "left" tag if `left_game`. |
| **Live pulse** | 8 px `--lagoon` dot with the animated ring (§11.4). Shown next to every live/polled value and in the topbar ("Live · updated 3s ago"). |
| **Skeleton** | `--reef` blocks with radius matching the target, shimmer `linear-gradient(90deg, transparent, rgba(255,255,255,0.05), transparent)`. |
| **Empty state** | Centred: 40 px line icon in mist (a small hex island outline), title `--t-md`, one-line hint, optional action. Copy per context (e.g. "No games yet. Start a room in the app to see them here."). |
| **Error state** | Same layout, danger icon, server message (fixed string), Retry button, request id if returned in `X-Request-ID` (mono, copyable). |

### 11.6 App shell
- **Sidebar** (248 px, collapsible to 72 px icon rail at < 1280 px or by toggle; the choice persists in
  `localStorage` `harbourmaster.rail`): background `linear-gradient(180deg, var(--deep), #071521)` + right hairline
  `--line`. Brand block: a 28 px gold hex logo + "CatIsland" (Cinzel 18) + "Harbourmaster" (11 px caps lagoon),
  separated by a thin wood-tone divider (`linear-gradient(90deg, transparent, var(--wood), transparent)`). Nav
  items (40 px, radius `--r-sm`): Dashboard, Analytics, Users, Rooms, Games, Audit, System. Active = `--reef` fill +
  gold left bar + gold icon. Bottom: environment pill (`production` gold / `development` warn, from `/system`
  cached) + session expiry countdown + Sign out.
- **Topbar** (64 px, sticky, `rgba(10,26,38,0.72)` + blur 16 + bottom hairline): breadcrumb (`Users / curl_bob`),
  the page's contextual controls (range picker on analytics), search/⌘K button, live indicator, local clock
  (`13:36 UTC+8`).
- **Content**: max-width 1520, centred, 12-column CSS grid, gap 16, row unit `minmax(88px, auto)`.

### 11.7 Page layouts (12-column grid; `span c×r` = columns × rows)
- **Login**: full-bleed page background plus a larger sun-glow. A centred 420 px hero card: gold hex logo, "CatIsland"
  Cinzel 28, "Harbourmaster" caps lagoon, password input, primary "Sign in" full width. Error text inline (401:
  "Wrong password"; 429: "Too many attempts. Try again in a few minutes."; 403: "This address may not use the
  admin."). "Session expired" banner when redirected. Footer line in mist: "Admin access is logged."
- **Dashboard** (bento):
  Row 1–2: W1 *Online now* hero `span 3×2` · W2 `3×1` · W3 `3×1` · W4 `3×1`
  Row 2 (right of hero): W5 `3×1` · W6 `3×1` · W7 `3×1`
  Row 3–5: W8 games/day area `span 8×3` · W9 health `4×3`
  Row 6–8: W10 live tables `5×3` · W11 recent games `7×3`
  Row 9–11: W12 new players bars `4×3` · W13a totals `4×3` · W13b recent admin activity `4×3`
  Below 1280 px: 6 columns (hero 6×2, tiles 3×1, the rest full width).
- **Analytics**: a sticky sub-header with tabs + range picker + "as of 13:36 · cached 12s" + refresh. Per tab:
  Activity: 6 tiles (`2×1` each) / new vs seated line `12×3` / rooms & games stacked `8×3` + returning-players
  donut-tile `4×3` / concurrency area `12×3`.
  Games: outcomes donut `4×3` / duration histogram `8×3` / rounds histogram `6×3` / end reasons donut `3×3` / table
  size + humans per game `3×3` / max-rounds bars `6×2` / leavers tile `3×2` + avg duration tile `3×2`.
  Dice: sums histogram with expected `8×4` / verdict card (badge + two gauges + plain-language sentence) `4×4` /
  faces histogram `6×3` / sevens tile `3×3` / who-rolled stacked `3×3`.
  Wins: winner-kind donut `4×3` / seat win-rate tiles `4×3` (two stacked) / turn-position bars `4×3` / table-mix
  grouped bars `7×3` / top players leaderboard `5×3` / round-cap tile `3×1`.
  Economy: 4 build tiles `3×1` / bank-trade matrix `6×4` / discards bars `6×4` / dev-played donut `4×3` / trade
  funnel `8×3` / monopoly bars `6×3` / invention bars `6×3` / robber tile `3×1`.
  Bots & pace: actors stacked area `12×3` / timeout share `3×2` · fallbacks `3×2` · seats `3×2` · actions/game `3×2` /
  fallback games table `12×3`.
- **Users**: toolbar card (search 320 px, status segmented, kind segmented, result count) / table card `12×auto`
  with columns: User (avatar + nickname + `#id` mono), Kind, Status, Games, W–L, Win rate (60 px inline bar +
  %), Last sign-in, Joined, Presence (online dot + room number link).
- **User detail**: profile hero `8×2` (avatar 56, nickname Cinzel 24, badges, meta row: joined / last sign-in /
  `#id`, presence) · actions card `4×2` (Ban or Unban, Revoke sessions, Remove from room (disabled without a room),
  Reset nickname; each opens its modal) / 5 stat tiles (games, wins, losses, win rate, active sessions) `12×1` /
  recent games table `8×4` · action mix donut `4×4` (caption "Moves made by the clock: 18%") / audit timeline `12×3`.
  A ban banner across the top (danger glass) when banned: reason + date + Unban.
- **Rooms (live tables)**: summary strip (open, playing, humans, bots) / a grid of table cards (`4×3` each, 3 per
  row): header = room number (mono 18) + status pill + lock icon if a password is set + idle timer; body = 4 seat
  chips in a 2×2 layout around a mini hex-shaped "table" glyph; footer = phase · round · VP bars (public); action =
  ghost-danger "Quarantine…". A `highlight` param scrolls to that card and flashes a gold glow once. Empty state:
  "All quiet in the harbour: no open tables."
- **Games**: filter bar (status segmented + range picker + sort) / table: Room, Status, Started, Duration, Rounds,
  Players (seat chips), Winner, Actions.
- **Game detail**: header hero `12×2` (room number, status, started → finished, duration, rounds/max, winner with
  crown icon) / 4 seat cards `3×3` (seat colour band at the top, name, kind, outcome badge, VP big number (or public
  VP with a "public" caption), knights, route, actions by actor mini stacked bar) / dice sums bars `6×3` / action
  types bars `6×3`.
- **Audit**: filter bar (action select, target type select, target id input) / vertical timeline in a card: each
  entry = icon (per action) in a 28 px hex, action label, target link (user → `#/users/:id`, room → rooms page),
  outcome badge, relative time with absolute in a `title`, ip + session id mono, expandable detail key/values.
- **System**: build card `4×2` · process card `4×2` · realtime & rooms card `4×2` / database card `6×3` (driver,
  ping, size, migrations, table counts as a kv list with inline bars) · sampler card `6×3` / config table `12×auto`
  (key, value; booleans as badges; lists as chips; a footnote "Secrets are never shown: DSN, client ids, password
  hash").

### 11.8 Responsiveness and accessibility
- Target ≥ 1280 px. 1024–1279 px: icon rail, 6-column grid. < 1024 px: the sidebar becomes a top bar with a menu
  button, single column, tables scroll horizontally. Nothing is hidden.
- Contrast: parchment on `--tide` ≈ 14:1, `--parchment-2` ≥ 7:1, `--mist` ≥ 4.5:1. Never put text on raw glass
  without the `--glass` fill.
- All controls are native `button`/`a`/`input`/`select`. Icons get `aria-hidden` plus a visible or `aria-label` text.
  The palette, modals and drawers trap focus and restore it on close. Live values are announced politely at most once
  per poll.

## 12. Test plan (numbered; every case gets implemented tonight)

Legend: **Layer** U = unit, I = integration (httptest/real store), E = e2e (black box, `e2e/`), S = security (also
listed under its layer), F = frontend unit (vitest). **Owner** A/B/C = track. Store cases run on SQLite in
`make check` and on PostgreSQL in `make -C backend test-pg`.

### 12.1 Backend: config & auth (Track A)

| ID | Layer | Case | Expected |
|---|---|---|---|
| A-01 | U | No `CATAN_ADMIN_*` set | Load ok, `AdminEnabled() == false` |
| A-02 | U,S | `ADMIN_ADDR=:8081` without credential | error naming `CATAN_ADMIN_PASSWORD_HASH` |
| A-03 | U,S | hash set, `ADMIN_ADDR` empty | error "admin credential set but CATAN_ADMIN_ADDR is empty" |
| A-04 | U,S | `CATAN_ENV=production` + `CATAN_ADMIN_PASSWORD` | error; the message does not contain the password value |
| A-05 | U | development + plaintext of 11 chars | error "at least 12" |
| A-06 | U,S | hash `not-a-hash` | error; message does not echo the value |
| A-07 | U,S | production + bcrypt cost 10 | error; cost 12 accepted |
| A-08 | U | `_HASH` and `_HASH_FILE` both set → error; `_FILE` only → value read and trimmed; unreadable file → error without contents |
| A-09 | U,S | `ALLOWED_CIDRS=0.0.0.0/0` → error; `10.0.0.0/33` → error; unset → `127.0.0.0/8, ::1/128` |
| A-10 | U | `ADMIN_ADDR=:8080` with `HTTP_ADDR=:8080` | error "must differ" |
| A-11 | U | TTL 10m → error; idle 5h → error; idle > TTL → error; defaults 8h/30m |
| A-12 | U | `-admin-hash` with a 15-char stdin → exit ≠ 0; 16+ chars → a `$2a$12$` hash that verifies |
| A-13 | U | Session login with the correct password | 43-char token; only the SHA-256 is kept (struct has no raw token); `Authenticate` ok |
| A-14 | U | Wrong password | `ErrUnauthenticated`; audit `login_failed` recorded (fake audit sink) |
| A-15 | U | Idle expiry (fake clock): request at idle−1s ok and slides; at +idle after last use → unauthenticated |
| A-16 | U | Absolute expiry at TTL even when active |
| A-17 | U | 6th login evicts the oldest session; the oldest token → unauthenticated |
| A-18 | U,S | 20 failures in 15 min (various IPs) → the correct password is refused (locked) until 15 min after the 20th; `login_locked` audited once |
| A-19 | U,S | Same IP: 6th attempt within a minute → rate limited regardless of the password |
| A-20 | U | Dev plaintext: wrong passwords of shorter, equal and longer length → unauthenticated, no panic; the implementation compares SHA-256 digests with `subtle.ConstantTimeCompare` (checked in review) |

### 12.2 Backend: store & analytics (Track A, both dialects)

| ID | Layer | Case | Expected |
|---|---|---|---|
| A-21 | I | Migration 0002 parity | `TestMigrationParity` green; new columns nullable; indexes exist in both |
| A-22 | I | `BanUser` | one tx: fields set, all sessions gone, audit row; second call `changed=false`, original reason kept |
| A-23 | I,S | `SessionUser` with a banned user's valid unexpired session | `ErrNotFound` |
| A-24 | I | `UnbanUser` clears both fields; `changed=false` when not banned |
| A-25 | I,S | `ListUsers` search: `100%_\` literal; `q="a"` matches `Ada` (case-insensitive ASCII); `#5` and `5` match id 5; `%' OR 1=1 --` returns only literal matches (0), table intact |
| A-26 | I | `ListUsers` filters status/kind, each sort key both orders, NULL `last_login_at` last; `offset` past total → `[]` with the correct `total` |
| A-27 | U | Day bucket: user at `2026-12-19T23:30Z`, tz +480 → `2026-12-20`; tz −720 → `2026-12-19` |
| A-28 | U | Zero-fill: empty DB, 30-day range → 30 day entries, all zeros; arrays never nil |
| A-29 | U | Dice χ² on a hand-computed fixture (perfectly expected counts → 0.0; known skew → exact value to 1e-4); verdict thresholds (just below/above .05 and .01 crit); < 180 rolls → `insufficient_data` |
| A-30 | I | Dice scan ignores non-roll rows; a malformed row or face 7 → `skipped`; faces total = 2 × rolls |
| A-31 | U | Economy decode: `bank_trade give_one/get_one` fills `matrix[give][get]`; discard `cards` sums; `respond_trade` unknown response → `other`; missing `hex` (zero-omitted) does not break decode |
| A-32 | U | Games report: duration bucket edges (599 s → `<10m`, 600 s → `10–20m`), median/p90 for odd/even counts, `round >= max_rounds` → `round_cap`, no finished games → medians `null` |
| A-33 | U | Wins: turn position from `turn_order`; 3-player games never count for position 4; bot winner → `bot` |
| A-34 | I | Scan cap (cap lowered to 10 in test) → `truncated: true`, `scanned: 10`, the newest rows are kept |
| A-35 | I,S | Analytics handle is read-only: an `UPDATE` through it fails on SQLite (`query_only`) and in the PG read-only tx |
| A-36 | I | Ops samples insert + `DeleteOpsSamplesBefore` retention; duplicate `at` (same minute) does not crash (ignored with `ON CONFLICT (at) DO NOTHING`) |
| A-37 | I | User recent games: outcomes won/lost/left/abandoned/playing correctly derived |
| A-38 | I | Huge numbers: user with `wins = 2147483000`, `games_played = 2147483600` → win rate correct, JSON integers exact; `games_played = 0` → `win_rate 0` |
| A-39 | I | Single user, no games: overview, all reports and user detail answer 200 with zeros/`[]`/`null` medians |

### 12.3 Backend: room, auth integration, HTTP (Track A)

| ID | Layer | Case | Expected |
|---|---|---|---|
| A-40 | I,S | `AdminSnapshot` with an open and a playing room | correct fields; marshalled JSON contains none of `resources`, `dev_cards`, `hand`, `dev_deck`, `password` |
| A-41 | I | `AdminQuarantine` on a playing room | game `abandoned`, no records changed, members get `room.closed` reason `quarantined`, seats freed, the room leaves the snapshot |
| A-42 | I | Ban (via `admin.Service`) of a lobby non-owner → `seat_removed`; lobby owner → `room_closed` (others get `owner_left`); one of two humans mid-game → `seat_to_bot`, the game continues, the loss is recorded at game end; the only human mid-game → `room_closed` (abandoned) |
| A-43 | I | `AdminQuarantine` of an unknown number → `ErrNotFound` → 404 |
| A-44 | I,S | `LoginDev` for a banned user → `ErrBanned`, no session row; HTTP `POST /api/v1/auth/dev` → 403 `forbidden` "account suspended" |
| A-45 | I,S | `LoginGoogle` (fake verifier) for a banned user → 403 |
| A-46 | I | Successful login sets `last_login_at` |
| A-50 | I,S | Every admin route without a token → 401 JSON error; with a valid **player** session token → 401 |
| A-51 | I,S | Public handler: `GET /api/admin/v1/overview` and `POST /api/admin/v1/session` → 404 JSON, even with a valid admin token |
| A-52 | I,S | Admin handler with `RemoteAddr 10.1.2.3:5555` (not allowed) → 403 before any auth; `X-Forwarded-For: 127.0.0.1` does not help |
| A-53 | I,S | Headers on admin responses: exact CSP of §4.3, `no-store` under `/api/admin/`, `X-Frame-Options DENY`, `nosniff`, `no-referrer`, COOP, CORP, `X-Robots-Tag` |
| A-54 | I,S | `?token=<valid>` without a header → 401 |
| A-55 | I | Range validation table: `from>to`, span 367 d, `2026-13-01`, `from` only, `tz_offset=900`, `tz_offset=abc` → 400; no params → 30-day default |
| A-56 | I,S | Users params: `limit=0/101`, `offset=10001`, `sort=nickname;DROP TABLE users`, `order=sideways`, `q` of 41 runes, `q` with `\x00` → 400 |
| A-57 | I,S | Ban body: missing/empty/201-rune/control-char reason → 400; unknown field → 400; 17 KiB body → 400; two JSON values → 400; path `/users/abc/ban` → 404; unknown id → 404 |
| A-58 | I | Every admin response in the handler tests validates against `contracts/openapi.yaml` (kin-openapi, as `wire/contract_test.go`) |
| A-59 | I,S | Write limiter: 11 rapid moderation posts in one session → the 11th is 429 |
| A-60 | I,S | `POST` with `Origin: https://evil.example` → 403; same-origin Origin → ok; no Origin → ok |
| A-61 | I | Static SPA: with a temp web dir `/` serves `index.html` (`no-cache`), `/assets/x.js` immutable, `/.env` 404, a directory without index 404; with an empty dir setting → JSON 404 |
| A-62 | U | Report cache: two identical calls within 60 s → one store call; different `tz_offset` → two; concurrent identical calls → one (single-flight) |
| A-63 | I | Overview on an empty DB → 200, schema-valid, `series_14d` 14 zero entries, `recent_*` `[]` |
| A-64 | I | Analytics query exceeding the timeout (fake store sleeping) → 503 `unavailable` with the fixed message |
| A-65 | U | Contracts: every `contracts/examples/Admin*.json` validates; `TestKeySchemasHaveExamples` lists the admin schemas; hidden-info guard extended (§8.4) |
| A-66 | I | Moderation audit: each action writes exactly one audit row with outcome `ok` and the documented detail keys; nothing in `detail_json` resembles a token (regex `[A-Za-z0-9_-]{43}`) |
| A-67 | I | Remove-from-room for a user not in a room → 200 `changed=false`, `room_effect none` |
| A-68 | I | Reset nickname → `Player <id>`; room members get a `room.state` with the new nickname |

### 12.4 Frontend (Track B, vitest + happy-dom)

| ID | Case | Expected |
|---|---|---|
| F-01 | Router: every route of §10.3 parses params/query; unknown → not-found | exact route + params objects |
| F-02 | Guard: no token → `#/login?next=%23%2Fusers`; after login → next; `next=//evil.com` or `next=https://x` → `#/` |
| F-03 | Client 401 → token cleared, redirect with the "Session expired" flag; 429 → toast; timeout (fake timers 15 s) → error state; non-JSON error body → "Unexpected response" |
| F-04 | Client sends `Authorization: Bearer`, never a token in the URL; overview/report URLs carry `tz_offset` |
| F-05 | Format: `999 → 999`, `12345 → 12.3k`, `1234567 → 1.23M`, `9007199254740991 → 9007.2T`, `0.1704 → 17.0%`, `3725 s → 1h 2m`, `59 s → 59s`, null → `—` |
| F-06 | XSS: rendering a user with nickname `<img src=x onerror=alert(1)>` through the users table, palette and detail creates **no** `img` element; text equals the literal string |
| F-07 | Bar chart: N bars, heights proportional (±0.5 px); all-zero data → baseline + empty overlay, no `NaN` in any attribute (assert over the whole SVG) |
| F-08 | Line chart with 1 point and with 366 points: valid paths, no `NaN`; the tooltip picks the nearest point for a given x |
| F-09 | Donut: arcs cover 360° within 0.01; one non-zero segment → full ring; total 0 → empty state |
| F-10 | Matrix: 25 cells, max cell has the strongest colour, all-zero → neutral; labels in `resources` order |
| F-11 | Dashboard with `overview.json` renders 13 widgets (by `data-widget` id); with `overview.empty.json` renders empty states and no errors; skeletons are visible before the promise resolves |
| F-12 | Users: search debounced 250 ms (fake timers) → one request; query string synced; prev disabled on page 1, next disabled at the end; header click toggles `order` |
| F-13 | Ban modal: Confirm disabled for empty/whitespace/201-rune reasons; the effects preview lists sessions and room effects from detail; success → toast + refetch; 404 → error toast |
| F-14 | Rooms page polls every 10 s, pauses while `document.hidden`, stops on unmount (no timers left) |
| F-15 | Dice tab: verdict → badge class mapping for all 4 verdicts; the expected overlay has 11 markers |
| F-16 | Range picker: presets set from/to; custom span > 366 days disables Apply; URL sync |
| F-17 | Reduced motion (mocked `matchMedia`) → count-up renders the final value synchronously |
| F-18 | Palette: Ctrl+K and ⌘K open, Esc closes and restores focus, arrows + Enter navigate, `#42` → `#/users/42`, `482913` → `#/rooms?highlight=482913` |
| F-19 | `verify-dist.mjs` passes on the build and **fails** on seeded bad files (an inline script, `innerHTML`, `setAttribute("style"`, an external URL, the word "catan") |
| F-20 | Budgets: built JS ≤ 180 KB, CSS ≤ 68 KB (asserted by verify-dist; §18 M-2) |
| F-21 | Every page module returns a cleanup that removes listeners/timers (mount → unmount → no pending timers, no listeners on `window`) |
| F-22 | A11y smoke: every clickable element is a `button`, `a` or `input`; every chart has `role=img` + `aria-label`; modals set `aria-modal` and trap Tab |

### 12.5 End-to-end (Track C, `e2e/admin_*_test.go`; black box, every response validated against `openapi.yaml`)

The bootstrap adds `CATAN_ADMIN_ADDR=127.0.0.1:<free port>` and `CATAN_ADMIN_PASSWORD=<random 24 chars>`.
Remote mode uses `CATAN_E2E_ADMIN_URL` + `CATAN_E2E_ADMIN_PASSWORD` and skips the admin tests only when those are
unset (never in bootstrap mode). All counts are asserted as **deltas** (before/after), so the suite also passes on a
persistent database.

| ID | Case | Expected |
|---|---|---|
| E-01 | Login → GET session → DELETE → GET | 200, 200 (token `null`), 204, 401 |
| E-02 | (a) one wrong password → 401. (b) Run **last** (see the decision below): 8 rapid wrong attempts → at least one 429, and the 8th is 429 |
| E-03 | Public listener `GET /api/admin/v1/overview` with and without an admin token | 404 JSON |
| E-04 | Player dev token on the admin listener | 401 |
| E-05 | Admin token on public `GET /api/v1/me` | 401 |
| E-06 | Overview schema-valid; `live.online_players` rises by ≥ 1 after a dev user opens a WS |
| E-07 | `GET /users?q=<new dev user>` finds it with kind `dev`; `q=#<id>` finds it; `q=%25` (literal `%`) is 200 |
| E-08 | User detail of a new user: zero stats, `active`, `in_room null`; after it creates a room, `in_room` = number |
| E-09 | Ban a lobby non-owner B in A's room: B's `/me` → 401, B's WS closes, A receives `room.state` without B, B's dev login → 403 `forbidden`, audit has `ban` with the reason, `effects.room_effect = seat_removed` |
| E-10 | Ban the lobby owner A with B seated: B receives `room.closed` with reason `owner_left`; `room_effect = room_closed` |
| E-11 | Two humans + 2 bots, game started; ban B: `room_effect = seat_to_bot`; A keeps receiving `game.state` and the game is still `playing` in `/rooms/live` with B's seat `left_game: true` |
| E-12 | Unban B → B's dev login 200, `status active`, audit `unban` |
| E-13 | Revoke sessions of A (in a room): A's token 401, A logs in again, `rooms/current` still returns the room |
| E-14 | Remove A from the room: `rooms/current` → 404, A not banned; repeating → `changed=false` |
| E-15 | Reset nickname: `/me` → `Player <id>`; a roommate receives `room.state` with it |
| E-16 | `/rooms/live` lists a passworded room with `has_password: true` and the raw body has no `password`; quarantine it → the member receives `room.closed` reason `quarantined`; `/rooms/live` no longer lists it; quarantining again → 404 |
| E-17 | Dice from a real game: 1 human + 3 bots started; collect `dice_rolled` events over WS until ≥ 3 rolls (fast clocks, timeout 30 s); quarantine; the dice report for today: `rolls` delta ≥ the observed rolls, Σ`sums.observed` = `rolls`, Σ`faces.observed` = 2 × `rolls`, 11 sums / 6 faces |
| E-18 | All 6 reports 200 + schema-valid for the default range, for `tz_offset=480` and for `tz_offset=-720` |
| E-19 | Validation: `from>to` 400, 400-day span 400, `sort=id;DROP TABLE users` 400, `q=%' OR 1=1 --` 200, then `/users` still works and `total` is unchanged |
| E-20 | `/games?status=abandoned` contains the quarantined game; `/games/{id}` seats have kinds; the raw body contains none of `"hand"`, `"dev_deck"`, `"resources"`, `"init_json"`, `"state_json"` |
| E-21 | `/audit` newest first includes `login_ok`, `ban`, `unban`, `quarantine_room`; `?action=ban` returns only bans; `?limit=101` → 400 |
| E-22 | `/system` schema-valid; `config.env = development`; the raw body contains neither the admin password nor `postgres://` nor `"dsn"` |
| E-23 | Production refusal: run the server binary with `CATAN_ENV=production CATAN_ADMIN_ADDR=127.0.0.1:<p> CATAN_ADMIN_PASSWORD=<pw>` → exits ≠ 0 within 10 s; output names `CATAN_ADMIN_PASSWORD` and never contains `<pw>` (bootstrap mode only) |
| E-24 | Admin disabled: a second server without admin vars (fresh temp DB, free ports) → `/healthz` 200, TCP connect to the would-be admin port refused, public `/api/admin/v1/session` 404 (bootstrap mode only) |
| E-25 | Body limits on the admin: 17 KiB ban body → 400; unknown field → 400 |
| E-26 | `POST /users/{id}/ban` with `Origin: https://evil.example` → 403 |
| E-27 | Admin response headers: CSP contains `frame-ancestors 'none'`, `Cache-Control: no-store` |
| E-28 | (`CATAN_E2E_FULL=1` only) after `TestFullGame`: games report `outcomes.finished` delta ≥ 1; wins report `winner_kind.human + bot = finished_games` |
| E-29 | PostgreSQL: the whole admin suite runs green under `CATAN_E2E_DB_DSN` / `make -C e2e compose-postgres` (no PG-specific code; proves dialect portability) |

**E-02 decision:** the suite logs in **once**, at the first admin use (an `adminToken(t)` helper behind
`sync.Once`), and reuses that token. E-01 does its own login and logout. Only E-02(b) deliberately trips the
per-IP limiter, and it lives in `e2e/admin_zz_lockout_test.go` as the last test declared in the last file (Go runs
tests in source order). Nothing after it needs a new admin login. It stays far below the global 20-failure lockout.

### 12.6 Security cross-check (every threat → the cases that prove the control)

| ID | Threat | Cases |
|---|---|---|
| S-01 | Admin reachable on the public port | A-51, E-03, E-24 |
| S-02 | Admin on without a credential / weak credential in production | A-02, A-04, A-07, E-23 |
| S-03 | Brute force | A-18, A-19, E-02 |
| S-04 | Network exposure | A-09, A-52 |
| S-05 | Player → admin escalation | A-50, E-04; admin → player: E-05 |
| S-06 | Token leakage via URL/logs | A-54, A-66, A-13 |
| S-07 | SQL injection / dynamic SQL | A-25, A-56, E-19 + review: `grep -nE 'Sprintf\(.*(SELECT\|WHERE\|ORDER)' backend/internal` is empty |
| S-08 | XSS in the admin UI | F-06, F-19, A-53 |
| S-09 | CSRF | A-60, E-26 (+ no cookies by design) |
| S-10 | Hidden-information leak | A-40, E-20, §8.4 schema guard (A-65) |
| S-11 | Unbounded input / DoS | A-55, A-56, A-57, A-59, A-34, A-64, E-25 |
| S-12 | Banned user keeps access | A-23, A-44, A-45, E-09, E-11 |
| S-13 | Secret disclosure in system/config/errors | A-04, A-06, E-22 |
| S-14 | Unaudited moderation | A-66, E-21 |
| S-15 | Weak randomness | review: `grep -rn "math/rand" backend/internal/admin backend/internal/adminapi` is empty; tokens via `auth.NewToken` |

## 13. README outline (for the final docs run)

Add a section **"Harbourmaster (admin)"** to the root `README.md` after the server section, plus a full
`admin/README.md`:
1. **What it is**: one line ("a private operator console for the CatIsland server: live tables, analytics,
   moderation") plus one dashboard screenshot (`docs/screenshots/admin-dashboard.png`, captured by the integration
   run with headless Chrome against `make dev` and seeded data).
2. **Features**: Dashboard; Analytics (activity, games, dice fairness, wins, economy, bots & pace); Users (search,
   ban/unban, force logout, remove from room, reset nickname); Rooms & games (live tables, quarantine, history);
   Audit log; System.
3. **Enable it**: generate the hash (`echo -n '<long password>' | dist/catan-server -admin-hash`), set
   `CATAN_ADMIN_ADDR`, `CATAN_ADMIN_PASSWORD_HASH_FILE`, `CATAN_ADMIN_WEB_DIR`. Reach it through an SSH tunnel
   (`ssh -L 8081:127.0.0.1:8081 host`, then open `http://127.0.0.1:8081/`). Docker: publish `127.0.0.1:8081:8081`
   and set `CATAN_ADMIN_ALLOWED_CIDRS` to the compose subnet. Link to DEPLOYMENT.md.
4. **Run locally**: `make dev`, then open `http://127.0.0.1:8081/` with password `harbourmaster-dev`.
   `pnpm -C admin dev` for UI work.
5. **Security note**: off by default; separate listener never proxied by Caddy; bcrypt (cost ≥ 12) in production;
   the plaintext password is refused outside development; loopback-only by default; every action audited; no
   hidden game information is ever shown.
6. **Data notes**: concurrency and last sign-in exist only from the release that introduced the admin onward; what
   is approximated (players seated).

## 14. Workpackage definition (to register in docs/WORKPACKAGES.md under "After v0.2.0")

```markdown
### WP9 — admin · branches `feat/admin-backend`, `feat/admin-ui`, `feat/admin-e2e` (one working tree, three tracks)

The operator had no console: health, players and moderation meant SQL on the server. The Harbourmaster adds a
private admin on its own listener (docs/ADMIN-DESIGN.md).

**Owns:** Track A `backend/**` and the contract's admin additions (`contracts/openapi.yaml`,
`contracts/CHANGELOG.md`, `contracts/examples/Admin*.json`, `contracts/contracts_test.go`); Track B the new
`admin/**`; Track C `e2e/**`. The integration run owns the root `Makefile`, `README.md`, `docs/ARCHITECTURE.md`,
`docs/SECURITY.md`, `docs/DEPLOYMENT.md`, this entry, `deploy/**`, `.github/**`, `.dockerignore`, `.gitignore`.
**Builds:** contract 1.2.0 (additive admin API + 403 on the two logins); migration 0002 (ban fields, last sign-in,
audit, ops samples, indexes); the admin listener (off by default, bcrypt credential, development-only plaintext,
loopback-only CIDR gate, in-memory sessions with idle/absolute expiry and lockout); read-only analytics handle with
caps, timeouts and cache; ban/unban/revoke/remove/reset/quarantine with player-lifecycle semantics and audit; the
Harbourmaster SPA (Vite + vanilla TS, in-house SVG charts, Night Harbour design system); e2e of every route and
the security gates.
**Definition of done**
- `make contracts-check`, `make -C backend check`, `make -C admin check`, `make -C e2e check` green, then the root
  `make check` (with `admin` in `COMPONENTS`); `make -C backend test-pg` and `make -C e2e compose-postgres` green.
- Every case of docs/ADMIN-DESIGN.md §12 implemented and passing (A-01…A-68, F-01…F-22, E-01…E-29), §12.6 reviewed.
- The public listener answers 404 for `/api/admin/*`; the admin is unreachable with no `CATAN_ADMIN_ADDR`.
- Screenshots of the dashboard, the dice tab and the user detail on `make dev` with seeded data.
```

## 15. Parallel ownership (Tracks A, B, C run simultaneously in one working tree)

| Path | Owner | Notes |
|---|---|---|
| `backend/**` (all Go, migrations, `cmd/`) | **A** | Only A runs `make -C backend …`. No new module deps. |
| `contracts/openapi.yaml` | **A** | Additive 1.2.0 (§8.4). |
| `contracts/CHANGELOG.md` | **A** | Entry verbatim from §8.4. |
| `contracts/examples/Admin*.json` (new) | **A** | From §8.3, completed to full arrays. |
| `contracts/contracts_test.go` | **A** | Key-schema list + hidden-info guard. |
| `admin/**` (new directory, incl. its `Makefile`, `package.json`, lockfile, `.gitignore`) | **B** | B never edits outside `admin/`. Fixtures are copied from §8.3, not read from `contracts/`. |
| `e2e/**` (`admin_*_test.go`, `main_test.go` bootstrap env, `client_test.go` helpers, `Makefile`, `go.mod/go.sum` if needed) | **C** | C writes against this spec. Its tests compile (`go vet`) without A, and pass once A lands (run in integration). |
| Root `Makefile` (`COMPONENTS += admin`, `admin-check`, `build`/`dist`/`dev` admin env, `clean` adds `dist/admin admin/dist`) | **Integration** | |
| `README.md`, `docs/ARCHITECTURE.md` (§2 layout, §3 data model, §5 admin note), `docs/SECURITY.md` (§1 rows of §4.6, §3 admin checklist), `docs/DEPLOYMENT.md` (§1 env rows of §4.4, an admin section: tunnel, compose port publish `127.0.0.1:8081:8081`, CIDR, hash), `docs/WORKPACKAGES.md` (WP9 of §14) | **Integration** | |
| `deploy/**` (Dockerfile copies `dist/admin` and sets `CATAN_ADMIN_WEB_DIR`; compose: commented admin env + loopback port publish; k8s: no change except an optional commented env) | **Integration** | Admin stays **off** in every shipped manifest. |
| `.github/**` (CI job runs `make -C admin check`), `.gitignore`, `.dockerignore` (keep `admin/node_modules` out) | **Integration** | |
| `docs/ADMIN-DESIGN.md`, `docs/ADMIN-UI-RESEARCH.md` | **frozen** for A/B/C | Integration may append a "Deviations" section. |
| `web/**`, `android/**`, `research/**`, `AGENTS.md`, `.agents/**`, `CONTRIBUTING.md` | **nobody** | Untouched by this feature. |

Cross-track interfaces are only: (1) the HTTP API of §8 (A ↔ B, A ↔ C), (2) the env vars of §4.4 (A ↔ C bootstrap,
integration `make dev`), (3) `CATAN_ADMIN_WEB_DIR` pointing at `dist/admin` (A ↔ B, wired by integration). No track
imports another track's files.

**Integration run checklist** (after A, B, C report done):
1. Root `Makefile` changes, then `make check`. Fix only wiring; send behavioural mismatches back to the owning track's
   files.
2. Diff `admin/src/fixtures/*.json` against `contracts/examples/Admin*.json`; any shape drift is resolved in favour
   of the contract (update the fixture and types).
3. `make -C e2e check` green with A's server. `make -C backend test-pg`, `make -C e2e compose-postgres`.
4. `make dev`, seed with a few bot games (one human + bots, let the clock auto-play), take the README screenshots.
5. Docs and deploy updates of the table above; WP9 status table.

## 16. Risks

| Risk | Mitigation |
|---|---|
| Admin scans stalling the game on SQLite | Separate read-only handle (D5), 5 s timeouts, caps, 60 s cache, newest-first scans. A-35 proves read-only. |
| Analytics slow at large scale | Caps + `truncated` flag in the UI; the future rollup tables (§2.2). |
| Tracks drift on JSON shapes | §8.3 is normative. A validates responses against the contract (A-58), C validates against the contract, integration diffs B's fixtures (§15). |
| Operator exposes the admin port carelessly | Off by default, loopback CIDR default, bcrypt ≥ 12 in production, lockout, audit. DEPLOYMENT shows only `127.0.0.1:` publishing. |
| Operator forgets the password | Generate a new hash with `-admin-hash` and restart. Sessions are in memory anyway. |
| `backdrop-filter` cost on weak GPUs | One blur layer per pixel, reduce-transparency fallback, no blur on table rows or charts. |
| Ban races an in-flight request | At most one already-authenticated request completes. Documented (§7.3). |
| e2e flakiness waiting for dice | Event-driven (WS `dice_rolled`), fast clocks, a 30 s ceiling, delta assertions. |
| A restart loses admin sessions | By design (A1). The UI redirects to login with "Session expired". |
| Fixed-offset day buckets around DST | Accepted (A2). The owner's zone has no DST. |

## 17. Buildability check (done while writing this spec)

- Every column referenced in §7 exists in `0001_init.sql` or is added by §5.1 (`banned_at`, `ban_reason`,
  `last_login_at`, `admin_audit.*`, `ops_samples.*`). The checked `state_json` keys (`phase`, `round`,
  `turn_order`, `config.players`, `config.max_rounds`, `winner`, `longest_route`, `largest_army`,
  `players[].knights`, `players[].route_length`) and the `action_json` keys were read from real rows in
  `data/dev.db`.
- Every endpoint of §8.2 maps to a query in §7 or an in-memory call that exists or is specified in §9 (`hub.Count`,
  `hub.Connected`, `hub.Disconnect` exist; `Manager.Leave`, `ProfileChanged`, `actor.quarantine` exist;
  `AdminSnapshot`, `AdminCounts`, `AdminQuarantine`, `UserRoomNumber` are thin new wrappers around the existing
  `actors()`, `room()`, `userRoom()`, `call/post`).
- Portability: no JSON SQL functions, `LIKE … ESCAPE '\'` and integer division behave the same on both engines,
  `GROUP BY 1`/`ORDER BY 4` positional references work on both, and the only dialect-specific statement is the DB
  size (§7.6), kept in the `dialect` value.
- The frontend route table (§10.3) covers every page of §2.1 and §11.7, and every page has its fixture in §8.3.
- Tracks are disjoint by path (§15). The only shared resources are the spec, the HTTP contract and the env var
  names, all fixed here.

## 18. Deviations and clarifications (integration run, 2026-12-20)

Recorded by the integration run (§15 allows it to append here). Track-level decisions are in
`ADMIN-NOTES-TRACK-{A,B,C}.md`. The evidence for each item is in [ADMIN-VERIFICATION.md](ADMIN-VERIFICATION.md).

| # | Where | Clarification or amendment | Code / test change |
|---|---|---|---|
| I-1 | §7.1 W8, §7.2 R1 | **Spec clarification.** The per-day `games_finished` in `series_14d` and in the activity days is a *start-day cohort*: games started that day that have since finished, as the SQL sketches say (`GROUP BY` start day and status). The W4 tile (`today.games_finished`) counts by `finished_at`. The two differ only for games that cross local midnight. Both are correct, but a legend that just said "Finished" next to a tile with the same word invited a false comparison. | Backend unchanged (it matches the spec). The SPA legend now reads "Of those, finished", and the chart's accessible label says "Games started per day …, and how many of them have finished". |
| I-2 | §8.3 `AdminLiveRoom.seats`, E-16 | `seats` lists **occupied seats only** (contract: kind `human` or `bot`, as in the §8.3 example). E-16 had expected one entry per `max_players`. | `e2e/admin_rooms_test.go` now expects 2 seats (owner + guest) for the 3-seat lobby. |
| I-3 | §4.3 step 8, §8.1 | **Amendment.** An admin query string that `net/url` cannot parse (a raw `;`, a bad `%` escape) is refused with **400 `invalid_argument` "malformed query string"**, after authentication. Before this, Go silently dropped the bad pair, so an unencoded `?sort=id;DROP TABLE users` ran with the *default* sort and returned 200. No injection was possible (the value never reached SQL, and the whitelist still applied), but validation failed open. E-19 missed it because Go clients percent-encode `;`. | `requireAdmin` in `internal/adminapi/middleware.go`; cases in `TestUserParams`. |
| I-4 | §12.5 E-29 | E-29 is proven by the whole e2e suite against the **bootstrapped** server on PostgreSQL 18 (`make -C e2e run CATAN_E2E_DB_DSN=…`), not by `make -C e2e compose-postgres`: the shipped compose files keep the admin off, so the admin cases would skip there (Track C note 10). | None. |
| I-5 | §15 (other suites) | Two existing suites had to learn about the admin. The Android `ContractFixturesTest` iterates every contract example, so it now skips `Admin*` (the app never calls the admin API). `e2e/meta_test.go`'s second server copied the bootstrap env, admin port included, and failed to bind; it now runs with the admin off. | `android/…/testing/Fixtures.kt`, `e2e/meta_test.go`. |
| I-6 | §4.4, DEPLOYMENT §8 | Confirmed on Docker Desktop: the container's admin listener sees the bridge gateway as the peer. A loopback-published `127.0.0.1:8081:8081` therefore gets 403 with the default CIDRs and works with `CATAN_ADMIN_ALLOWED_CIDRS=172.16.0.0/12`, which is the documented recipe. | None (docs). |
| I-7 | outside admin scope | The public `internal/httpapi` test harness never validated responses against the contract (Track A's finding). It now routes on path and query like the admin harness, and `TestHarnessRoutesEveryPublicOperation` guards that. The full httpapi suite passes, so the public API shows **no drift** from the frozen contract. | `internal/httpapi/harness_test.go`. |
| M-1 | §11.4, §11.5 | **Amendment: signature motion pass** (2026-12-21, owner order). The eight effects of the reference video 《被这些交互动效狠狠拿捏了！》 (8 种交互动效拆解), each placed where it helps an operator, triggered only by a user action (never by a poll or auto-refresh), animating only transform / scale / opacity / clip-path. Code: `src/ui/fx/` (pure `spring.ts`, `frames.ts`, `particles.ts`; DOM in `fx.ts`), `src/styles/fx.css`. **01 液态融合 Liquid Morph** → segmented thumb (an SVG goo filter lets a droplet pinch off the old slot) and the analytics tab underline (leading edge races ahead, trailing edge catches up, across the tab route's re-mount): makes the active filter's move legible. **02 粒子消散 Particle Dissolve** → a moderation modal after a successful confirm and a toast closed with ×: grid-sampled colours, wiped right→left, drifting up-right, one ≤ 2 200-particle canvas destroyed after ~760 ms; Cancel/Esc and toast auto-dismiss stay quiet fades. The video's "undo replays the particles back" is not used: moderation has no undo (unban is a separate, audited action). **03 动态岛变形 Dynamic Island Morph** → the command palette grows out of the topbar search pill, width first and height 80 ms later on a soft spring (also on ⌘K, so it always reads as "search opened"). **04 空间折叠 3D Fold** → audit timeline details unfold row by row along alternating creases (perspective 540 px, crease shadow fading). **05 流光边框 Border Beam** → two beams (lagoon, gold) 180° apart, 2.37 s a lap, around the login card while signing in and the moderation modal while its action is in flight; they fade out when it settles. **06 弹性果冻 Jelly Bounce** → every button, segment, tab, nav item, palette row and legend chip: squash on press (scaled to the element), release on a real spring (k 380, c 14: ~30 % overshoot, so the axes swap in counter-phase). **07 层叠卡片 Card Stack** → the toast stack is a deck: newest in front, older ones peek 10 px and shrink 5 %, fanned out on hover/keyboard focus, the next one springs forward when the front leaves. **08 径向主题切换 Circular Reveal** → the app is dark-only (a light theme is a §2.2 non-goal), so the technique, a circle growing from the exact press point while content stays in place, reveals the modal's dimmed focus layer; the owner's "深色模式指尖扩散" is also the luminous fingertip ripple from the press point on every pressable element. The existing card spotlight remains the cursor light. Accessibility: under `prefers-reduced-motion` every effect is off (no canvas, no WAAPI, static beam border, instant thumb); under `prefers-reduced-transparency` the ripple and the beam halo are off. Zero new dependencies; CSP unchanged (WAAPI and CSSOM only). | `src/ui/fx/**`, `src/styles/fx.css`, tokens `--spring*` (generated from `spring.ts`; a test keeps them equal), toast/modal/palette/inputs/shared/login wiring; F-30 cases in `src/ui/fx/fx.test.ts`. |
| M-2 | §10.6, F-20 | **Amendment: CSS budget 60 → 68 KB raw.** The motion pass adds ~4.8 KB (63.4 KB built, 14.2 KB gzip), mostly the two 33-point `linear()` spring easings and the effect rules; 60 KB had 1.4 KB left. 68 KB keeps ~7 % headroom so the guard still flags real growth. JS stays well inside 180 KB (132 KB). | `scripts/verify-dist.mjs` `CSS_BUDGET`, its test, `admin/README.md`. |
