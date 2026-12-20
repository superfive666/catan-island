// Users (docs/ADMIN-DESIGN.md §7.3, §11.7): toolbar (search debounced 250 ms, status and kind segmented, count) and
// the table with server-side sort and pagination. Filters live in the URL query.
import type { PageModule } from "../app/page.ts";
import type { AdminUserList, AdminUserSummary } from "../api/types.ts";
import { h, replace } from "../ui/dom.ts";
import { date, dateTime, int, pct, relative } from "../ui/format.ts";
import { S } from "../ui/strings.ts";
import { avatar, badge } from "../ui/components/basics.ts";
import { card } from "../ui/components/card.ts";
import { searchInput, segmented } from "../ui/components/inputs.ts";
import { emptyState, errorState, skeleton } from "../ui/components/states.ts";
import { type Column, pagination, rateBar, table } from "../ui/components/table.ts";
import { load } from "./shared.ts";

export const PAGE_SIZE = 25;
export const SEARCH_DEBOUNCE_MS = 250;
const SORTS = ["id", "created_at", "last_login_at", "nickname", "games", "wins", "win_rate"];

export interface UsersQuery {
  q: string;
  status: string;
  kind: string;
  sort: string;
  order: "asc" | "desc";
  page: number;
}

/** Reads and sanitises the list state from the URL query (bad values fall back to defaults). */
export function readUsersQuery(q: Record<string, string>): UsersQuery {
  const page = Number(q.page);
  return {
    q: (q.q ?? "").slice(0, 40),
    status: ["all", "active", "banned"].includes(q.status ?? "") ? (q.status as string) : "all",
    kind: ["all", "google", "dev"].includes(q.kind ?? "") ? (q.kind as string) : "all",
    sort: SORTS.includes(q.sort ?? "") ? (q.sort as string) : "created_at",
    order: q.order === "asc" ? "asc" : "desc",
    page: Number.isInteger(page) && page >= 1 && page <= 401 ? page : 1,
  };
}

export function userCell(u: Pick<AdminUserSummary, "id" | "nickname">): HTMLElement {
  return h(
    "span",
    { class: "user-cell" },
    avatar(u.id, u.nickname),
    h("a", { class: "user-name", href: `#/users/${u.id}` }, u.nickname),
    h("span", { class: "mono muted" }, `#${u.id}`),
  );
}

export function presenceCell(u: AdminUserSummary): HTMLElement {
  return h(
    "span",
    { class: "presence-cell" },
    h("span", { class: `presence ${u.online ? "on" : "off"}`, title: u.online ? S.users.online : S.users.offline }),
    h("span", { class: "sr-only" }, u.online ? S.users.online : S.users.offline),
    u.in_room ? h("a", { class: "mono room-link", href: `#/rooms?highlight=${u.in_room}` }, u.in_room) : null,
  );
}

const COLUMNS: Column<AdminUserSummary>[] = [
  { key: "user", label: S.users.cols.user, sort: "nickname", cell: userCell },
  { key: "kind", label: S.users.cols.kind, cell: (u) => badge(u.kind) },
  { key: "status", label: S.users.cols.status, cell: (u) => badge(u.status) },
  { key: "games", label: S.users.cols.games, num: true, sort: "games", cell: (u) => int(u.stats.games_played) },
  {
    key: "wl",
    label: S.users.cols.wl,
    num: true,
    sort: "wins",
    cell: (u) => `${int(u.stats.wins)}–${int(u.stats.losses)}`,
  },
  {
    key: "rate",
    label: S.users.cols.winRate,
    sort: "win_rate",
    cell: (u) => rateBar(u.stats.win_rate, pct(u.stats.win_rate, 0)),
  },
  {
    key: "last",
    label: S.users.cols.lastLogin,
    sort: "last_login_at",
    cell: (u) =>
      u.last_login_at
        ? h("span", { title: dateTime(u.last_login_at) }, relative(u.last_login_at))
        : h("span", { class: "muted" }, "—"),
  },
  {
    key: "joined",
    label: S.users.cols.joined,
    sort: "created_at",
    cell: (u) => h("span", { title: dateTime(u.created_at) }, date(u.created_at)),
  },
  { key: "presence", label: S.users.cols.presence, cell: presenceCell },
];

