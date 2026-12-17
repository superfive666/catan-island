// Package game is the pure rules engine of docs/GAME-RULES.md.
//
// The contract (GAME-RULES §13) is three pure functions:
//
//	NewGame(config, turnOrder, layout, devDeck) -> (State, error)
//	Apply(State, Action) -> (State, []Event, error)
//	ViewFor(State, seat) -> View
//
// No clock, no randomness, no I/O and no logging: every random input (turn order, layout, deck order, dice, steal
// index) arrives as data drawn by the server, and the input state is never mutated. Replaying a stored action log
// from the stored init reproduces the stored state byte-for-byte. Island topology comes only from the embedded
// data/island.json (a byte-identical copy of contracts/island.json, kept in sync by `make contracts-sync`).
//
// Files follow the chapters of GAME-RULES: setup.go (§1), engine.go (§2.2 layout validation, §3 who may act,
// §13 Replay), turn.go (§3 roll and end turn, §4 production, §5 robber, §10 win), trade.go (§6), build.go (§7, §9
// longest route), dev.go (§8, §9 largest army), legal.go (§3 legal actions), view.go (§11 views and redaction),
// errors.go (§14).
package game
