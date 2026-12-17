# Review checklist

Walk this on every PR (agents: before declaring a task done) and paste the result in the PR/report.

- [ ] Scope: only paths owned by this workpackage changed (docs/WORKPACKAGES.md).
- [ ] `make check` green (or component `check` + `make contracts-check`); new behavior has tests.
- [ ] Rules: engine behavior matches docs/GAME-RULES.md; engine/bot still pure and deterministic.
- [ ] Server rules: timers, animation grace, the turn hard cap and the bot watchdog behave as in
      docs/ARCHITECTURE.md §6; no path can leave a seat waiting forever.
- [ ] Contracts: responses/messages conform to `contracts/openapi.yaml`; any contract change is additive, has an
      example, and is logged in `contracts/CHANGELOG.md`. `island.json` changes go through its generator.
- [ ] Security: docs/SECURITY.md §3 lines relevant to the diff are satisfied (authz, isolation, validation, secrets).
- [ ] Hidden information: no view, event or log line leaks another seat's hand, dev cards, or the deck order.
- [ ] Errors: client-facing errors use `ErrorCode` values; no internals leaked; invalid input → 4xx, not 500.
- [ ] Simplicity: no speculative abstractions, dead code, or unused config; names match existing patterns.
- [ ] Docs: if behavior diverges from a doc, the PR says so explicitly (orchestrator updates docs).
- [ ] Commits: logical, conventional, no secrets or machine-local files.
