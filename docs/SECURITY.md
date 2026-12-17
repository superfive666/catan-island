# Security

Same mechanisms as the sister monopoly project (opaque sessions, room numbers and passwords, server authority,
no cookies); the threats specific to this game are hidden hands, the development deck, and the steal.

## 1. Threat model

| Asset | Threat | Primary control |
|---|---|---|
| Accounts / sessions | Forged or replayed Google ID token; stolen session token | Full OIDC verification (§3); opaque hashed sessions with TTL + logout |
| Room privacy | Joining/observing other rooms; brute-forcing 6-digit passwords | Membership derived server-side; 404 for non-members; per-user join rate limit |
| Game integrity | Client-chosen dice or steal, acting for another seat, out-of-turn or replayed actions | Server draws dice and steal index (`crypto/rand`); actions carry no seat; seat ↔ user mapping from the session; engine legality; `expected_version` |
| Hidden information | Seeing other hands, other seats' development cards, the deck order, or a stolen card's type | `ViewFor` per seat (GAME-RULES §11); events redacted per recipient; deck order only in `games.init_json`, never in a view, event, log or response |
| Fair bots | Bots that read hidden state | `bot.Decide` receives only its own seat's view |
| Trade integrity | Changing terms between accept and confirm; trading cards one no longer holds | Proposer confirms one seat's *current* answer; engine re-checks both hands at confirm and moves all cards in one step |
| Stats integrity | Inflating wins | Records written only by the server at game end, after the stored log replays to the live state |
| Availability | Oversized bodies, WS floods, room-number exhaustion, write loops, stalled turns | Body/WS read limits; per-IP login limit; per-user write/action limits (`429 rate_limited`); idle-room reaper; one active room per user; turn hard cap and bot watchdog (ARCHITECTURE §6) |
| Secrets | Leaked keystore, OIDC config, DB DSN, DB backups (deck orders of running games) | Env/secret mounts only, gitignored, never logged; backups handled like the live DB |
| Dev mode | Dev login reachable in production | Route only registered when `ENV=development` ∧ `AUTH_DEV_LOGIN=true`; startup refuses it in production |

Out of scope for v1: anti-cheat beyond server authority (e.g. collusion between friends at one table), multi-region,
account deletion UI (manual DB op).

## 2. Trust boundaries

Untrusted: everything from clients (body, path, query, headers except the verified bearer token), WebSocket peers,
the APK on a user's device. Trusted: the server process, its DB, Google's JWKS fetched over TLS.

## 3. Review checklist (enforce on every PR; reviewers tick each applicable line)

**AuthN / OIDC**
- [ ] ID tokens verified with go-oidc against the configured issuer's JWKS: signature (RS256 only), `iss`,
      `exp`/`iat`, `aud` ∈ `CATAN_OIDC_CLIENT_IDS`. Empty allowed-audience list ⇒ Google login rejected.
- [ ] Users keyed by `sub` only; email/name never used as identity.
- [ ] Session tokens from `crypto/rand` (32 bytes); only the SHA-256 is stored and looked up; expiry enforced;
      logout deletes the row.
- [ ] Dev login: not registered unless `ENV=development` and the flag; startup fails if combined with `production`.
- [ ] Token never accepted from the query string; never logged (redact `Authorization`).

**AuthZ / room isolation**
- [ ] Caller identity comes only from the auth middleware context, never from body/path/headers.
- [ ] Every room-scoped handler loads the room **and** checks the caller holds an active seat in it; failure ⇒ 404.
- [ ] Owner-only routes (`bots`, `seats/{seat}`, `start`) check `room.owner_id == caller`. An owner who leaves a
      running game loses the role in the same transaction (it passes to a remaining human), so a leaver never
      keeps owner rights over a room they are not seated in.
- [ ] Game actions: the acting seat is derived from the caller ↔ seat mapping; the contract has no seat field and
      the decoder rejects unknown fields. `confirm_trade{seat}` names the *counterparty*, validated by the engine.
