// Command palette (docs/ADMIN-DESIGN.md §7.7): ⌘K / Ctrl+K. Pages, analytics tabs, "User #id", "Room 123456",
// and up to 6 player matches from GET /users (debounced 200 ms, min 2 chars). Arrows move, Enter opens, Esc closes,
// focus is trapped while open and restored afterwards.
import type { Api } from "../../api/endpoints.ts";
import type { AdminUserSummary } from "../../api/types.ts";
import { type Disposer, h, replace } from "../dom.ts";
import { islandOpen } from "../fx/fx.ts";
import { type IconName, icon } from "../icons.ts";
import { S } from "../strings.ts";
import { avatar } from "./basics.ts";

export interface PaletteItem {
  id: string;
  group: string;
  label: string;
  hint?: string;
  icon: IconName;
  href: string;
  user?: AdminUserSummary;
}

const PAGES: Array<Omit<PaletteItem, "id" | "group">> = [
  { label: S.nav.dashboard, icon: "dashboard", href: "#/" },
  { label: `${S.nav.analytics} · ${S.analytics.tabs.activity}`, icon: "analytics", href: "#/analytics/activity" },
  { label: `${S.nav.analytics} · ${S.analytics.tabs.games}`, icon: "analytics", href: "#/analytics/games" },
  { label: `${S.nav.analytics} · ${S.analytics.tabs.dice}`, icon: "dice", href: "#/analytics/dice" },
  { label: `${S.nav.analytics} · ${S.analytics.tabs.wins}`, icon: "trophy", href: "#/analytics/wins" },
  { label: `${S.nav.analytics} · ${S.analytics.tabs.economy}`, icon: "coins", href: "#/analytics/economy" },
  { label: `${S.nav.analytics} · ${S.analytics.tabs.bots}`, icon: "bot", href: "#/analytics/bots" },
  { label: S.nav.users, icon: "users", href: "#/users" },
  { label: S.nav.rooms, icon: "rooms", href: "#/rooms" },
  { label: S.nav.games, icon: "games", href: "#/games" },
  { label: S.nav.audit, icon: "audit", href: "#/audit" },
  { label: S.nav.system, icon: "system", href: "#/system" },
];

/** The items that need no server: pages matching the query, plus "User #id" and "Room 123456" shortcuts. */
export function staticItems(query: string): PaletteItem[] {
  const q = query.trim().toLowerCase();
  const out: PaletteItem[] = [];
  const idm = /^#?([1-9][0-9]{0,18})$/.exec(q);
  if (/^[1-9][0-9]{5}$/.test(q)) {
    out.push({
      id: `room-${q}`,
      group: S.palette.rooms,
      label: S.palette.room(q),
      icon: "rooms",
      href: `#/rooms?highlight=${q}`,
    });
  }
  if (idm?.[1]) {
    out.push({
      id: `user-${idm[1]}`,
      group: S.palette.users,
      label: S.palette.userById(idm[1]),
      icon: "user",
      href: `#/users/${idm[1]}`,
    });
  }
  PAGES.filter((p) => !q || p.label.toLowerCase().includes(q)).forEach((p) =>
    out.push({ ...p, id: `page-${p.href}`, group: S.palette.pages }),
  );
  return out;
}

export interface PaletteDeps {
  api: Pick<Api, "users">;
  go: (href: string) => void;
}

/** Registers the global shortcut. Returns a function that opens the palette programmatically. */
export function installPalette(deps: PaletteDeps, d: Disposer, enabled: () => boolean): () => void {
  let openHandle: (() => void) | null = null;
  const open = (): void => {
    if (openHandle || !enabled()) return;
    openHandle = openPalette(deps, () => (openHandle = null));
  };
  d.listen(document, "keydown", (ev: Event) => {
    const e = ev as KeyboardEvent;
    if ((e.metaKey || e.ctrlKey) && !e.altKey && e.key.toLowerCase() === "k") {
      e.preventDefault();
      if (openHandle) openHandle();
      else open();
    }
  });
  d.add(() => openHandle?.());
  return open;
}

