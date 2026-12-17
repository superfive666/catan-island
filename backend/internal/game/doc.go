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
// This package is a scaffold: types and the island loader are real, the rules are not implemented yet (wp/backend,
// docs/WORKPACKAGES.md). Engine entry points return ErrNotImplemented until then.
package game
