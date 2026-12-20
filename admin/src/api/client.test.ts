// F-03 client error paths, F-04 bearer header and tz_offset (docs/ADMIN-DESIGN.md §12.2).
import { afterEach, describe, expect, it, vi } from "vitest";
import type { PageModule } from "../app/page.ts";
import type { RouteName } from "../app/router.ts";
import { TOKEN_KEY, saveLogin, session } from "../app/session.ts";
import { createShell } from "../app/shell.ts";
import { FX, fakeApi, flush } from "../test/fake.ts";
import { clearToasts } from "../ui/components/toast.ts";
import { API_BASE, ApiError, TIMEOUT_MS, createClient } from "./client.ts";
import { createApi, tzOffset } from "./endpoints.ts";

const json = (status: number, body: unknown): Response =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

function setup(respond: (url: string, init: RequestInit) => Promise<Response> | Response) {
  const calls: Array<{ url: string; init: RequestInit }> = [];
  const deps = {
    getToken: () => "tok-123",
    onUnauthorized: vi.fn(),
    onRateLimited: vi.fn(),
    fetchImpl: (async (input: RequestInfo | URL, init?: RequestInit) => {
      calls.push({ url: String(input), init: init ?? {} });
      return respond(String(input), init ?? {});
    }) as typeof fetch,
  };
  const client = createClient(deps);
  return { client, api: createApi(client), calls, deps };
}

afterEach(() => {
  vi.useRealTimers();
  clearToasts();
});

describe("F-03 client errors", () => {
  it("401 on an authenticated call reports the expiry", async () => {
    const { api, deps } = setup(() => json(401, { error: { code: "unauthorized", message: "Sign in again" } }));
    await expect(api.overview()).rejects.toMatchObject({ status: 401, code: "unauthorized", message: "Sign in again" });
    expect(deps.onUnauthorized).toHaveBeenCalledOnce();
  });

  it("401 on login is a wrong password, not an expiry", async () => {
    const { api, deps } = setup(() => json(401, { error: { code: "unauthorized", message: "Wrong password" } }));
    await expect(api.login("x")).rejects.toBeInstanceOf(ApiError);
    expect(deps.onUnauthorized).not.toHaveBeenCalled();
  });

  it("429 calls the rate-limit hook", async () => {
    const { api, deps } = setup(() => json(429, { error: { code: "rate_limited", message: "Slow down" } }));
    await expect(api.users({})).rejects.toMatchObject({ status: 429 });
    expect(deps.onRateLimited).toHaveBeenCalledOnce();
  });

  it("non-JSON error bodies become 'Unexpected response'", async () => {
    const { api } = setup(() => new Response("<html>bad gateway</html>", { status: 502 }));
    await expect(api.system()).rejects.toMatchObject({ status: 502, message: "Unexpected response" });
  });

  it("times out after 15 s", async () => {
    vi.useFakeTimers();
    const { api } = setup(
      (_url, init) =>
        new Promise<Response>((_, reject) => init.signal?.addEventListener("abort", () => reject(new Error("abort")))),
    );
    const p = api.system();
    const caught = p.catch((e: unknown) => e);
    await vi.advanceTimersByTimeAsync(TIMEOUT_MS + 1);
    expect(await caught).toMatchObject({ status: 0, code: "timeout" });
  });

  it("a caller abort is reported as aborted", async () => {
    const ctrl = new AbortController();
    const { api } = setup(
      (_url, init) =>
        new Promise<Response>((_, reject) => init.signal?.addEventListener("abort", () => reject(new Error("abort")))),
    );
    const p = api.system({ signal: ctrl.signal }).catch((e: unknown) => e);
    ctrl.abort();
    expect(((await p) as ApiError).aborted).toBe(true);
  });

  it("the shell's expire clears the token and lands on login with the expired flag", async () => {
    sessionStorage.clear();
    // The fixture's absolute expiry is a fixed timestamp; move it into the future so the test is clock-independent.
    saveLogin({ ...FX.session(), expires_at: new Date(Date.now() + 3_600_000).toISOString() });
    expect(sessionStorage.getItem(TOKEN_KEY)).not.toBeNull();
    const stub: PageModule = () => () => undefined;
    const pages = Object.fromEntries(
      ["login", "dashboard", "analytics", "users", "user", "rooms", "games", "game", "audit", "system", "notFound"].map(
        (n) => [n, stub],
      ),
    ) as Record<RouteName, PageModule>;
    history.replaceState(null, "", "#/users");
    const shell = createShell({ api: fakeApi(), pages, loadEnv: async () => "dev" });
    shell.start();
    await flush();
    shell.expire();
    expect(sessionStorage.getItem(TOKEN_KEY)).toBeNull();
    expect(session.get().token).toBeNull();
    expect(location.hash).toBe("#/login?next=%23%2Fusers&expired=1");
    shell.stop();
  });
});

describe("F-04 requests", () => {
  it("sends the bearer header and never the token in the URL", async () => {
    const { api, calls } = setup(() => json(200, FX.system()));
    await api.system();
    const headers = calls[0]?.init.headers as Record<string, string>;
    expect(headers.Authorization).toBe("Bearer tok-123");
    expect(calls[0]?.url).toBe(`${API_BASE}/system`);
    expect(calls[0]?.url).not.toContain("tok-123");
  });

  it("login sends no bearer and posts JSON", async () => {
    const { api, calls } = setup(() => json(200, FX.session()));
    await api.login("pw");
    const headers = calls[0]?.init.headers as Record<string, string>;
    expect(headers.Authorization).toBeUndefined();
    expect(headers["Content-Type"]).toBe("application/json");
    expect(calls[0]?.init.body).toBe(JSON.stringify({ password: "pw" }));
  });

  it("overview, reports and games carry tz_offset", async () => {
    const { api, calls } = setup(() => json(200, {}));
    await api.overview();
    await api.report("dice", { from: "2026-01-01", to: "2026-01-31" });
    await api.games({ status: "finished" });
    const tz = `tz_offset=${tzOffset()}`;
    expect(calls.map((c) => c.url)).toEqual([
      `${API_BASE}/overview?${tz}`,
      `${API_BASE}/analytics/dice?from=2026-01-01&to=2026-01-31&${tz}`,
      `${API_BASE}/games?status=finished&${tz}`,
    ]);
  });

  it("caches GETs for 20 s and clears the cache on writes", async () => {
    const { api, calls } = setup(() => json(200, FX.system()));
    await api.system();
    await api.system();
    expect(calls).toHaveLength(1);
    await api.moderate("7", "revoke-sessions");
    await api.system();
    expect(calls).toHaveLength(3);
    expect(calls[1]?.url).toBe(`${API_BASE}/users/7/revoke-sessions`);
  });
});
