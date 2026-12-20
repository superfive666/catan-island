// App shell (docs/ADMIN-DESIGN.md §11.6): sidebar (248 px, collapsible to a 72 px rail), sticky topbar with
// breadcrumb, contextual controls, ⌘K search, live indicator and local clock, and the content outlet where pages
// mount. It also owns routing: guard, abort-on-navigate, page cleanup and the route cross-fade.
import type { Api } from "../api/endpoints.ts";
import { type Child, type Disposer, disposer, h, replace } from "../ui/dom.ts";
import { clock, countdown, relative, utcLabel } from "../ui/format.ts";
import { type IconName, icon } from "../ui/icons.ts";
import { S } from "../ui/strings.ts";
import { livePulse } from "../ui/components/basics.ts";
import { installPalette } from "../ui/components/palette.ts";
import { toast } from "../ui/components/toast.ts";
import type { Crumb, PageContext, PageModule } from "./page.ts";
import { type Route, type RouteName, buildHash, guard, loginHash, matchRoute, navigate } from "./router.ts";
import { clearSession, secondsLeft, session, token } from "./session.ts";

export const RAIL_KEY = "harbourmaster.rail";

const NAV: Array<{ name: RouteName; label: string; icon: IconName; href: string }> = [
  { name: "dashboard", label: S.nav.dashboard, icon: "dashboard", href: "#/" },
  { name: "analytics", label: S.nav.analytics, icon: "analytics", href: "#/analytics/activity" },
  { name: "users", label: S.nav.users, icon: "users", href: "#/users" },
  { name: "rooms", label: S.nav.rooms, icon: "rooms", href: "#/rooms" },
  { name: "games", label: S.nav.games, icon: "games", href: "#/games" },
  { name: "audit", label: S.nav.audit, icon: "audit", href: "#/audit" },
  { name: "system", label: S.nav.system, icon: "system", href: "#/system" },
];

/** Which nav item a route lights up (detail pages light their list). */
function section(name: RouteName): RouteName {
  if (name === "user") return "users";
  if (name === "game") return "games";
  return name;
}

/** The gold hex logo with the anchor (brand block, login). */
export function logo(size: 28 | 40 = 28): HTMLElement {
  return h(
    "span",
    { class: `logo logo-${size}`, "aria-hidden": "true" },
    icon("anchor", Math.round(size * 0.55), "logo-anchor"),
  );
}

export interface ShellDeps {
  api: Api;
  pages: Record<RouteName, PageModule>;
  /** Reads the env pill once per session (GET /system, cached). */
  loadEnv?: () => Promise<string | null>;
}

export interface Shell {
  root: HTMLElement;
  start(): void;
  stop(): void;
  /** Handles a 401: forget the token, go to login with the "Session expired" banner. */
  expire(): void;
}

function readRail(): boolean {
  try {
    return localStorage.getItem(RAIL_KEY) === "1";
  } catch {
    return false;
  }
}

