// Axes per ADMIN-UI-RESEARCH §7: no axis lines, dashed horizontal grid only, 11 px mist tabular tick labels.
import { s } from "../ui/dom.ts";
import { compact } from "../ui/format.ts";
import { M } from "./core.ts";
import { thinLabels } from "./scale.ts";

/** Horizontal grid lines with y tick labels on the left. */
export function yGrid(
  width: number,
  ticks: number[],
  y: (v: number) => number,
  format: (v: number) => string = compact,
): SVGGElement {
  const g = s("g", { class: "axis axis-y" });
  for (const t of ticks) {
    const yy = y(t);
    g.append(
      s("line", { class: t === 0 ? "baseline" : "grid", x1: M.left, x2: width - M.right, y1: yy, y2: yy }),
      s("text", { x: M.left - 8, y: yy, "text-anchor": "end", "dominant-baseline": "middle" }, format(t)),
    );
  }
  return g;
}

/** Category or day labels under the plot, thinned to at most `max`; `highlight` marks one (e.g. today). */
export function xLabels(
  labels: string[],
  x: (i: number) => number,
  height: number,
  max = 8,
  highlight = -1,
): SVGGElement {
  const g = s("g", { class: "axis axis-x" });
  for (const i of thinLabels(labels.length, max)) {
    g.append(
      s(
        "text",
        { x: x(i), y: height - 8, "text-anchor": "middle", class: i === highlight ? "hl" : null },
        labels[i] ?? "",
      ),
    );
  }
  return g;
}
