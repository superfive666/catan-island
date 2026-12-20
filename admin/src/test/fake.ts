// Test doubles: an Api answering from the §8.3 fixtures, and a PageContext that records what a page asked for.
import { vi } from "vitest";
import type { Api } from "../api/endpoints.ts";
import type {
  AdminActivityReport,
  AdminActorsReport,
  AdminAuditList,
  AdminDiceReport,
  AdminEconomyReport,
  AdminGameDetail,
  AdminGameList,
  AdminGamesReport,
  AdminLiveRooms,
  AdminModerationResult,
  AdminOverview,
  AdminRoomActionResult,
  AdminSession,
  AdminSystem,
  AdminUserDetail,
  AdminUserList,
  AdminWinsReport,
  ReportByName,
  ReportName,
} from "../api/types.ts";
import type { PageContext } from "../app/page.ts";
import { matchRoute } from "../app/router.ts";
import activity from "../fixtures/AdminActivityReport.json";
import activityEmpty from "../fixtures/AdminActivityReport.empty.json";
import actors from "../fixtures/AdminActorsReport.json";
import audit from "../fixtures/AdminAuditList.json";
import dice from "../fixtures/AdminDiceReport.json";
import economy from "../fixtures/AdminEconomyReport.json";
import gameDetail from "../fixtures/AdminGameDetail.json";
import gameList from "../fixtures/AdminGameList.json";
import gamesReport from "../fixtures/AdminGamesReport.json";
import liveRooms from "../fixtures/AdminLiveRooms.json";
import liveRoomsEmpty from "../fixtures/AdminLiveRooms.empty.json";
import ban from "../fixtures/AdminModerationResult.ban.json";
import overview from "../fixtures/AdminOverview.json";
import overviewEmpty from "../fixtures/AdminOverview.empty.json";
import roomAction from "../fixtures/AdminRoomActionResult.json";
import sessionFx from "../fixtures/AdminSession.json";
import system from "../fixtures/AdminSystem.json";
import userDetail from "../fixtures/AdminUserDetail.active.json";
import userList from "../fixtures/AdminUserList.json";
import wins from "../fixtures/AdminWinsReport.json";

/** Deep copies so a test can mutate its fixture freely. */
export function fx<T>(v: unknown): T {
  return structuredClone(v) as T;
}

export const FX = {
  overview: (): AdminOverview => fx(overview),
  overviewEmpty: (): AdminOverview => fx(overviewEmpty),
  activity: (): AdminActivityReport => fx(activity),
  activityEmpty: (): AdminActivityReport => fx(activityEmpty),
  games: (): AdminGamesReport => fx(gamesReport),
  dice: (): AdminDiceReport => fx(dice),
  wins: (): AdminWinsReport => fx(wins),
  economy: (): AdminEconomyReport => fx(economy),
  actors: (): AdminActorsReport => fx(actors),
  users: (): AdminUserList => fx(userList),
  user: (): AdminUserDetail => fx(userDetail),
  ban: (): AdminModerationResult => fx(ban),
  liveRooms: (): AdminLiveRooms => fx(liveRooms),
  liveRoomsEmpty: (): AdminLiveRooms => fx(liveRoomsEmpty),
  roomAction: (): AdminRoomActionResult => fx(roomAction),
  gameList: (): AdminGameList => fx(gameList),
  game: (): AdminGameDetail => fx(gameDetail),
  audit: (): AdminAuditList => fx(audit),
  system: (): AdminSystem => fx(system),
  session: (): AdminSession => fx(sessionFx),
};

const REPORTS: { [K in ReportName]: () => ReportByName[K] } = {
  activity: FX.activity,
  games: FX.games,
  dice: FX.dice,
  wins: FX.wins,
  economy: FX.economy,
  actors: FX.actors,
};

/** An Api whose every method is a vi.fn resolving to the matching fixture. Override any method per test. */
export function fakeApi(over: Partial<Api> = {}): Api & { [K in keyof Api]: ReturnType<typeof vi.fn> } {
  const api = {
    login: vi.fn(async () => FX.session()),
    session: vi.fn(async () => FX.session()),
    logout: vi.fn(async () => undefined),
    overview: vi.fn(async () => FX.overview()),
    report: vi.fn(async (name: ReportName) => REPORTS[name]()),
    users: vi.fn(async () => FX.users()),
    user: vi.fn(async () => FX.user()),
    moderate: vi.fn(async () => FX.ban()),
    liveRooms: vi.fn(async () => FX.liveRooms()),
    quarantine: vi.fn(async () => FX.roomAction()),
    games: vi.fn(async () => FX.gameList()),
    game: vi.fn(async () => FX.game()),
    audit: vi.fn(async () => FX.audit()),
    system: vi.fn(async () => FX.system()),
    clearCache: vi.fn(),
    ...over,
  };
  return api as unknown as Api & { [K in keyof Api]: ReturnType<typeof vi.fn> };
}

export interface FakeCtx extends PageContext {
  queries: Array<Record<string, string | number | null | undefined>>;
  visited: string[];
  abort(): void;
}

/** A PageContext for `hash`, with an abortable signal and recorders for setQuery and go. */
export function fakeCtx(hash: string, api: Api): FakeCtx {
  const ctrl = new AbortController();
  const queries: FakeCtx["queries"] = [];
  const visited: string[] = [];
  return {
    route: matchRoute(hash),
    api,
    signal: ctrl.signal,
    setCrumbs: () => undefined,
    setToolbar: () => undefined,
    markLive: () => undefined,
    go: (h) => visited.push(h),
    setQuery: (q) => queries.push(q),
    queries,
    visited,
    abort: () => ctrl.abort(),
  };
}

/** Lets pending promises and microtasks settle (works with fake timers too). */
export async function flush(times = 5): Promise<void> {
  for (let i = 0; i < times; i++) await Promise.resolve();
}

/** A fresh host element attached to the document. */
export function host(): HTMLElement {
  const el = document.createElement("main");
  document.body.append(el);
  return el;
}

/** Every attribute value in a subtree, for NaN sweeps. */
export function allAttributes(root: Element): string[] {
  const out: string[] = [];
  for (const el of [root, ...root.querySelectorAll("*")]) for (const a of el.attributes) out.push(a.value);
  return out;
}
