// TS mirrors of the admin API schemas (docs/ADMIN-DESIGN.md §8.3). Names match contracts/openapi.yaml `Admin*`.
// Timestamps are RFC 3339 UTC strings, dates `YYYY-MM-DD`, durations integer seconds; optional scalars are `null`.

export type Actor = "human" | "bot" | "timeout" | "fallback";
export type ActorCounts = Record<Actor, number>;
export type GameStatus = "playing" | "finished" | "abandoned";
export type SeatKind = "human" | "bot";
export type Verdict = "ok" | "watch" | "suspicious" | "insufficient_data";
export type RoomEffect = "none" | "seat_removed" | "room_closed" | "seat_to_bot" | "error";
export type AuditAction =
  | "login_ok"
  | "login_failed"
  | "login_locked"
  | "logout"
  | "ban"
  | "unban"
  | "revoke_sessions"
  | "remove_from_room"
  | "reset_nickname"
  | "quarantine_room";
export type AuditTargetType = "user" | "room" | "session" | "system";

export interface AdminSession {
  token: string | null;
  created_at: string;
  expires_at: string;
  idle_timeout_seconds: number;
  ip: string;
  session_id8: string;
}

export interface AdminRange {
  from: string;
  to: string;
  tz_offset: number;
  days: number;
}

interface ReportMeta {
  range: AdminRange;
  generated_at: string;
  cache_age_seconds: number;
}

interface ScanMeta {
  truncated: boolean;
  scanned: number;
}

export interface DayCounts {
  date: string;
  new_users: number;
  players_seated: number;
  games_started: number;
  games_finished: number;
  games_abandoned: number;
}

export interface OpsPoint {
  at: string;
  online: number;
  rooms_open: number;
  rooms_playing: number;
}

export interface AdminGameWinner {
  seat: number;
  kind: SeatKind;
  user_id: number | null;
  nickname: string | null;
  bot_name: string | null;
}

export interface AdminGameSummary {
  id: number;
  room_number: string;
  status: GameStatus;
  started_at: string;
  finished_at: string | null;
  duration_seconds: number;
  rounds: number;
  players: number;
  humans: number;
  bots: number;
  actions: number;
  winner: AdminGameWinner | null;
}

export interface AdminAuditEntry {
  id: number;
  at: string;
  action: AuditAction;
  target_type: AuditTargetType;
  target_id: string | null;
  outcome: "ok" | "denied" | "error";
  ip: string;
  session_id8: string | null;
  detail: Record<string, string | number | boolean | null>;
}

export interface AdminOverview {
  generated_at: string;
  tz_offset: number;
  live: {
    online_players: number;
    rooms_open: number;
    rooms_playing: number;
    humans_seated: number;
    bots_seated: number;
  };
  today: DayCounts;
  yesterday: DayCounts;
  totals: { users: number; banned_users: number; games_finished: number; games_abandoned: number; actions: number };
  series_14d: Array<Pick<DayCounts, "date" | "games_started" | "games_finished" | "new_users" | "players_seated">>;
  concurrency_24h: OpsPoint[];
  health: {
    status: "ok" | "degraded";
    uptime_seconds: number;
    db_ping_ms: number;
    goroutines: number;
    heap_bytes: number;
    fallbacks_24h: number;
    abandoned_24h: number;
  };
  recent_games: AdminGameSummary[];
  recent_audit: AdminAuditEntry[];
}

export interface AdminActivityReport extends ReportMeta {
  totals: {
    new_users: number;
    players_seated: number;
    returning_players: number;
    rooms_created: number;
    games_started: number;
    games_finished: number;
    games_abandoned: number;
  };
  days: Array<DayCounts & { rooms_created: number; games_playing: number }>;
  concurrency: { sampling_since: string | null; points: OpsPoint[] };
}

export interface AdminGamesReport extends ReportMeta, ScanMeta {
  outcomes: Record<GameStatus, number>;
  duration: {
    buckets: Array<{ label: string; from_minutes: number; to_minutes: number | null; count: number }>;
    median_seconds: number | null;
    p90_seconds: number | null;
    mean_seconds: number | null;
  };
  rounds: {
    buckets: Array<{ label: string; from: number; to: number; count: number }>;
    median: number | null;
    mean: number | null;
  };
  end_reasons: { victory: number; round_cap: number };
  table_size: Array<{ players: number; count: number }>;
  humans_per_game: Array<{ humans: number; count: number }>;
  max_rounds_setting: Array<{ max_rounds: number; count: number }>;
  leavers: { human_seats: number; left_game: number; rate: number };
}

export interface ChiSquare {
  statistic: number;
  df: number;
  critical_05: number;
  critical_01: number;
}

export interface AdminDiceReport extends ReportMeta, ScanMeta {
  rolls: number;
  skipped: number;
  sums: Array<{ sum: number; observed: number; expected: number }>;
  faces: Array<{ face: number; observed: number; expected: number }>;
  sevens: { observed: number; expected: number; rate: number };
  chi_square: { sums: ChiSquare; faces: ChiSquare };
  verdict: Verdict;
  by_actor: ActorCounts;
}

export interface AdminWinsReport extends ReportMeta, ScanMeta {
  finished_games: number;
  winner_kind: Record<SeatKind, number>;
  seat_win_rates: Record<SeatKind, number>;
  by_turn_position: Array<{ position: number; games: number; wins: number; rate: number }>;
  by_humans: Array<{ humans: number; games: number; human_wins: number; bot_wins: number }>;
  round_cap_wins: number;
  top_players: Array<{ user_id: number; nickname: string; games: number; wins: number; win_rate: number }>;
}

