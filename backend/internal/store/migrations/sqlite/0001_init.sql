-- Initial schema (docs/ARCHITECTURE.md §3). Timestamps are unix seconds. Keep in step with postgres/0001_init.sql.
CREATE TABLE users (
  id           INTEGER PRIMARY KEY,
  google_sub   TEXT UNIQUE,
  dev_username TEXT UNIQUE,
  nickname     TEXT    NOT NULL,
  gender       TEXT    NOT NULL DEFAULT 'unspecified' CHECK (gender IN ('unspecified', 'male', 'female', 'other')),
  games_played INTEGER NOT NULL DEFAULT 0,
  wins         INTEGER NOT NULL DEFAULT 0,
  losses       INTEGER NOT NULL DEFAULT 0,
  created_at   INTEGER NOT NULL,
  updated_at   INTEGER NOT NULL,
  CHECK (google_sub IS NOT NULL OR dev_username IS NOT NULL)
);

CREATE TABLE sessions (
  token_hash BLOB    PRIMARY KEY,
  user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL
);
CREATE INDEX sessions_expires_at ON sessions (expires_at);

CREATE TABLE rooms (
  id            INTEGER PRIMARY KEY,
  number        TEXT    NOT NULL,
  owner_id      INTEGER NOT NULL REFERENCES users (id),
  status        TEXT    NOT NULL CHECK (status IN ('open', 'playing', 'finished', 'closed')),
  password_hash TEXT,
  max_players   INTEGER NOT NULL CHECK (max_players BETWEEN 3 AND 4),
  max_rounds    INTEGER NOT NULL CHECK (max_rounds BETWEEN 20 AND 100),
  created_at    INTEGER NOT NULL,
  updated_at    INTEGER NOT NULL
);
CREATE UNIQUE INDEX rooms_active_number ON rooms (number) WHERE status IN ('open', 'playing');
CREATE UNIQUE INDEX rooms_active_owner ON rooms (owner_id) WHERE status IN ('open', 'playing');

-- left_game = 1: a human who left a running game; the seat is bot-played for good (GAME-RULES §10) but the row
-- stays, so the loss is still recorded at game end. If they owned the room, rooms.owner_id moves to the remaining
-- human seated earliest in the same transaction, so the leaver is held by neither active-room index.
CREATE TABLE room_seats (
  room_id   INTEGER NOT NULL REFERENCES rooms (id),
  seat      INTEGER NOT NULL CHECK (seat BETWEEN 0 AND 3),
  kind      TEXT    NOT NULL CHECK (kind IN ('human', 'bot')),
  user_id   INTEGER REFERENCES users (id),
  bot_name  TEXT,
  active    INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
  left_game INTEGER NOT NULL DEFAULT 0 CHECK (left_game IN (0, 1)),
  joined_at INTEGER NOT NULL,
  PRIMARY KEY (room_id, seat),
  CHECK ((kind = 'human' AND user_id IS NOT NULL) OR (kind = 'bot' AND bot_name IS NOT NULL))
);
CREATE UNIQUE INDEX room_seats_active_user ON room_seats (user_id) WHERE active = 1;

-- init_json holds NewGame's inputs (config, turn order, layout, development deck order): secret until game end.
CREATE TABLE games (
  id          INTEGER PRIMARY KEY,
  room_id     INTEGER NOT NULL UNIQUE REFERENCES rooms (id),
  init_json   TEXT    NOT NULL,
  state_json  TEXT    NOT NULL,
  version     INTEGER NOT NULL DEFAULT 0,
  status      TEXT    NOT NULL CHECK (status IN ('playing', 'finished', 'abandoned')),
  winner_seat INTEGER CHECK (winner_seat BETWEEN 0 AND 3),
  started_at  INTEGER NOT NULL,
  finished_at INTEGER
);

-- One row per applied action, including server-drawn dice and steal index; actor says who produced it.
CREATE TABLE game_actions (
  game_id     INTEGER NOT NULL REFERENCES games (id),
  version     INTEGER NOT NULL,
  seat        INTEGER NOT NULL CHECK (seat BETWEEN 0 AND 3),
  actor       TEXT    NOT NULL CHECK (actor IN ('human', 'bot', 'timeout', 'fallback')),
  action_json TEXT    NOT NULL,
  created_at  INTEGER NOT NULL,
  PRIMARY KEY (game_id, version)
);
