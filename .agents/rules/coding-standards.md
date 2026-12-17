# Coding standards

## All languages
- Lines ≤ 120 chars. Small, focused functions. Match the surrounding code's idiom and comment density.
- Public APIs documented (Go doc comments, KDoc, TSDoc). Comments say *why*, not *what*.
- Imports at the top of the file; none inside functions.
- No new dependency without a one-line justification in the commit body; prefer the stdlib.
- Validate at the boundary (HTTP handler, UI input), trust typed values inside.

## Go (`backend/`, `contracts/`, `e2e/`)
- gofmt/goimports; `golangci-lint` config in `backend/.golangci.yml` must pass with 0 issues.
- Errors wrapped with `%w` and context (`fmt.Errorf("load room %s: %w", n, err)`); compare with `errors.Is/As`.
- `context.Context` first parameter for anything doing I/O. No package-level mutable state.
- Table-driven tests; `-race` clean. Tests use real SQLite (temp file), not mocks of the store.
- `internal/game` and `internal/bot`: pure functions over values; no `time`, `math/rand`, `crypto/rand`, `os`,
  `net`, `log`. Return new state; never mutate inputs (copy slices/maps before writing). Topology comes from the
  embedded `island.json` tables only; the engine never computes hex geometry.
- HTTP: stdlib `net/http` patterns (`mux.HandleFunc("POST /api/v1/rooms", …)`), JSON via one shared decode helper
  that enforces size limit + `DisallowUnknownFields`.
- Logging: `log/slog` JSON; never log tokens, ID tokens, passwords, development deck order, or another seat's hand.

## Kotlin (`android/`)
- Official Kotlin style; Compose UI state hoisted into ViewModels exposing `StateFlow`.
- Landscape-only: every screen, dialog and sheet is laid out for a landscape phone (iPhone SE-class height is the
  design floor). The manifest locks `screenOrientation="landscape"`; never branch on portrait.
- Screens render from the server `GameView` (incl. `legal_actions`, `timer`, `pending_trade`); no duplicated rule
  logic. Animations never lock input and never run longer than the server's animation grace (1.5 s).
- Network models mirror `contracts/openapi.yaml` field names (`@SerialName`), `ignoreUnknownKeys = true`.
- Coroutines with structured concurrency (`viewModelScope`); no `GlobalScope`.

## TypeScript (`web/`)
- `strict` TS, no `any`. Prettier formatting. DOM text via `textContent`, never `innerHTML`.
- No runtime dependencies unless essential; assets self-hosted.