/** Opens the palette; returns its close function. */
export function openPalette(deps: PaletteDeps, onClosed: () => void): () => void {
  const opener = document.activeElement as HTMLElement | null;
  const input = h("input", {
    class: "palette-input",
    type: "text",
    placeholder: S.palette.placeholder,
    "aria-label": S.palette.placeholder,
    role: "combobox",
    "aria-expanded": "true",
    "aria-controls": "palette-list",
    "aria-autocomplete": "list",
    autocomplete: "off",
    spellcheck: "false",
    maxlength: 40,
  });
  const list = h("ul", { class: "palette-list", id: "palette-list", role: "listbox", "aria-label": S.palette.pages });
  const panel = h(
    "div",
    { class: "palette", role: "dialog", "aria-modal": "true", "aria-label": S.nav.search },
    h(
      "div",
      { class: "palette-head" },
      h("span", { class: "palette-ico", "aria-hidden": "true" }, icon("search", 18)),
      input,
      h("kbd", { class: "kbd" }, "Esc"),
    ),
    list,
    h("p", { class: "palette-foot" }, S.palette.hint),
  );
  const backdrop = h("div", { class: "palette-backdrop" }, panel);
  let items: PaletteItem[] = [];
  let users: PaletteItem[] = [];
  let active = 0;
  let timer: ReturnType<typeof setTimeout> | null = null;
  let ctrl: AbortController | null = null;
  let closed = false;

  function render(): void {
    items = [...staticItems(input.value), ...users];
    active = Math.min(active, Math.max(0, items.length - 1));
    if (!items.length) {
      replace(list, h("li", { class: "palette-empty" }, S.palette.none));
      input.removeAttribute("aria-activedescendant");
      return;
    }
    let group = "";
    const rows: HTMLElement[] = [];
    items.forEach((it, i) => {
      if (it.group !== group) {
        group = it.group;
        rows.push(h("li", { class: "palette-group", role: "presentation" }, group));
      }
      const opt = h(
        "li",
        {
          id: `pal-${i}`,
          class: `palette-item${i === active ? " on" : ""}`,
          role: "option",
          "aria-selected": String(i === active),
          "data-href": it.href,
        },
        it.user ? avatar(it.user.id, it.user.nickname) : h("span", { class: "palette-item-ico" }, icon(it.icon, 16)),
        h("span", { class: "palette-label" }, it.label),
        it.hint ? h("span", { class: "palette-hint mono" }, it.hint) : null,
      );
      opt.addEventListener("mousemove", () => {
        if (active !== i) {
          active = i;
          render();
        }
      });
      opt.addEventListener("click", () => choose(i));
      rows.push(opt);
    });
    replace(list, rows);
    input.setAttribute("aria-activedescendant", `pal-${active}`);
    list.querySelector(".palette-item.on")?.scrollIntoView?.({ block: "nearest" });
  }

  function search(): void {
    const q = input.value.trim();
    if (timer) clearTimeout(timer);
    ctrl?.abort();
    if (Array.from(q).length < 2 || /^#?\d+$/.test(q)) {
      users = [];
      return;
    }
    timer = setTimeout(() => {
      ctrl = new AbortController();
      deps.api
        .users({ q, limit: 6 }, { signal: ctrl.signal })
        .then((res) => {
          if (closed) return;
          users = res.users.slice(0, 6).map((u) => ({
            id: `u-${u.id}`,
            group: S.palette.users,
            label: u.nickname,
            hint: `#${u.id}`,
            icon: "user" as const,
            href: `#/users/${u.id}`,
            user: u,
          }));
          render();
        })
        .catch(() => undefined);
    }, 200);
  }

  function choose(i: number): void {
    const it = items[i];
    if (!it) return;
    close();
    deps.go(it.href);
  }

  function close(): void {
    if (closed) return;
    closed = true;
    if (timer) clearTimeout(timer);
    ctrl?.abort();
    backdrop.remove();
    opener?.focus?.();
    onClosed();
  }

  input.addEventListener("input", () => {
    active = 0;
    users = [];
    render();
    search();
  });
  backdrop.addEventListener("keydown", (ev) => {
    if (ev.key === "Escape") {
      ev.preventDefault();
      close();
    } else if (ev.key === "ArrowDown" || ev.key === "ArrowUp") {
      ev.preventDefault();
      if (!items.length) return;
      active = (active + (ev.key === "ArrowDown" ? 1 : -1) + items.length) % items.length;
      render();
    } else if (ev.key === "Enter") {
      ev.preventDefault();
      choose(active);
    } else if (ev.key === "Tab") {
      ev.preventDefault();
      input.focus();
    }
  });
  backdrop.addEventListener("mousedown", (ev) => {
    if (ev.target === backdrop) close();
  });
  document.body.append(backdrop);
  render();
  // 动态岛变形: the panel grows out of the topbar search pill (also for ⌘K, so it always reads as "search opened").
  islandOpen(panel, document.querySelector(".search-btn"));
  input.focus();
  return close;
}
