// Fetch wrapper for /api/admin/v1 (docs/ADMIN-DESIGN.md §10.4): bearer header only, 15 s timeout, contract error
// parsing, a 20 s stale-while-revalidate GET cache that every write clears, and 401/429 hooks for the shell.

export const API_BASE = "/api/admin/v1";
export const TIMEOUT_MS = 15_000;
export const CACHE_FRESH_MS = 20_000;
const CACHE_MAX = 64;

/** A failed request. `status` 0 means the network failed or the request timed out. */
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly requestId: string | null;

  constructor(status: number, code: string, message: string, requestId: string | null = null) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.requestId = requestId;
  }

  /** True when the caller aborted (navigation), which pages ignore silently. */
  get aborted(): boolean {
    return this.code === "aborted";
  }
}

export type Query = Record<string, string | number | null | undefined>;

export interface RequestOptions {
  query?: Query;
  body?: unknown;
  signal?: AbortSignal;
  /** False for the login call: its 401 is "wrong password", not "session expired". */
  auth?: boolean;
  /** GET only: called synchronously with a cached (possibly stale) value before the network answers. */
  onCached?: (data: unknown) => void;
}

export interface ClientDeps {
  getToken: () => string | null;
  /** A 401 on an authenticated call: the session is gone. */
  onUnauthorized: () => void;
  /** A 429: the server's limiter answered. */
  onRateLimited: () => void;
  /** Called after every authenticated request that the server accepted (slides the idle timer in the UI). */
  onActivity?: () => void;
  fetchImpl?: typeof fetch;
  now?: () => number;
}

export interface Client {
  request<T>(method: "GET" | "POST" | "DELETE", path: string, opts?: RequestOptions): Promise<T>;
  get<T>(path: string, opts?: RequestOptions): Promise<T>;
  post<T>(path: string, body?: unknown, opts?: RequestOptions): Promise<T>;
  clearCache(): void;
}

/** Builds `path?query` with stable key order and no empty values. */
export function buildUrl(path: string, query?: Query): string {
  const params = new URLSearchParams();
  for (const key of Object.keys(query ?? {}).sort()) {
    const v = query?.[key];
    if (v !== null && v !== undefined && v !== "") params.set(key, String(v));
  }
  const qs = params.toString();
  return `${API_BASE}${path}${qs ? `?${qs}` : ""}`;
}

/** Turns any failed response into an ApiError, falling back to "Unexpected response" for non-contract bodies. */
async function toError(res: Response): Promise<ApiError> {
  const requestId = res.headers.get("X-Request-ID");
  try {
    const body: unknown = await res.json();
    const err = (body as { error?: { code?: unknown; message?: unknown } } | null)?.error;
    if (err && typeof err.code === "string" && typeof err.message === "string") {
      return new ApiError(res.status, err.code, err.message, requestId);
    }
  } catch {
    // Not JSON: fall through to the generic message.
  }
  return new ApiError(res.status, "unexpected", "Unexpected response", requestId);
}

/** Combines the caller's signal with the timeout into one controller. */
function linkSignals(
  outer: AbortSignal | undefined,
  ms: number,
): { signal: AbortSignal; done: () => void; timedOut: () => boolean } {
  const ctrl = new AbortController();
  let expired = false;
  const timer = setTimeout(() => {
    expired = true;
    ctrl.abort();
  }, ms);
  const onAbort = (): void => ctrl.abort();
  if (outer?.aborted) ctrl.abort();
  outer?.addEventListener("abort", onAbort, { once: true });
  return {
    signal: ctrl.signal,
    done: () => {
      clearTimeout(timer);
      outer?.removeEventListener("abort", onAbort);
    },
    timedOut: () => expired,
  };
}

/** Creates the API client. One per app; pages share it so the GET cache is shared. */
export function createClient(deps: ClientDeps): Client {
  const doFetch = deps.fetchImpl ?? ((input, init) => fetch(input, init));
  const now = deps.now ?? (() => Date.now());
  const cache = new Map<string, { at: number; data: unknown }>();

  async function send<T>(method: string, url: string, opts: RequestOptions): Promise<T> {
    const headers: Record<string, string> = { Accept: "application/json" };
    const token = deps.getToken();
    if (opts.auth !== false && token) headers.Authorization = `Bearer ${token}`;
    let body: string | undefined;
    if (opts.body !== undefined) {
      headers["Content-Type"] = "application/json";
      body = JSON.stringify(opts.body);
    }
    const link = linkSignals(opts.signal, TIMEOUT_MS);
    let res: Response;
    try {
      res = await doFetch(url, { method, headers, body, signal: link.signal, cache: "no-store" });
    } catch {
      if (link.timedOut()) throw new ApiError(0, "timeout", "The server took too long to answer");
      if (opts.signal?.aborted) throw new ApiError(0, "aborted", "Request cancelled");
      throw new ApiError(0, "network", "Cannot reach the admin server");
    } finally {
      link.done();
    }
    if (!res.ok) {
      const err = await toError(res);
      if (res.status === 401 && opts.auth !== false) deps.onUnauthorized();
      if (res.status === 429) deps.onRateLimited();
      throw err;
    }
    if (opts.auth !== false) deps.onActivity?.();
    if (res.status === 204) return undefined as T;
    try {
      return (await res.json()) as T;
    } catch {
      throw new ApiError(res.status, "unexpected", "Unexpected response", res.headers.get("X-Request-ID"));
    }
  }

  async function request<T>(method: "GET" | "POST" | "DELETE", path: string, opts: RequestOptions = {}): Promise<T> {
    const url = buildUrl(path, opts.query);
    if (method !== "GET") {
      cache.clear();
      return send<T>(method, url, opts);
    }
    const hit = cache.get(url);
    if (hit) {
      opts.onCached?.(hit.data);
      if (now() - hit.at < CACHE_FRESH_MS) return hit.data as T;
    }
    const data = await send<T>(method, url, opts);
    if (cache.size >= CACHE_MAX) cache.delete(cache.keys().next().value as string);
    cache.set(url, { at: now(), data });
    return data;
  }

  return {
    request,
    get: (path, opts) => request("GET", path, opts),
    post: (path, body, opts) => request("POST", path, { ...opts, body: body ?? {} }),
    clearCache: () => cache.clear(),
  };
}
