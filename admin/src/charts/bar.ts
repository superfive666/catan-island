// Vertical bars: single series (histograms), grouped series, and an optional dotted "expected" overlay with hollow
// markers (dice). Bars grow from the baseline with a 30 ms stagger; one category may be highlighted.
import { s } from "../ui/dom.ts";
import { yGrid, xLabels } from "./axis.ts";
import {
  type ChartOut,
  type ColorKey,
  type Frame,
  type Series,
  M,
  emptyOverlay,
  plain,
  root,
  stagger,
  topRoundedBar,
} from "./core.ts";
import { band, clean, nearestIndex, niceTicks, linear } from "./scale.ts";

export interface BarOptions extends Frame {
  label: string;
  categories: string[];
  series: Series[];
  expected?: number[];
  /** Category drawn at full opacity with a glow; the others at 70%. -1 = none. */
  highlight?: number;
  /** Category axis title shown in tooltips (e.g. "Sum"). */
  categoryTitle?: string;
  /** Single-series charts: colour each category (resources). */
  colorsByCategory?: ColorKey[];
  /** Category that gets the soft gold glow (the 7 in dice). */
  glow?: number;
}

const GROUP_GAP = 4;

export function barChart(o: BarOptions): ChartOut {
  const fmt = o.format ?? plain;
  const n = o.categories.length;
  const svg = root(o, o.label, "bar-chart");
  const values = o.series.flatMap((se) => se.values.map(clean));
  const maxV = Math.max(0, ...values, ...(o.expected ?? []).map(clean));
  const empty = values.every((v) => v === 0);
  const { max, ticks } = niceTicks(maxV);
  const y0 = o.height - M.bottom;
  const y = linear(max, y0, M.top);
  const b = band(n, M.left, o.width - M.right, 0.6);
  const centre = (i: number): number => b.x(i) + b.bw / 2;
  const hl = o.highlight ?? -1;

  svg.append(yGrid(o.width, ticks, y));
  const bars = s("g", { class: "bars" });
  const k = Math.max(1, o.series.length);
  const sw = (b.bw - GROUP_GAP * (k - 1)) / k;
  for (let i = 0; i < n; i++) {
    o.series.forEach((se, j) => {
      const v = clean(se.values[i]);
      const h = Math.max(0, y0 - y(v));
      const x = b.x(i) + j * (sw + GROUP_GAP);
      const color = (o.series.length === 1 ? o.colorsByCategory?.[i] : undefined) ?? se.color;
      const bar = s("path", {
        class: `bar c-${color}${hl >= 0 ? (i === hl ? " hl" : " dim") : ""}${o.glow === i ? " glow" : ""}`,
        "data-i": i,
        d: topRoundedBar(x, y0 - h, sw, h),
        "data-h": h.toFixed(2),
        "data-v": v,
      });
      stagger(bar, i);
      bars.append(bar);
    });
  }
  svg.append(bars);

  if (o.expected && !empty) {
    const pts = o.expected.map((v, i) => `${centre(i).toFixed(2)},${y(clean(v)).toFixed(2)}`);
    const g = s("g", { class: "expected" }, s("polyline", { points: pts.join(" "), class: "expected-line" }));
    o.expected.forEach((v, i) => g.append(s("circle", { class: "marker", cx: centre(i), cy: y(clean(v)), r: 3 })));
    svg.append(g);
  }
  svg.append(xLabels(o.categories, centre, o.height, n > 12 ? 8 : n));
  if (empty) svg.append(emptyOverlay(o.width, o.height - M.bottom));

  const positions = Array.from({ length: n }, (_, i) => centre(i));
  return {
    svg,
    empty,
    count: empty ? 0 : n,
    nearest: (x) => nearestIndex(positions, x),
    anchor: (i) => ({ x: centre(i), y: y(Math.max(...o.series.map((se) => clean(se.values[i])))) }),
    tip: (i) => ({
      title: `${o.categoryTitle ? `${o.categoryTitle} ` : ""}${o.categories[i] ?? ""}`,
      rows: [
        ...o.series.map((se) => ({ color: se.color, label: se.label, value: fmt(clean(se.values[i])) })),
        ...(o.expected ? [{ color: "foam" as const, label: "Expected", value: clean(o.expected[i]).toFixed(1) }] : []),
      ],
    }),
    table: {
      columns: [o.categoryTitle ?? "", ...o.series.map((se) => se.label), ...(o.expected ? ["Expected"] : [])],
      rows: o.categories.map((c, i) => [
        c,
        ...o.series.map((se) => fmt(clean(se.values[i]))),
        ...(o.expected ? [clean(o.expected[i]).toFixed(1)] : []),
      ]),
    },
  };
}
