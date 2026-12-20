// One typed function per admin route (docs/ADMIN-DESIGN.md §8.2). Pages receive this object, so tests swap in fakes.
import type { Client, RequestOptions } from "./client.ts";
import type {
  AdminAuditList,
  AdminGameDetail,
  AdminGameList,
  AdminLiveRooms,
  AdminModerationResult,
  AdminOverview,
  AdminRoomActionResult,
  AdminSession,
  AdminSystem,
  AdminUserDetail,
  AdminUserList,
  ReportByName,
  ReportName,
} from "./types.ts";

/** The browser's offset from UTC in minutes, as the API's `tz_offset` expects (UTC+8 → 480). */
export function tzOffset(): number {
  return -new Date().getTimezoneOffset();
}

export interface RangeQuery {
  from?: string;
  to?: string;
}

export interface UserListQuery {
  q?: string;
  status?: string;
  kind?: string;
  sort?: string;
  order?: string;
  limit?: number;
  offset?: number;
}

export interface GameListQuery extends RangeQuery {
  status?: string;
  sort?: string;
  order?: string;
  limit?: number;
  offset?: number;
}

export interface AuditQuery {
  action?: string;
  target_type?: string;
  target_id?: string;
  limit?: number;
  offset?: number;
}

export type ModerationAction = "ban" | "unban" | "revoke-sessions" | "remove-from-room" | "reset-nickname";

type Opts = Pick<RequestOptions, "signal" | "onCached">;

export interface Api {
  login(password: string): Promise<AdminSession>;
  session(opts?: Opts): Promise<AdminSession>;
  logout(): Promise<void>;
  overview(opts?: Opts): Promise<AdminOverview>;
  report<R extends ReportName>(name: R, range: RangeQuery, opts?: Opts): Promise<ReportByName[R]>;
  users(q: UserListQuery, opts?: Opts): Promise<AdminUserList>;
  user(id: string, opts?: Opts): Promise<AdminUserDetail>;
  moderate(id: string, action: ModerationAction, reason?: string): Promise<AdminModerationResult>;
  liveRooms(opts?: Opts): Promise<AdminLiveRooms>;
  quarantine(number: string, reason: string): Promise<AdminRoomActionResult>;
  games(q: GameListQuery, opts?: Opts): Promise<AdminGameList>;
  game(id: string, opts?: Opts): Promise<AdminGameDetail>;
  audit(q: AuditQuery, opts?: Opts): Promise<AdminAuditList>;
  system(opts?: Opts): Promise<AdminSystem>;
  /** Drops the client's GET cache (manual refresh). */
  clearCache(): void;
}

/** Binds every route to the client. Path ids are encoded; the server 404s malformed ones (§8.1). */
export function createApi(client: Client): Api {
  const enc = encodeURIComponent;
  return {
    login: (password) => client.post("/session", { password }, { auth: false }),
    session: (opts) => client.get("/session", opts),
    logout: () => client.request("DELETE", "/session"),
    overview: (opts) => client.get("/overview", { ...opts, query: { tz_offset: tzOffset() } }),
    report: (name, range, opts) =>
      client.get(`/analytics/${name}`, { ...opts, query: { ...range, tz_offset: tzOffset() } }),
    users: (q, opts) => client.get("/users", { ...opts, query: { ...q } }),
    user: (id, opts) => client.get(`/users/${enc(id)}`, opts),
    moderate: (id, action, reason) =>
      client.post(`/users/${enc(id)}/${action}`, reason !== undefined && reason !== "" ? { reason } : {}),
    liveRooms: (opts) => client.get("/rooms/live", opts),
    quarantine: (number, reason) => client.post(`/rooms/${enc(number)}/quarantine`, { reason }),
    games: (q, opts) => client.get("/games", { ...opts, query: { ...q, tz_offset: tzOffset() } }),
    game: (id, opts) => client.get(`/games/${enc(id)}`, opts),
    audit: (q, opts) => client.get("/audit", { ...opts, query: { ...q } }),
    system: (opts) => client.get("/system", opts),
    clearCache: () => client.clearCache(),
  };
}
