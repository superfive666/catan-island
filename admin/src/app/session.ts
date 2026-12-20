// The admin session (docs/ADMIN-DESIGN.md §10.2): a bearer token in sessionStorage (tab-scoped, no cookies) plus
// the expiry facts the sidebar countdown needs. The server is the authority; this is only UX.
import type { AdminSession } from "../api/types.ts";
import { createStore, type Store } from "./store.ts";

export const TOKEN_KEY = "harbourmaster.token";
const META_KEY = "harbourmaster.session";

export interface SessionState {
  token: string | null;
  expiresAt: number | null;
  idleSeconds: number;
  lastActivity: number;
  sessionId8: string | null;
}

const EMPTY: SessionState = { token: null, expiresAt: null, idleSeconds: 0, lastActivity: 0, sessionId8: null };

function storage(): Storage | null {
  try {
    return typeof sessionStorage === "undefined" ? null : sessionStorage;
  } catch {
    return null;
  }
}

function load(): SessionState {
  const st = storage();
  const token = st?.getItem(TOKEN_KEY) ?? null;
  if (!token) return EMPTY;
  try {
    const meta = JSON.parse(st?.getItem(META_KEY) ?? "{}") as Partial<SessionState>;
    return {
      token,
      expiresAt: typeof meta.expiresAt === "number" ? meta.expiresAt : null,
      idleSeconds: typeof meta.idleSeconds === "number" ? meta.idleSeconds : 0,
      lastActivity: Date.now(),
      sessionId8: typeof meta.sessionId8 === "string" ? meta.sessionId8 : null,
    };
  } catch {
    return { ...EMPTY, token, lastActivity: Date.now() };
  }
}

/** The app-wide session store, initialised from sessionStorage. */
export const session: Store<SessionState> = createStore(load());

/** Saves a fresh login. */
export function saveLogin(s: AdminSession): void {
  if (!s.token) return;
  const next: SessionState = {
    token: s.token,
    expiresAt: Date.parse(s.expires_at) || null,
    idleSeconds: s.idle_timeout_seconds,
    lastActivity: Date.now(),
    sessionId8: s.session_id8,
  };
  const st = storage();
  st?.setItem(TOKEN_KEY, s.token);
  st?.setItem(
    META_KEY,
    JSON.stringify({ expiresAt: next.expiresAt, idleSeconds: next.idleSeconds, sessionId8: next.sessionId8 }),
  );
  session.set(next);
}

/** Refreshes expiry facts from GET /session without touching the token. */
export function refreshMeta(s: AdminSession): void {
  const cur = session.get();
  if (!cur.token) return;
  saveLogin({ ...s, token: cur.token });
}

/** Forgets the token (logout, 401). */
export function clearSession(): void {
  const st = storage();
  st?.removeItem(TOKEN_KEY);
  st?.removeItem(META_KEY);
  session.set(EMPTY);
}

/** Notes a successful authenticated request: the server slid its idle timer, so the UI does too. */
export function touch(now: number = Date.now()): void {
  const cur = session.get();
  if (cur.token) session.set({ ...cur, lastActivity: now });
}

export function token(): string | null {
  return session.get().token;
}

/** Seconds until the session ends: the earlier of the absolute expiry and the idle timeout. */
export function secondsLeft(st: SessionState, now: number = Date.now()): number | null {
  if (!st.token) return null;
  const ends: number[] = [];
  if (st.expiresAt) ends.push(st.expiresAt);
  if (st.idleSeconds > 0) ends.push(st.lastActivity + st.idleSeconds * 1000);
  if (!ends.length) return null;
  return Math.max(0, Math.floor((Math.min(...ends) - now) / 1000));
}
