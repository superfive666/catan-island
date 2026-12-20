# Contract changelog

Additive changes only after 1.0.0 (see docs/WORKPACKAGES.md). Newest first.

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

## 1.1.0
- Owner-picked turn clock (additive). `POST /api/v1/rooms/{number}/start` takes an optional body, the new
  `StartGameRequest` `{turn_seconds?}`: the length of this game's turn clock (ARCHITECTURE §6.0) in whole seconds.
  No body or `{}` keeps the server default (`CATAN_TURN_TIMEOUT`, 60 s) exactly as in 1.0.1, so old clients are
  unaffected. The server accepts 30 s (or its default, if an operator configured a shorter one) up to its turn hard
  cap (`CATAN_TURN_HARD_CAP`, 180 s by default); outside that, or a body that is not a `StartGameRequest`, is 400
  `invalid_argument` (the route gains a 400 response). Ownership is checked before the bounds: a non-member still
  gets 404 and a non-owner 403. A picked value is stored with the game, survives a restart and is locked: a second
  start is 409 `room_not_open` as before. Every other clock (setup, discard, robber, trade, the hard cap, the
  animation grace) is unchanged, and the turn clock keeps its pauses.
- New optional `turn_seconds` (new `TurnSeconds`: integer ≥ 1) on `Room`, present once a game has started, and on
  `GameView`, always sent by the server: the clock in effect for this game, so late joiners and reconnecting
  clients render the same value.
  Examples: `StartGameRequest.custom` / `StartGameRequest.default`, `Room.playing`; the `GameView.*` and
  `WsMessage.game-state-*` examples now carry `turn_seconds`. Rejected: `invalid/StartGameRequest.zero`,
  `.fractional`, `.string`, `.unknown-field`.

## 1.0.1
- Leaving a running game, specified (no schema change). The leaver is released at once: `rooms/current` is 404
  and `POST /api/v1/rooms` / `join` no longer answer 409 `already_in_room` for that room. When the owner leaves,
  `Room.owner_id` moves to the remaining human seated earliest, pushed as `room.state`; clients must not cache
  `owner_id` for the life of a room. `already_in_room` now holds exactly when `rooms/current` answers 200.
  Descriptions of `createRoom`, `leaveRoom` (204) and `Room` updated.

## 1.0.0
- Contract freeze. Every game schema is now the shape the engine (`backend/internal/game`) and the room's wire forms
  (`backend/internal/wire`) actually marshal; nothing was invented for clients.
  - Frozen: auth, profile, rooms, app, `GET /api/v1/island` (`Island`, now with a typed `IslandRules`), the action
    route, `GET …/game` and the WebSocket envelope. Error envelope `{"error":{"code","message"}}`; non-members get
    404 on every room-scoped route (no existence oracle). The action route checks, in order: 404, 400
    `invalid_argument`, 409 `version_conflict` (stale `expected_version`), 403 `not_your_turn`, then the GAME-RULES
    §14 codes as 422. `invalid_layout`, `invalid_dice` and `invalid_random` only fire on server-drawn data and are
    answered 500 `internal`, so they are not in `ErrorCode`.
  - `Action`: a closed `oneOf` with a `type` discriminator, one variant per shape, covering every GAME-RULES §3
    action. No variant has a field for the acting seat, the dice or the steal index (server-drawn, crypto/rand); a
    body carrying one is 400. `RespondTradeAction` requires `give`/`get` for `counter` and forbids them for
    `accept`/`reject`. `confirm_trade.seat` names the counterparty.
  - `GameView`: `ViewFor` fields plus the room's `timer` and per-seat `name`/`kind`/`auto_played`. `pending_trade`,
    `timer` and `legal_actions` are required (null / null / `[]` when idle). The GAME-RULES §11 visibility matrix
    is in the schema description. `LegalAction` documents its target field per type.
  - `GameEvent`: a `oneOf` with a `type` discriminator over every engine event, plus the room's `game_started` and
    `auto_played`. `produced` has a per-seat form and a shortage form. A confirmed trade emits two
    `trade_confirmed` events, one per direction. Redaction is per recipient: `stolen.resource` only for thief and
    victim, `dev_card_bought.card` only for the buyer.
  - `WsMessage`: connect order (`hello`, `room.state`, `game.state`) and "every `game.state` carries the full
    view" are in the description. `WsRoomClosed.result` (new `GameResult`: `winner_seat`, `reason`) comes only with
    reason `finished`.
  - Consistency checks: `backend/internal/wire/contract_test.go` plays seeded engine games (bots plus human-like
    trades), validates every seat's decorated `game.state` and every action's wire form against this file, decodes
    each action back to the same engine action, and requires every `ActionType`, `Phase`, engine event type and
    both sides of each redaction to have been seen. The contracts tests walk every `oneOf` variant: all objects are
    closed, and no game schema declares deck order, seed or steal index.
  Examples: real engine output in `GameView.move-robber`, `GameView.road-building`, `GameView.game-over`,
  `WsMessage.game-state-main`, `WsMessage.game-state-discard`, `WsMessage.game-state-trade-confirmed`, and
  `GameEvent.stolen-thief` / `GameEvent.stolen-bystander` / `GameEvent.dev-card-bought-buyer` /
  `GameEvent.dev-card-bought-others` (per-recipient pairs). Also `ActionRequest.*` for every action shape,
  `WsMessage.room-closed-result` and `Error.version-conflict` / `not-your-turn` / `invalid-argument`. Rejected: new
  `invalid/ActionRequest.*` (counter without terms, accept with terms, bank trade with counts, missing version, …),
  `invalid/GameEvent.*`, `invalid/GameView.missing-pending-trade`, `invalid/GameView.undeclared-player-field`,
  `invalid/WsGameState.null-events`, `invalid/LegalAction.unknown-target`, `invalid/WsRoomClosed.result-bad-reason`,
  `invalid/Error.engine-only-code`.
- Discipline from here on: only additive changes (a new optional field, a new endpoint, a new enum value at the
  end), made by the backend package, each with a matching example and an entry here. Anything else is a breaking
  change and goes to the orchestrator. Clients ignore unknown fields, event types and message types.

## 0.1.0 (draft)
- First draft, written from docs/GAME-RULES.md v1 and docs/ARCHITECTURE.md.
  - Stable: auth (Google OIDC, dev login, logout), profile, rooms (3–4 seats, `max_rounds` 20–100, optional
    6-digit password), APK metadata/download, health probes, the WebSocket envelope (`hello`, `room.state`,
    `game.state`, `room.closed`).
  - `island.json` + `GET /api/v1/island`: 19 hexes, 54 vertices, 72 edges, 9 port slots and the rule constants,
    generated by `island_test.go` from the hex geometry.
  - Skeleton (TODO(freeze) in openapi.yaml): `Action` (one variant per shape; no seat, dice or steal index from
    clients), `GameView`, `PlayerView`, `BoardState`, `LegalAction`, `GameEvent`.
  - Reconnect rule: `GameView` always carries `pending_trade`, `timer` (with the animation grace and the turn hard
    cap) and `legal_actions` for the recipient (`TestReconnectViewIsComplete`).
