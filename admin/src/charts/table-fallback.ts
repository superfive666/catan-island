// The accessible "Table" view of any chart: same data, plain table.
import { h } from "../ui/dom.ts";
import type { TableData } from "./core.ts";

export function tableFallback(caption: string, data: TableData): HTMLElement {
  return h(
    "div",
    { class: "chart-table" },
    h(
      "table",
      { class: "mini-table" },
      h("caption", { class: "sr-only" }, caption),
      h(
        "thead",
        null,
        h(
          "tr",
          null,
          data.columns.map((c, i) => h("th", { scope: "col", class: i ? "num" : null }, c)),
        ),
      ),
      h(
        "tbody",
        null,
        data.rows.map((r) =>
          h(
            "tr",
            null,
            r.map((cell, i) => (i ? h("td", { class: "num" }, String(cell)) : h("th", { scope: "row" }, String(cell)))),
          ),
        ),
      ),
    ),
  );
}
