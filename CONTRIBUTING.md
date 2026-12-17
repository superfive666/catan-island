# Contributing

1. Branch from `main` (`feat/<topic>` or the workpackage branch in docs/WORKPACKAGES.md).
2. Keep to one component per change where possible; contract changes are additive and logged in
   `contracts/CHANGELOG.md`.
3. Rule changes start in `docs/GAME-RULES.md`, then tests, then engine/bot (`.agents/skills/engine-change/SKILL.md`).
   Server rules (timers, bot watchdog, view decoration) start in `docs/ARCHITECTURE.md` §6.
4. `make check` must be green. Reviewers walk `.agents/rules/review-checklist.md` and `docs/SECURITY.md` §3.
5. Conventional commit messages; no secrets or machine-local files.