- [ ] A seat with `left_game = 1` can never act again as a human, even if that user rejoins.
- [ ] WS subscription derived from the caller's active room; no client-supplied room id.
- [ ] One-active-room invariant enforced by DB partial unique indexes and handled as `409 already_in_room`.

**Game integrity and hidden information**
- [ ] Dice, steal index, turn order, island layout and deck order generated server-side with `crypto/rand`; the
      contract has no fields for them. No `math/rand` outside tests.
- [ ] Actions applied through the room actor only (no concurrent `Apply`); `expected_version` mismatch ⇒ 409.
- [ ] Engine stays pure (no I/O, clock, RNG, globals); new rules come with tests from GAME-RULES.md.
- [ ] `GameView` shows `resources`, `dev_cards` and full `vp` for the recipient only (everyone at `game_over`);
      others see counts and public VP. Events redact stolen resources and bought card types per recipient.
- [ ] Deck order never appears in a view, event, log line or error; `init_json` is read only by the actor.
- [ ] Bots get `ViewFor(state, seat)`, never the state.

**Input validation** (reject with 4xx `invalid_argument`, never 500)
- [ ] JSON bodies ≤ 16 KiB, unknown fields rejected, single JSON value.
- [ ] Room number `^[1-9][0-9]{5}$`; password absent or `^[0-9]{6}$` (ASCII only); `max_players` 3–4;
      `max_rounds` 20–100; seat 0–3; hex 0–18; vertex 0–53; edge 0–71; victim −1–3; resource ∈ the five.
- [ ] Trade and discard counts 1–19 per resource, non-empty sides (schema); hand ownership, rates and the 5 offers
      per turn / 3 responses per offer limits are the engine's call (422).
- [ ] Nickname: trimmed, 1–20 runes, letters/digits/space/`_-`, no control chars; gender ∈ enum.
- [ ] Dev username `^[a-z0-9_]{3,20}$`.
- [ ] All SQL parameterized; no string-built SQL, no dynamic column/order names.

**Abuse limits**
- [ ] Auth endpoints: per-IP token bucket (client IP from `CATAN_TRUSTED_PROXIES` only; `0.0.0.0/0` refused).
      Join: ≤5 failed passwords per user per room per 10 min ⇒ 429.
- [ ] Action endpoint and room writes: per-user rate limit; `createRoom`/`updateMe`: stricter per-user write limit.
      All return `429 rate_limited`. WS: read limit 512 B, one connection per user, ping/pong timeout.
- [ ] Open rooms idle > 30 min closed by the reaper. Turns capped at `CATAN_TURN_HARD_CAP`; every bot call bounded
      by `CATAN_BOT_DEADLINE` with a legal fallback (ARCHITECTURE §6.1–§6.2).

**Secrets / config**
- [ ] No secrets in repo, images, logs or error messages. Keystore, DSN and OIDC ids via env/secret mount only
      (`CATAN_DB_DSN_FILE` preferred); config errors never echo secret values.
- [ ] `.env`, `*.jks`, `*.keystore`, `local.properties`, `.npmrc` stay gitignored.
- [ ] New dependencies are well-known, pinned via go.sum / pnpm-lock / Gradle catalog; justify any addition.

**Transport / headers / output**
- [ ] Production behind TLS (ingress/reverse proxy). Android: cleartext only for `10.0.2.2`/`localhost` in debug.
- [ ] Security headers on all responses: `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`,
      `X-Frame-Options: DENY`, CSP `default-src 'self'`.
- [ ] Error responses use stable codes; no stack traces, SQL or internal ids of other users.
- [ ] Landing page renders no user content (`textContent` only); Android renders nicknames as plain text only.
- [ ] Container runs as non-root, read-only root FS, only `/data` writable.

## 4. Reporting

Personal project: open a private GitHub security advisory on `superfive666/catan-island`.
