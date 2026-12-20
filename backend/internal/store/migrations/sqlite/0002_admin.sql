-- Admin backend (docs/ADMIN-DESIGN.md §5). Timestamps are unix seconds. Keep in step with postgres/0002_admin.sql.
ALTER TABLE users ADD COLUMN banned_at INTEGER;
ALTER TABLE users ADD COLUMN ban_reason TEXT;
ALTER TABLE users ADD COLUMN last_login_at INTEGER;

CREATE INDEX users_created_at ON users (created_at);
CREATE INDEX sessions_user ON sessions (user_id);
CREATE INDEX rooms_created_at ON rooms (created_at);
CREATE INDEX room_seats_user ON room_seats (user_id);
CREATE INDEX room_seats_joined_at ON room_seats (joined_at);
CREATE INDEX games_started_at ON games (started_at);
CREATE INDEX games_finished_at ON games (finished_at);
CREATE INDEX game_actions_created_at ON game_actions (created_at);

-- Append-only: no API updates or deletes a row. detail_json holds fixed keys only, never a secret.
CREATE TABLE admin_audit (
  id           INTEGER PRIMARY KEY,
  at           INTEGER NOT NULL,
  action       TEXT    NOT NULL,
  target_type  TEXT    NOT NULL CHECK (target_type IN ('user', 'room', 'session', 'system')),
  target_id    TEXT,
  outcome      TEXT    NOT NULL CHECK (outcome IN ('ok', 'denied', 'error')),
  ip           TEXT    NOT NULL,
  session_id8  TEXT,
  detail_json  TEXT    NOT NULL DEFAULT '{}'
);
CREATE INDEX admin_audit_at ON admin_audit (at);
CREATE INDEX admin_audit_target ON admin_audit (target_type, target_id);

-- Concurrency history: one row per sampler tick (every 5 minutes), kept 400 days.
CREATE TABLE ops_samples (
  at            INTEGER PRIMARY KEY,
  online        INTEGER NOT NULL,
  rooms_open    INTEGER NOT NULL,
  rooms_playing INTEGER NOT NULL
);
