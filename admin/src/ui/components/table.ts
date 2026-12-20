// Data table (docs/ADMIN-DESIGN.md §11.5): sticky caps header, 44 px rows, gold inset on hover, sortable headers,
// whole-row navigation (the row is focusable, Enter opens; the first cell also holds a real link), pagination footer.
import { type Child, h } from "../dom.ts";
import { int } from "../format.ts";
import { button } from "./basics.ts";

export interface Column<T> {
  key: string;
  label: string;
  num?: boolean;
  /** Server sort key; present = sortable header. */
  sort?: string;
  cls?: string;
  cell: (row: T) => Child;
}

export interface TableOptions<T> {
  caption: string;
  columns: Column<T>[];
  rows: T[];
  sort?: { key: string; order: "asc" | "desc" };
  onSort?: (key: string) => void;
  href?: (row: T) => string | null;
  empty?: Child;
}

function header<T>(o: TableOptions<T>, c: Column<T>): HTMLTableCellElement {
  const active = o.sort && c.sort && o.sort.key === c.sort;
  const ariaSort = active ? (o.sort?.order === "asc" ? "ascending" : "descending") : c.sort ? "none" : null;
  const th = h("th", {
    scope: "col",
    class: `${c.num ? "num" : ""} ${c.cls ?? ""}`.trim() || null,
    "aria-sort": ariaSort,
  });
  if (c.sort && o.onSort) {
    const key = c.sort;
    th.append(
      h(
        "button",
        { type: "button", class: `sort-btn${active ? " active" : ""}`, onclick: () => o.onSort?.(key) },
        c.label,
        h("span", { class: "sort-arrow", "aria-hidden": "true" }, active ? (o.sort?.order === "asc" ? "↑" : "↓") : "↕"),
      ),
    );
  } else th.append(c.label);
  return th;
}

/** Builds the table; navigation rows go to `href(row)` on click or Enter. */
export function table<T>(o: TableOptions<T>): HTMLElement {
  const tbody = h("tbody");
  if (o.rows.length === 0) {
    tbody.append(h("tr", { class: "empty-row" }, h("td", { colspan: o.columns.length }, o.empty ?? null)));
  }
  for (const row of o.rows) {
    const href = o.href?.(row) ?? null;
    const tr = h(
      "tr",
      href ? { class: "nav-row", tabindex: 0, "data-href": href } : null,
      o.columns.map((c) => h("td", { class: `${c.num ? "num" : ""} ${c.cls ?? ""}`.trim() || null }, c.cell(row))),
    );
    if (href) {
      tr.addEventListener("click", (ev) => {
        if ((ev.target as Element).closest("a, button, input, select")) return;
        location.hash = href;
      });
      tr.addEventListener("keydown", (ev) => {
        if (ev.key === "Enter" && ev.target === tr) location.hash = href;
      });
    }
    tbody.append(tr);
  }
  return h(
    "div",
    { class: "table-wrap" },
    h(
      "table",
      { class: "data-table" },
      h("caption", { class: "sr-only" }, o.caption),
      h(
        "thead",
        null,
        h(
          "tr",
          null,
          o.columns.map((c) => header(o, c)),
        ),
      ),
      tbody,
    ),
  );
}

export interface PageInfo {
  total: number;
  limit: number;
  offset: number;
}

/** "1–25 of 340" with prev/next. */
export function pagination(p: PageInfo, onPage: (offset: number) => void): HTMLElement {
  const first = p.total === 0 ? 0 : p.offset + 1;
  const last = Math.min(p.total, p.offset + p.limit);
  const prev = button({
    label: "Previous page",
    icon: "chevronLeft",
    iconOnly: true,
    size: "sm",
    onClick: () => onPage(Math.max(0, p.offset - p.limit)),
  });
  const next = button({
    label: "Next page",
    icon: "chevronRight",
    iconOnly: true,
    size: "sm",
    onClick: () => onPage(p.offset + p.limit),
  });
  prev.disabled = p.offset <= 0;
  next.disabled = p.offset + p.limit >= p.total;
  prev.classList.add("pg-prev");
  next.classList.add("pg-next");
  return h(
    "div",
    { class: "pagination" },
    h("span", { class: "pg-range num" }, `${int(first)}–${int(last)} of ${int(p.total)}`),
    h("div", { class: "pg-btns" }, prev, next),
  );
}

/** Inline win-rate bar (60 px) + percentage. */
export function rateBar(rate: number, label: string): HTMLElement {
  const r = Number.isFinite(rate) ? Math.max(0, Math.min(1, rate)) : 0;
  const fill = h("span", { class: "rate-fill" });
  fill.style.setProperty("width", `${(r * 100).toFixed(1)}%`);
  return h(
    "span",
    { class: "rate" },
    h("span", { class: "rate-track", "aria-hidden": "true" }, fill),
    h("span", { class: "num" }, label),
  );
}
