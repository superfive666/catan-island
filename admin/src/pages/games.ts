// Game history (docs/ADMIN-DESIGN.md §7.4, §11.7): status segmented + range picker + sort, then the table.
import type { AdminGameList } from "../api/types.ts";
import type { PageModule } from "../app/page.ts";
import { h, replace } from "../ui/dom.ts";
import { int } from "../ui/format.ts";
import { S } from "../ui/strings.ts";
import { card } from "../ui/components/card.ts";
import { segmented } from "../ui/components/inputs.ts";
import { type DayRange, rangeFromQuery, rangePicker } from "../ui/components/range-picker.ts";
import { emptyState, errorState, skeleton } from "../ui/components/states.ts";
import { pagination, table } from "../ui/components/table.ts";
import { gameColumns, load } from "./shared.ts";
import { PAGE_SIZE } from "./users.ts";

const STATUSES = ["all", "playing", "finished", "abandoned"] as const;
const SORTS = ["started_at", "duration", "actions"];

export const mountGames: PageModule = (el, ctx) => {
  ctx.setCrumbs([{ label: S.games.title }]);
  const q = ctx.route.query;
  const page0 = Number(q.page);
  const st = {
    status: (STATUSES as readonly string[]).includes(q.status ?? "") ? (q.status as string) : "all",
    range: rangeFromQuery(q) as DayRange,
    sort: SORTS.includes(q.sort ?? "") ? (q.sort as string) : "started_at",
    order: q.order === "asc" ? ("asc" as const) : ("desc" as const),
    page: Number.isInteger(page0) && page0 >= 1 && page0 <= 401 ? page0 : 1,
  };
  let ctrl: AbortController | null = null;
  const count = h("span", { class: "result-count num" });
  const status = segmented({
    label: S.games.cols.status,
    value: st.status,
    options: STATUSES.map((v) => ({ value: v, label: S.games.status[v] })),
    onChange: (v) => {
      st.status = v;
      st.page = 1;
      void refresh();
    },
  });
  const picker = rangePicker({
    value: st.range,
    onChange: (r) => {
      st.range = r;
      st.page = 1;
      void refresh();
    },
  });
  const list = card({ span: [12], cls: "table-card" }, skeleton("table", 10));
  el.append(
    h(
      "div",
      { class: "bento" },
      card({ span: [12], cls: "toolbar-card" }, h("div", { class: "filters" }, status.el, picker.el, count)).el,
      list.el,
    ),
  );

  function render(res: AdminGameList): void {
    count.textContent = `${int(res.total)} games`;
    list.set(
      table({
        caption: S.games.title,
        columns: gameColumns(false),
        rows: res.games,
        sort: { key: st.sort, order: st.order },
        onSort: (key) => {
          st.order = st.sort === key && st.order === "desc" ? "asc" : "desc";
          st.sort = key;
          st.page = 1;
          void refresh();
        },
        href: (g) => `#/games/${g.id}`,
        empty: emptyState(S.games.empty, "Pick a wider range or another status."),
      }),
      pagination({ total: res.total, limit: PAGE_SIZE, offset: (st.page - 1) * PAGE_SIZE }, (offset) => {
        st.page = Math.floor(offset / PAGE_SIZE) + 1;
        void refresh();
      }),
    );
  }

  async function refresh(): Promise<void> {
    ctx.setQuery({
      status: st.status === "all" ? null : st.status,
      from: st.range.from,
      to: st.range.to,
      sort: st.sort === "started_at" ? null : st.sort,
      order: st.order === "desc" ? null : st.order,
      page: st.page === 1 ? null : st.page,
    });
    ctrl?.abort();
    ctrl = new AbortController();
    const signal = AbortSignal.any ? AbortSignal.any([ctx.signal, ctrl.signal]) : ctx.signal;
    list.el.classList.add("is-loading");
    await load(
      () =>
        ctx.api.games(
          {
            status: st.status,
            from: st.range.from,
            to: st.range.to,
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
    ctrl?.abort();
    replace(el);
  };
};
