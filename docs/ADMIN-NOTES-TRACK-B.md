# Admin Track B notes: Harbourmaster frontend

Track B built the admin SPA in `admin/**` against docs/ADMIN-DESIGN.md §7, §8.2–8.3, §10, §11 and §12.4. Nothing
outside `admin/` was edited except this file. This page lists where the build departs from the design, what the
integration run has to wire, and what is still open.

## State

- `make -C admin check` is green: tsc + prettier, 137 vitest cases (F-01…F-22) in 7 files, production build,
  `verify-dist` ok. Bundle: JS 122.6 KB raw (41.4 KB gzip), CSS 58.6 KB raw (12.9 KB gzip). Budgets are 180 / 60 KB.
- Every v1 page ships: login, dashboard (13 widgets), analytics (activity, games, dice, wins, economy, bots), users,
  user detail with all five moderation actions, live rooms with quarantine, games, game detail, audit, system,
  not found, plus the ⌘K / Ctrl+K command palette.
- Checked by hand against the mock in headless Chrome at 1440×900 and 1280×800, with full and empty fixtures. There
  were no console errors or warnings and no horizontal scroll on any route.

## Deviations from the design

| Design | Built | Why |
|---|---|---|
| §10.2 one file per component (`card`, `stat-tile`, `badge`, `pill`, `skeleton`, …) | Grouped into `basics.ts`, `states.ts`, `card.ts`, `chart-card.ts`, `table.ts`, `inputs.ts`, `range-picker.ts`, `modal.ts`, `toast.ts`, `palette.ts` | Small related pieces share helpers. Same API surface, fewer imports. |
| §10.2 `drawer` component | Not built | No v1 page needs one: audit rows expand inline and actions use the modal. |
| §10.2 `pages/analytics.ts` | `analytics.ts` (frame: tabs, range, refresh) + `analytics-tabs.ts` (one builder per tab) + `shared.ts` | Keeps each file focused. The tab builders are unit-testable without the page. |
| §10.2 fixtures named `overview.json`, `overview.empty.json` | Named after the schema: `AdminOverview.json`, `AdminOverview.empty.json`, … | Matches `contracts/examples/` file names, so the two can be diffed directly. |
| §10.2 vite config: dev proxy only | Proxy by default, plus a dev-only fixture middleware via `pnpm dev:mock` / `pnpm dev:mock-empty` (`scripts/mock-api.ts`) | Lets the UI run before the backend exists. It hooks only the dev server, so it never reaches `dist/`. |
| §7.1 dashboard data = `GET /overview` | `GET /overview` + `GET /rooms/live`, both polled every 15 s | W10 "Live tables" needs per-room seats, which the overview does not carry. |
| §7.1 W13 "Totals / admin activity" | Two cards, `data-widget="W13a"` (totals) and `W13b` (recent admin activity) | One card held too much at the 4-column span. F-11 counts 13 widgets with W13 as a pair. |
| §11 analytics range picker in the topbar | In a sticky sub-header under the tabs (range, presets, "as of", refresh) | The topbar has no room for it next to search, the live indicator and the clock at 1280 px. |
| §7.3 ban modal effects | Also fetches `GET /rooms/live` when the user is in a room | It can then say exactly what leaving does (seat freed, room closes, seat becomes a bot, game abandoned). |
| §11 tokens | Extra tokens: `--sea-line` (lines drawn in `--sea` had too little contrast), `--violet`, `--ink`, `--selection`, `--hexgrid`, `--grain` | All colours still live only in `tokens.css`. |
| §11.5 user-detail actions 2×2 | One action per row | At ≤ 1440 px the 4-column card cannot fit two "Remove from room…" sized buttons side by side. |

## Integration checklist

- **Root Makefile** (integration-owned): add `admin` to `COMPONENTS`. `make -C admin build` copies the build to
  `../dist/admin` (`OUT ?= ../dist/admin`). Add `dist/admin admin/dist` to `clean`. `make dev` should set
  `CATAN_ADMIN_WEB_DIR=./dist/admin`.
- **Serving**: the Go admin listener serves `dist/admin` from `CATAN_ADMIN_WEB_DIR` (`/assets/*` immutable, the rest
  no-cache). The app needs no server fallback rule because routes are hash-based. The CSP header of §4.3 must allow
  `img-src 'self' data:`: tokens use small `data:` SVGs for the hex grid and grain.
- **Dev proxy**: `pnpm dev` proxies `/api/admin` to `http://127.0.0.1:8081`. If `make dev` puts the admin listener
  elsewhere, change `vite.config.ts`.
- **Fixtures vs contracts**: a shape diff of `admin/src/fixtures/*.json` against `contracts/examples/Admin*.json`
  found no missing fields and no type mismatches. The fixtures only carry richer sample data (non-empty
  `fallback_games`, more audit `detail` keys, more `action_types` keys). If the contract changes, regenerate the
  fixtures and run `make -C admin test`.

## API calls the SPA makes (base `/api/admin/v1`)

| Call | Query / body | Used by |
|---|---|---|
| `POST /session` | `{password}`, no bearer | login |
| `GET /session` | – | shell (refresh expiry) |
| `DELETE /session` | – | sign out |
| `GET /overview` | `tz_offset` | dashboard (15 s poll) |
| `GET /analytics/{activity,games,dice,wins,economy,actors}` | `from`, `to`, `tz_offset` (sorted keys) | analytics (`bots` tab → `actors`) |
| `GET /users` | `q`, `status` (`all\|active\|banned`), `kind` (`all\|google\|dev`), `sort` (`created_at\|nickname\|games\|wins\|win_rate\|last_login_at`), `order`, `limit=25`, `offset` | users; palette uses `q` + `limit=6` |
| `GET /users/{id}` | – | user detail |
| `POST /users/{id}/{ban,unban,revoke-sessions,remove-from-room,reset-nickname}` | `{reason}` for ban, `{reason}` or `{}` for unban, `{}` otherwise | user detail |
| `GET /rooms/live` | – | rooms (10 s poll), dashboard W10, ban/remove effect preview |
| `POST /rooms/{number}/quarantine` | `{reason}` | rooms |
| `GET /games` | `status`, `from`, `to`, `tz_offset`, `sort` (`started_at\|duration\|actions`), `order`, `limit=25`, `offset` | games |
| `GET /games/{id}` | – | game detail |
| `GET /audit` | `action`, `target_type`, `target_id`, `limit=25`, `offset` | audit |
| `GET /system` | – | system (30 s poll), environment pill in the sidebar |

Every request sends `Authorization: Bearer <token>` (except login). The token is kept in `sessionStorage`
(`harbourmaster.token`) and never put in a URL. Errors are read from `{"error":{"code","message"}}`; any other body
shows "Unexpected response". 401 → login with `?expired=1`, 429 → toast, 503 on a report → "Narrow the range".
`X-Request-ID` is shown, with a copy button, on error cards.

## Assumptions

- `AdminSession` carries `expires_at` and `idle_timeout_seconds`. The sidebar countdown uses the earlier of the two
  and slides the idle part on every accepted request.
- `AdminSystem.config.env` is the environment label shown in the sidebar pill.
- Ids in routes match `^[1-9][0-9]{0,18}$` and room numbers `^[1-9][0-9]{5}$`. Anything else is a not-found page,
  or for `?highlight=` it is ignored.

## Leftovers

- CSS is at 58.6 of 60 KB. New styles should replace existing ones or the budget needs a decision.
- The mock ignores `q`, filters and sort (it always returns the fixture page), so search can only be checked for
  real against the backend.
- No end-to-end browser test of the SPA against the real server. That belongs to Track C / integration.