export type Resource = "brick" | "lumber" | "wool" | "grain" | "ore";

export interface AdminEconomyReport extends ReportMeta, ScanMeta {
  skipped: number;
  resources: Resource[];
  builds: { roads: number; settlements: number; cities: number; dev_cards_bought: number };
  setup: { settlements: number; roads: number };
  dev_cards_played: { knight: number; road_building: number; monopoly: number; invention: number };
  bank_trades: { total: number; matrix: number[][] };
  discards: { events: number; cards: number[] };
  monopoly: number[];
  invention: number[];
  player_trades: {
    proposed: number;
    responses: { accept: number; reject: number; counter: number; other: number };
    confirmed: number;
    cancelled: number;
    acceptance_rate: number;
  };
  robber_moves: number;
}

export interface AdminActorsReport extends ReportMeta {
  totals: ActorCounts;
  days: Array<ActorCounts & { date: string }>;
  timeout_share: number;
  fallback_games: Array<{ game_id: number; room_number: string; started_at: string; fallbacks: number }>;
  seats: Record<SeatKind, number>;
  games: number;
  actions_per_game: number;
}

export type ReportName = "activity" | "games" | "dice" | "wins" | "economy" | "actors";

export interface ReportByName {
  activity: AdminActivityReport;
  games: AdminGamesReport;
  dice: AdminDiceReport;
  wins: AdminWinsReport;
  economy: AdminEconomyReport;
  actors: AdminActorsReport;
}

export interface AdminUserSummary {
  id: number;
  nickname: string;
  kind: "google" | "dev";
  gender: string;
  created_at: string;
  last_login_at: string | null;
  stats: { games_played: number; wins: number; losses: number; win_rate: number };
  status: "active" | "banned";
  online: boolean;
  in_room: string | null;
}

export interface AdminUserList {
  total: number;
  limit: number;
  offset: number;
  users: AdminUserSummary[];
}

export type UserGameOutcome = "won" | "lost" | "left" | "abandoned" | "playing";

export interface AdminUserDetail extends AdminUserSummary {
  updated_at: string;
  ban: { at: string; reason: string } | null;
  sessions_active: number;
  recent_games: Array<{
    game_id: number;
    room_number: string;
    status: GameStatus;
    seat: number;
    outcome: UserGameOutcome;
    started_at: string;
    duration_seconds: number;
  }>;
  action_mix: ActorCounts;
  audit: AdminAuditEntry[];
}

export interface AdminModerationResult {
  user: AdminUserSummary;
  changed: boolean;
  effects: {
    sessions_revoked: number;
    disconnected: boolean;
    room_number: string | null;
    room_effect: RoomEffect;
  };
}

export interface AdminRoomActionResult {
  room_number: string;
  game_id: number | null;
  effect: string;
}

export interface AdminLiveSeat {
  seat: number;
  kind: SeatKind;
  user_id: number | null;
  nickname: string | null;
  bot_name: string | null;
  online: boolean | null;
  left_game: boolean;
}

export interface AdminLiveRoom {
  number: string;
  status: "open" | "playing";
  has_password: boolean;
  max_players: number;
  max_rounds: number;
  owner: { user_id: number; nickname: string } | null;
  created_at: string;
  updated_at: string;
  idle_seconds: number;
  seats: AdminLiveSeat[];
  game: {
    id: number;
    phase: string;
    round: number;
    current_seat: number;
    version: number;
    public_vp: number[];
  } | null;
}

export interface AdminLiveRooms {
  generated_at: string;
  rooms: AdminLiveRoom[];
}

export interface AdminGameList {
  total: number;
  limit: number;
  offset: number;
  games: AdminGameSummary[];
}

export interface AdminGameSeat {
  seat: number;
  kind: SeatKind;
  user_id: number | null;
  nickname: string | null;
  bot_name: string | null;
  left_game: boolean;
  turn_position: number;
  outcome: UserGameOutcome;
  vp: number | null;
  public_vp: number;
  knights_played: number;
  route_length: number;
  actions: ActorCounts;
}

export interface AdminGameDetail {
  id: number;
  room_number: string;
  status: GameStatus;
  started_at: string;
  finished_at: string | null;
  duration_seconds: number;
  rounds: number;
  max_rounds: number;
  players: number;
  humans: number;
  bots: number;
  actions: number;
  phase: string;
  winner: AdminGameWinner | null;
  awards: { longest_route_seat: number | null; largest_army_seat: number | null };
  seats: AdminGameSeat[];
  dice: { rolls: number; sums: number[] };
  action_types: Record<string, number>;
}

export interface AdminAuditList {
  total: number;
  limit: number;
  offset: number;
  entries: AdminAuditEntry[];
}

export interface AdminSystem {
  generated_at: string;
  build: { go_version: string; vcs_revision: string | null; vcs_time: string | null; vcs_modified: boolean | null };
  process: {
    started_at: string;
    uptime_seconds: number;
    goroutines: number;
    heap_alloc_bytes: number;
    sys_bytes: number;
    gc_cycles: number;
    num_cpu: number;
  };
  database: {
    driver: string;
    ping_ms: number;
    size_bytes: number | null;
    migrations: string[];
    tables: Record<string, number>;
  };
  realtime: { connections: number };
  rooms: { open: number; playing: number };
  sampler: { interval_seconds: number; retention_days: number; last_sample_at: string | null };
  config: Record<string, unknown> & { env: string };
}

/** The contract's error body: `{"error":{"code","message"}}`. */
export interface ApiErrorBody {
  error: { code: string; message: string };
}
