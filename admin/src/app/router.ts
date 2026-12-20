// Hash router (docs/ADMIN-DESIGN.md §10.3): deep links survive a refresh with no server fallback rule.

export type RouteName =
  "login" | "dashboard" | "analytics" | "users" | "user" | "rooms" | "games" | "game" | "audit" | "system" | "notFound";

export const ANALYTICS_TABS = ["activity", "games", "dice", "wins", "economy", "bots"] as const;
export type AnalyticsTab = (typeof ANALYTICS_TABS)[number];

export interface Route {
  name: RouteName;
  params: Record<string, string>;
  query: Record<string, string>;
  /** The normalised hash, e.g. `#/users/42?tab=x`. */
  hash: string;
}

const ID_RE = /^[1-9][0-9]{0,18}$/;
const NEXT_RE = /^#\/[A-Za-z0-9/_?=&%-]*$/;

interface Pattern {
  name: RouteName;
  parts: string[];
  check?: (params: Record<string, string>) => boolean;
}

const PATTERNS: Pattern[] = [
  { name: "login", parts: ["login"] },
  { name: "dashboard", parts: [] },
  {
    name: "analytics",
    parts: ["analytics", ":tab"],
    check: (p) => (ANALYTICS_TABS as readonly string[]).includes(p.tab ?? ""),
  },
  { name: "users", parts: ["users"] },
  { name: "user", parts: ["users", ":id"], check: (p) => ID_RE.test(p.id ?? "") },
  { name: "rooms", parts: ["rooms"] },
  { name: "games", parts: ["games"] },
  { name: "game", parts: ["games", ":id"], check: (p) => ID_RE.test(p.id ?? "") },
  { name: "audit", parts: ["audit"] },
  { name: "system", parts: ["system"] },
];

function safeDecode(v: string): string {
  try {
    return decodeURIComponent(v);
  } catch {
    return v;
  }
}

/** Parses `#/a/b?x=1` into path segments and a query object. */
export function parseHash(hash: string): { segments: string[]; query: Record<string, string> } {
  const raw = hash.replace(/^#/, "");
  const [path = "", qs = ""] = raw.split("?", 2) as [string?, string?];
  const segments = path.split("/").filter(Boolean).map(safeDecode);
  const query: Record<string, string> = {};
  for (const [k, v] of new URLSearchParams(qs)) query[k] = v;
  return { segments, query };
}

/** Builds a hash from a path and a query, dropping empty values. */
export function buildHash(path: string, query: Record<string, string | number | null | undefined> = {}): string {
  const params = new URLSearchParams();
  for (const [k, v] of Object.entries(query)) if (v !== null && v !== undefined && v !== "") params.set(k, String(v));
  const qs = params.toString();
  return `#${path}${qs ? `?${qs}` : ""}`;
}

/** Matches a hash to a route. Unknown paths answer `notFound`. `#/analytics` alone means the first tab. */
export function matchRoute(hash: string): Route {
  const { segments, query } = parseHash(hash || "#/");
  if (segments.length === 1 && segments[0] === "analytics") segments.push("activity");
  const normal = `#/${segments.map(encodeURIComponent).join("/")}`;
  const qs = new URLSearchParams(query).toString();
  const full = `${normal}${qs ? `?${qs}` : ""}`;
  for (const p of PATTERNS) {
    if (p.parts.length !== segments.length) continue;
    const params: Record<string, string> = {};
    const ok = p.parts.every((part, i) => {
      const seg = segments[i] ?? "";
      if (part.startsWith(":")) {
        params[part.slice(1)] = seg;
        return true;
      }
      return part === seg;
    });
    if (ok && (!p.check || p.check(params))) return { name: p.name, params, query, hash: full };
  }
  return { name: "notFound", params: {}, query, hash: full };
}

/** Accepts a `next` hash only if it is a plain in-app hash: never `//`, never a scheme (§10.3). */
export function safeNext(next: string | null | undefined): string {
  if (!next || !NEXT_RE.test(next) || next.includes("//") || next.startsWith("#/login")) return "#/";
  return next;
}

/** The login hash that brings the operator back to `current` afterwards. */
export function loginHash(current: string, expired = false): string {
  const next = safeNext(current);
  return buildHash("/login", { next: next === "#/" ? null : next, expired: expired ? 1 : null });
}

/**
 * Applies the auth guard: no token → login (remembering where to go); a token on the login page → its `next`.
 * Returns the hash to redirect to, or null to stay.
 */
export function guard(route: Route, hasToken: boolean): string | null {
  if (route.name === "login") return hasToken ? safeNext(route.query.next) : null;
  if (!hasToken) return loginHash(route.hash);
  if (route.hash === "#/analytics") return "#/analytics/activity";
  return null;
}

/** Navigates by setting the hash (a no-op when already there). */
export function navigate(hash: string, replace = false): void {
  if (location.hash === hash) return;
  if (replace) history.replaceState(null, "", hash);
  else location.hash = hash;
  if (replace) window.dispatchEvent(new HashChangeEvent("hashchange"));
}

/** Rewrites the query of the current hash without adding history (filters, pagination). */
export function setQuery(path: string, query: Record<string, string | number | null | undefined>): void {
  history.replaceState(null, "", buildHash(path, query));
}
