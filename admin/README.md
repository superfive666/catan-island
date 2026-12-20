# Harbourmaster

The operator console for CatIsland: live tables, players and moderation, game history, analytics, the audit log
and system health. It is a Vite + TypeScript single-page app with no runtime dependencies. The Go server serves the
built files on the admin listener from `CATAN_ADMIN_WEB_DIR`, and the app talks only to `/api/admin/v1`. The design
is in [docs/ADMIN-DESIGN.md](../docs/ADMIN-DESIGN.md) (§7 pages, §8 API, §10 frontend, §11 visual system).

## Commands

| Command               | What it does                                                                                                         |
| --------------------- | -------------------------------------------------------------------------------------------------------------------- |
| `make setup`          | `pnpm install --frozen-lockfile`                                                                                     |
| `make check`          | lint (tsc + prettier) + unit tests (vitest, happy-dom) + production build + `verify-dist`, copied to `../dist/admin` |
| `pnpm dev`            | dev server, proxies `/api/admin` to `http://127.0.0.1:8081` (the admin listener that `make dev` starts)              |
| `pnpm dev:mock`       | dev server that answers `/api/admin/v1` from `src/fixtures/` (password `harbourmaster-dev`)                          |
| `pnpm dev:mock-empty` | the same with the empty fixtures (a brand-new island: every chart in its empty state)                                |
| `make fmt`            | prettier --write                                                                                                     |

The mock is a dev-server middleware (`scripts/mock-api.ts`). It never reaches a production build. It adds
250–600 ms of latency so skeletons and transitions are visible. User `#6` answers as banned and `#999` as a 404.

## Rules the bundle is held to

`scripts/verify-dist.mjs` runs after every build and fails it when:

- `index.html` has an inline script, inline style, `style=` attribute, inline handler, a cross-origin load, or no
  CSP meta tag (the admin header of §4.3 minus `frame-ancestors`);
- any JS uses `innerHTML`, `outerHTML`, `insertAdjacentHTML`, `document.write`, `eval(`, `new Function` or
  `setAttribute("style"`, or names an external URL other than the SVG namespace;
- any CSS uses an external `url()` or `@import`;
- any file contains the official game's name;
- `fonts/OFL.txt` is missing, JS is over 180 KB or CSS is over 68 KB (raw).

In code this means: build DOM with `h()`/`s()` from `src/ui/dom.ts` (`createElement` + `textContent`), set dynamic
styles only through `setVars()` (`style.setProperty`), and colour charts with `c-<key>` classes, never inline colours.
Server text, including nicknames and reasons, is always rendered as text.

## Layout

```
src/api/        client (bearer, 15 s timeout, error shape, 20 s GET cache), endpoints, §8.3 types
src/app/        router (hash routes, guard, safe `next`), shell, session, poll, store
src/charts/     in-house SVG renderers: bar, line, stacked, donut, matrix, sparkline, gauge, table fallback
src/ui/         dom helpers, format, strings (all copy), icons, motion, components/
src/pages/      one module per route: mount(el, ctx) returns its cleanup
src/styles/     tokens → base → layout → components → charts → pages → motion
src/fixtures/   the §8.3 examples (+ `.empty` variants), used by the tests and the mock
```

Tests live next to the code (`*.test.ts`) and cover F-01…F-22 of the design's §12.4.