export function createShell(deps: ShellDeps): Shell {
  const d: Disposer = disposer();
  const navLinks = new Map<RouteName, HTMLAnchorElement>();
  const navList = h(
    "ul",
    { class: "nav-list" },
    NAV.map((n) => {
      const a = h(
        "a",
        { class: "nav-item", href: n.href, title: n.label },
        h("span", { class: "nav-ico" }, icon(n.icon, 18)),
        h("span", { class: "nav-label" }, n.label),
      );
      navLinks.set(n.name, a);
      return h("li", null, a);
    }),
  );
  const envPill = h("span", { class: "env-pill", hidden: true });
  const expiry = h("span", { class: "expiry num" });
  const signOut = h(
    "button",
    { type: "button", class: "nav-item signout", title: S.nav.signOut },
    h("span", { class: "nav-ico" }, icon("logout", 18)),
    h("span", { class: "nav-label" }, S.nav.signOut),
  );
  const railBtn = h(
    "button",
    { type: "button", class: "rail-toggle", "aria-label": S.nav.collapse, title: S.nav.collapse },
    icon("sidebar", 16),
  );
  const sidebar = h(
    "aside",
    { class: "sidebar", "aria-label": "Main" },
    h(
      "div",
      { class: "brand" },
      logo(28),
      h(
        "div",
        { class: "brand-text" },
        h("span", { class: "brand-name" }, S.brand.product),
        h("span", { class: "brand-sub" }, S.brand.console),
      ),
      railBtn,
    ),
    h("div", { class: "brand-divider", "aria-hidden": "true" }),
    h("nav", { class: "nav", "aria-label": "Sections" }, navList),
    h(
      "div",
      { class: "side-foot" },
      h(
        "div",
        { class: "side-meta" },
        envPill,
        h("span", { class: "expiry-wrap", title: S.nav.expiresIn }, icon("clock", 13), expiry),
      ),
      signOut,
    ),
  );

  const crumbsEl = h("nav", { class: "crumbs", "aria-label": "Breadcrumb" });
  const toolbar = h("div", { class: "toolbar" });
  const liveEl = h("span", { class: "live-ind", hidden: true });
  const clockEl = h("span", { class: "clock num" });
  const menuBtn = h(
    "button",
    { type: "button", class: "menu-btn", "aria-label": S.nav.menu, "aria-expanded": "false" },
    icon("menu", 18),
  );
  const searchBtn = h(
    "button",
    { type: "button", class: "search-btn", "aria-label": S.nav.search },
    icon("search", 15),
    h("span", { class: "search-btn-label" }, S.nav.search),
    h("kbd", { class: "kbd" }, "⌘K"),
  );
  const topbar = h(
    "header",
    { class: "topbar" },
    menuBtn,
    crumbsEl,
    toolbar,
    h("div", { class: "top-right" }, searchBtn, liveEl, clockEl),
  );
  const outlet = h("main", { class: "content", id: "main", tabindex: -1 });
  const root = h(
    "div",
    { class: "app" },
    h(
      "a",
      { class: "skip", href: "#main", onclick: (ev: Event) => (ev.preventDefault(), outlet.focus()) },
      "Skip to content",
    ),
    sidebar,
    h("div", { class: "main-col" }, topbar, outlet),
  );

  let current: { route: Route; cleanup: () => void; ctrl: AbortController } | null = null;
  let liveAt: Date | null = null;
  let envLoaded = false;
  let expiring = false;

  function setRail(on: boolean): void {
    root.classList.toggle("rail", on);
    railBtn.setAttribute("aria-label", on ? S.nav.expand : S.nav.collapse);
    railBtn.title = on ? S.nav.expand : S.nav.collapse;
    try {
      localStorage.setItem(RAIL_KEY, on ? "1" : "0");
    } catch {
      // Storage may be disabled; the toggle still works for this page view.
    }
  }

  function tick(): void {
    const now = new Date();
    clockEl.textContent = `${clock(now)} ${utcLabel(-now.getTimezoneOffset())}`;
    const left = secondsLeft(session.get());
    expiry.textContent = left === null ? "" : countdown(left);
    if (left === 0 && current && current.route.name !== "login") expire();
    if (liveAt) {
      liveEl.hidden = false;
      replace(
        liveEl,
        livePulse(),
        h("span", null, `${S.nav.live} · ${S.nav.updated} ${relative(liveAt.toISOString())}`),
      );
    } else liveEl.hidden = true;
  }

  function setCrumbs(crumbs: Crumb[]): void {
    replace(
      crumbsEl,
      h(
        "ol",
        null,
        crumbs.map((c, i) =>
          h(
            "li",
            null,
            c.href && i < crumbs.length - 1
              ? h("a", { href: c.href }, c.label)
              : h("span", { "aria-current": i === crumbs.length - 1 ? "page" : null }, c.label),
          ),
        ),
      ),
    );
    document.title = `${crumbs.map((c) => c.label).join(" / ")} · ${S.brand.console}`;
  }

  function loadEnv(): void {
    if (envLoaded || !deps.loadEnv) return;
    envLoaded = true;
    deps
      .loadEnv()
      .then((env) => {
        if (!env) return;
        envPill.hidden = false;
        envPill.textContent = env;
        envPill.className = `env-pill ${env === "production" ? "env-prod" : "env-dev"}`;
      })
      .catch(() => {
        envLoaded = false;
      });
  }

  function mount(route: Route): void {
    if (current) {
      current.ctrl.abort();
      current.cleanup();
    }
    liveAt = null;
    replace(toolbar);
    const login = route.name === "login";
    root.classList.toggle("login-mode", login);
    root.classList.remove("nav-open");
    menuBtn.setAttribute("aria-expanded", "false");
    const active = section(route.name);
    for (const [name, a] of navLinks) {
      a.classList.toggle("on", name === active);
      if (name === active) a.setAttribute("aria-current", "page");
      else a.removeAttribute("aria-current");
    }
    if (!login) loadEnv();
    const ctrl = new AbortController();
    const pageEl = h("div", { class: `page page-${route.name}` });
    replace(outlet, pageEl);
    const ctx: PageContext = {
      route,
      api: deps.api,
      signal: ctrl.signal,
      setCrumbs,
      setToolbar: (node: Child) => replace(toolbar, node),
      markLive: (at) => {
        liveAt = at;
        tick();
      },
      go: (hash) => navigate(hash),
      setQuery: (query) => {
        const path = route.hash.split("?")[0]?.replace(/^#/, "") ?? "/";
        const next = buildHash(path, query);
        history.replaceState(null, "", next);
        if (current) current.route = matchRoute(next);
      },
    };
    const cleanup = deps.pages[route.name](pageEl, ctx);
    current = { route, cleanup, ctrl };
    if (!login) outlet.scrollTo?.({ top: 0 });
    tick();
  }

  function onHash(): void {
    const route = matchRoute(location.hash);
    const redirect = guard(route, Boolean(token()));
    if (redirect) {
      navigate(redirect, true);
      return;
    }
    if (current && current.route.hash === route.hash) return;
    expiring = false;
    mount(route);
  }

  function expire(): void {
    if (expiring) return;
    expiring = true;
    clearSession();
    envLoaded = false;
    const here = current?.route.name === "login" ? "#/" : (current?.route.hash ?? location.hash);
    navigate(loginHash(here, true), true);
  }

  railBtn.addEventListener("click", () => setRail(!root.classList.contains("rail")));
  menuBtn.addEventListener("click", () => {
    const open = !root.classList.contains("nav-open");
    root.classList.toggle("nav-open", open);
    menuBtn.setAttribute("aria-expanded", String(open));
  });
  signOut.addEventListener("click", () => {
    void deps.api
      .logout()
      .catch(() => undefined)
      .finally(() => {
        clearSession();
        envLoaded = false;
        navigate(buildHash("/login", { out: 1 }), true);
      });
  });
  const openPalette = installPalette(
    { api: deps.api, go: (href) => navigate(href) },
    d,
    () => Boolean(token()) && current?.route.name !== "login",
  );
  searchBtn.addEventListener("click", openPalette);
  setRail(readRail());

  return {
    root,
    start() {
      d.listen(window, "hashchange", onHash);
      const timer = setInterval(tick, 1000);
      d.add(() => clearInterval(timer));
      onHash();
    },
    stop() {
      if (current) {
        current.ctrl.abort();
        current.cleanup();
        current = null;
      }
      d.dispose();
    },
    expire,
  };
}

/** Shell-level 429 handler. */
export function rateLimited(): void {
  toast("warn", S.states.rateLimited);
}
