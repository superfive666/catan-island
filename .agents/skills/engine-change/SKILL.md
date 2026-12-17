---
name: engine-change
description: Change or add a CatIsland game rule safely (docs -> tests -> engine -> bot -> contract). Use for any
  edit to backend/internal/game or backend/internal/bot behavior.
---

# Changing a game rule

1. **Spec first.** Edit `docs/GAME-RULES.md` (orchestrator-owned: in a workpackage run, propose the exact diff in the
   report instead) so the rule is precise enough to test: inputs, outcome, edge cases, error code (§14), and its
   provenance tag (**[Official]** / **[Variant]**).
2. **Failing test.** Add a table-driven case in `backend/internal/game/*_test.go`: build the minimal `State`, apply
   the `Action` with explicit dice / steal index, assert the resulting state and the emitted events.
3. **Engine.** Implement in `internal/game` keeping purity: no clock/RNG/I/O, copy-on-write state, topology only from
   the `island.json` tables.
4. **Legal actions.** Update `LegalActions` if the phase/action matrix (GAME-RULES §3) changed; clients light their
   buttons from it and the bot watchdog's fallback picks from it.
5. **Hidden information.** If the rule adds state, decide what `ViewFor` shows to the owner and to others (§11) and
   how its events are redacted; add a view test for both.
6. **Bot.** Make `internal/bot` handle the new decision, and make `bot.Fallback` still return a legal action for
   every phase; add a bot test for both.
7. **Contract.** New action/event/phase/field ⇒ additive edit to `contracts/openapi.yaml`, an example under
   `contracts/examples/`, an entry in `contracts/CHANGELOG.md`. Topology or constants ⇒ edit the generator in
   `contracts/island_test.go`, run `go test -run TestIslandGolden -update` in `contracts/`, then
   `make contracts-sync`.
8. **Prove determinism.** Run the seeded all-bot replay test and `make check`.