export const mountUsers: PageModule = (el, ctx) => {
  ctx.setCrumbs([{ label: S.users.title }]);
  let st = readUsersQuery(ctx.route.query);
  let timer: ReturnType<typeof setTimeout> | null = null;
  let ctrl: AbortController | null = null;
  const count = h("span", { class: "result-count num" });
  const search = searchInput({
    placeholder: S.users.search,
    label: S.users.search,
    value: st.q,
    onInput: (v) => {
      if (timer) clearTimeout(timer);
      timer = setTimeout(() => {
        st = { ...st, q: v.trim().slice(0, 40), page: 1 };
        void refresh();
      }, SEARCH_DEBOUNCE_MS);
    },
  });
  const status = segmented({
    label: S.users.cols.status,
    value: st.status,
    options: (["all", "active", "banned"] as const).map((v) => ({ value: v, label: S.users.status[v] })),
    onChange: (v) => {
      st = { ...st, status: v, page: 1 };
      void refresh();
    },
  });
  const kind = segmented({
    label: S.users.cols.kind,
    value: st.kind,
    options: (["all", "google", "dev"] as const).map((v) => ({ value: v, label: S.users.kind[v] })),
    onChange: (v) => {
      st = { ...st, kind: v, page: 1 };
      void refresh();
    },
  });
  const toolbar = card(
    { span: [12], cls: "toolbar-card" },
    h("div", { class: "filters" }, search.el, status.el, kind.el, count),
  );
  const list = card({ span: [12], cls: "table-card" }, skeleton("table", 10));
  el.append(h("div", { class: "bento" }, toolbar.el, list.el));

  function render(res: AdminUserList): void {
    count.textContent = S.users.results(int(res.total));
    list.set(
      table({
        caption: S.users.title,
        columns: COLUMNS,
        rows: res.users,
        sort: { key: st.sort, order: st.order },
        onSort: (key) => {
          st = { ...st, sort: key, order: st.sort === key && st.order === "desc" ? "asc" : "desc", page: 1 };
          void refresh();
        },
        href: (u) => `#/users/${u.id}`,
        empty: emptyState(S.users.empty),
      }),
      pagination({ total: res.total, limit: PAGE_SIZE, offset: (st.page - 1) * PAGE_SIZE }, (offset) => {
        st = { ...st, page: Math.floor(offset / PAGE_SIZE) + 1 };
        void refresh();
      }),
    );
  }

  async function refresh(): Promise<void> {
    ctx.setQuery({
      q: st.q || null,
      status: st.status === "all" ? null : st.status,
      kind: st.kind === "all" ? null : st.kind,
      sort: st.sort === "created_at" ? null : st.sort,
      order: st.order === "desc" ? null : st.order,
      page: st.page === 1 ? null : st.page,
    });
    ctrl?.abort();
    ctrl = new AbortController();
    const signal = AbortSignal.any ? AbortSignal.any([ctx.signal, ctrl.signal]) : ctx.signal;
    list.el.classList.add("is-loading");
    await load(
      () =>
        ctx.api.users(
          {
            q: st.q || undefined,
            status: st.status,
            kind: st.kind,
            sort: st.sort,
            order: st.order,
            limit: PAGE_SIZE,
            offset: (st.page - 1) * PAGE_SIZE,
          },
          { signal },
        ),
      render,
      (e) => list.set(errorState(e, () => void refresh())),
    );
    list.el.classList.remove("is-loading");
  }

  void refresh();
  return () => {
    if (timer) clearTimeout(timer);
    ctrl?.abort();
    replace(el);
  };
};
