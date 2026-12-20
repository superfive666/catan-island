// Dev-only mock of /api/admin/v1 served from src/fixtures (the §8.3 examples), for UI work before or without the
// Go admin listener. Enabled with HARBOURMASTER_MOCK=1 (empty variants with HARBOURMASTER_MOCK=empty). Never bundled.
import { readFileSync } from "node:fs";
import type { IncomingMessage, ServerResponse } from "node:http";
import { join } from "node:path";
import type { Plugin } from "vite";

const DEV_PASSWORD = "harbourmaster-dev";
const REPORTS: Record<string, string> = {
  activity: "AdminActivityReport",
  games: "AdminGamesReport",
  dice: "AdminDiceReport",
  wins: "AdminWinsReport",
  economy: "AdminEconomyReport",
  actors: "AdminActorsReport",
};

function fixture(dir: string, name: string, empty: boolean): unknown {
  const tryRead = (n: string): string | null => {
    try {
      return readFileSync(join(dir, `${n}.json`), "utf8");
    } catch {
      return null;
    }
  };
  const text = (empty && tryRead(`${name}.empty`)) || tryRead(name);
  return text ? JSON.parse(text) : null;
}

function send(res: ServerResponse, status: number, body?: unknown): void {
  res.statusCode = status;
  res.setHeader("Content-Type", "application/json");
  res.setHeader("X-Request-ID", "mock-req-0001");
  res.end(body === undefined ? "" : JSON.stringify(body));
}

const err = (code: string, message: string): unknown => ({ error: { code, message } });

async function readBody(req: IncomingMessage): Promise<Record<string, unknown>> {
  let raw = "";
  for await (const chunk of req) raw += String(chunk);
  try {
    return raw ? (JSON.parse(raw) as Record<string, unknown>) : {};
  } catch {
    return {};
  }
}

/** The mock middleware plugin. `mode` is "full" or "empty". */
export function mockApi(fixturesDir: string, mode: "full" | "empty"): Plugin {
  const empty = mode === "empty";
  const get = (n: string): unknown => fixture(fixturesDir, n, empty);
  return {
    name: "harbourmaster-mock-api",
    apply: "serve",
    configureServer(server) {
      server.middlewares.use("/api/admin/v1", (req, res) => {
        void (async () => {
          const url = new URL(req.url ?? "/", "http://mock");
          const path = url.pathname;
          const method = req.method ?? "GET";
          await new Promise((r) => setTimeout(r, 250 + Math.floor(Math.random() * 350)));
          if (path === "/session" && method === "POST") {
            const body = await readBody(req);
            return body.password === DEV_PASSWORD
              ? send(res, 200, get("AdminSession"))
              : send(res, 401, err("unauthenticated", "wrong password"));
          }
          if (!String(req.headers.authorization ?? "").startsWith("Bearer "))
            return send(res, 401, err("unauthenticated", "sign in"));
          if (path === "/session" && method === "DELETE") return send(res, 204);
          if (path === "/session") return send(res, 200, { ...(get("AdminSession") as object), token: null });
          if (path === "/overview") return send(res, 200, get("AdminOverview"));
          const rep = /^\/analytics\/([a-z]+)$/.exec(path);
          if (rep?.[1] && REPORTS[rep[1]]) return send(res, 200, get(REPORTS[rep[1]] as string));
          if (path === "/users") return send(res, 200, get("AdminUserList"));
          const mod = /^\/users\/(\d+)\/(ban|unban|revoke-sessions|remove-from-room|reset-nickname)$/.exec(path);
          if (mod && method === "POST")
            return send(
              res,
              200,
              get(mod[2] === "unban" ? "AdminModerationResult.unban" : "AdminModerationResult.ban"),
            );
          const u = /^\/users\/(\d+)$/.exec(path);
          if (u)
            return u[1] === "6"
              ? send(res, 200, get("AdminUserDetail"))
              : u[1] === "999"
                ? send(res, 404, err("not_found", "not found"))
                : send(res, 200, get("AdminUserDetail.active"));
          if (path === "/rooms/live") return send(res, 200, get("AdminLiveRooms"));
          if (/^\/rooms\/\d{6}\/quarantine$/.test(path) && method === "POST")
            return send(res, 200, get("AdminRoomActionResult"));
          if (path === "/games") return send(res, 200, get("AdminGameList"));
          if (/^\/games\/\d+$/.test(path)) return send(res, 200, get("AdminGameDetail"));
          if (path === "/audit") return send(res, 200, get("AdminAuditList"));
          if (path === "/system") return send(res, 200, get("AdminSystem"));
          return send(res, 404, err("not_found", "not found"));
        })();
      });
    },
  };
}
