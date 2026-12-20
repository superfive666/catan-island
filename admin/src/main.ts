// Boot (docs/ADMIN-DESIGN.md §10.2): styles, API client wired to the session, shell, router start.
import "./styles/tokens.css";
import "./styles/base.css";
import "./styles/layout.css";
import "./styles/components.css";
import "./styles/charts.css";
import "./styles/pages.css";
import "./styles/fx.css";
import "./styles/motion.css";
import { createClient } from "./api/client.ts";
import { createApi } from "./api/endpoints.ts";
import type { PageModule } from "./app/page.ts";
import type { RouteName } from "./app/router.ts";
import { touch, token } from "./app/session.ts";
import { createShell, rateLimited } from "./app/shell.ts";
import { mountAnalytics } from "./pages/analytics.ts";
import { mountAudit } from "./pages/audit.ts";
import { mountDashboard } from "./pages/dashboard.ts";
import { mountGameDetail } from "./pages/game-detail.ts";
import { mountGames } from "./pages/games.ts";
import { mountLogin } from "./pages/login.ts";
import { mountNotFound } from "./pages/not-found.ts";
import { mountRooms } from "./pages/rooms.ts";
import { mountSystem } from "./pages/system.ts";
import { mountUserDetail } from "./pages/user-detail.ts";
import { mountUsers } from "./pages/users.ts";
import { installFx } from "./ui/fx/fx.ts";

export const PAGES: Record<RouteName, PageModule> = {
  login: mountLogin,
  dashboard: mountDashboard,
  analytics: mountAnalytics,
  users: mountUsers,
  user: mountUserDetail,
  rooms: mountRooms,
  games: mountGames,
  game: mountGameDetail,
  audit: mountAudit,
  system: mountSystem,
  notFound: mountNotFound,
};

function boot(): void {
  const host = document.getElementById("app");
  if (!host) return;
  let expire = (): void => undefined;
  const client = createClient({
    getToken: token,
    onUnauthorized: () => expire(),
    onRateLimited: rateLimited,
    onActivity: () => touch(),
  });
  const api = createApi(client);
  let env: string | null = null;
  const shell = createShell({
    api,
    pages: PAGES,
    loadEnv: async () => {
      if (env) return env;
      env = (await api.system()).config.env;
      return env;
    },
  });
  expire = shell.expire;
  host.replaceChildren(shell.root);
  host.classList.remove("boot");
  host.removeAttribute("aria-busy");
  shell.start();
  installFx();
}

boot();
