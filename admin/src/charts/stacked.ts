// Vertical stacked bars (with an optional line overlay, e.g. rooms created per day) and a 100% horizontal bar
// (who rolled the dice).
import { h, s, setVars } from "../ui/dom.ts";
import { pct } from "../ui/format.ts";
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
import { band, clean, linear, nearestIndex, niceTicks } from "./scale.ts";

export interface StackedOptions extends Frame {
  label: string;
  categories: string[];
  tipLabels?: string[];
  series: Series[];
  line?: Series;
  highlight?: number;
}

export function stackedBars(o: StackedOptions): ChartOut {
  const fmt = o.format ?? plain;
  const n = o.categories.length;
  const svg = root(o, o.label, "stacked-chart");
  const totals = Array.from({ length: n }, (_, i) => o.series.reduce((a, se) => a + clean(se.values[i]), 0));
  const lineVals = o.line?.values.map(clean) ?? [];
  const empty = totals.every((t) => t === 0) && lineVals.every((v) => v === 0);
  const { max, ticks } = niceTicks(Math.max(0, ...totals, ...lineVals));
  const y0 = o.height - M.bottom;
  const y = linear(max, y0, M.top);
  const b = band(n, M.left, o.width - M.right, 0.6);
  const centre = (i: number): number => b.x(i) + b.bw / 2;
  svg.append(yGrid(o.width, ticks, y));

  const bars = s("g", { class: "bars" });
  for (let i = 0; i < n; i++) {
    let acc = 0;
    const top = o.series.reduce((last, se, j) => (clean(se.values[i]) > 0 ? j : last), -1);
    const col = s("g", { class: `stack${o.highlight === i ? " hl" : o.highlight !== undefined ? " dim" : ""}` });
    o.series.forEach((se, j) => {
      const v = clean(se.values[i]);
      if (v <= 0) return;
      const yTop = y(acc + v);
      const hgt = y(acc) - yTop;
      const d = j === top ? topRoundedBar(b.x(i), yTop, b.bw, hgt) : topRoundedBar(b.x(i), yTop, b.bw, hgt, 0);
      col.append(s("path", { class: `seg c-${se.color}`, d }));
      acc += v;
    });
    stagger(col, i);
    bars.append(col);
  }
  svg.append(bars);
  if (o.line && n > 0) {
    const d = lineVals.map((v, i) => `${i ? "L" : "M"}${centre(i).toFixed(2)} ${y(v).toFixed(2)}`).join("");
    svg.append(s("path", { class: `line c-${o.line.color}`, d, pathLength: 1 }));
    lineVals.forEach((v, i) =>
      svg.append(s("circle", { class: `point c-${o.line?.color ?? "gold"}`, cx: centre(i), cy: y(v), r: 2.5 })),
    );
  }
  svg.append(xLabels(o.categories, centre, o.height, 8, o.highlight ?? -1));
  if (empty) svg.append(emptyOverlay(o.width, y0));

  const all = o.line ? [...o.series, o.line] : o.series;
  const positions = Array.from({ length: n }, (_, i) => centre(i));
  return {
    svg,
    empty,
    count: empty ? 0 : n,
    nearest: (x) => nearestIndex(positions, x),
    anchor: (i) => ({ x: centre(i), y: y(Math.max(totals[i] ?? 0, lineVals[i] ?? 0)) }),
    tip: (i) => ({
      title: o.tipLabels?.[i] ?? o.categories[i] ?? "",
      rows: all.map((se) => ({ color: se.color, label: se.label, value: fmt(clean(se.values[i])) })),
    }),
    table: {
      columns: ["", ...all.map((se) => se.label)],
      rows: o.categories.map((c, i) => [o.tipLabels?.[i] ?? c, ...all.map((se) => fmt(clean(se.values[i])))]),
    },
  };
}

export interface Part {
  key: string;
  label: string;
  color: ColorKey;
  value: number;
}

/** A 100% horizontal bar with a legend row underneath. Rendered as HTML (flex), not SVG, for crisp labels. */
export function hbar100(label: string, parts: Part[]): { el: HTMLElement; empty: boolean; table: ChartOut["table"] } {
  const total = parts.reduce((a, p) => a + clean(p.value), 0);
  const empty = total === 0;
  const bar = h("div", { class: "hbar", role: "img", "aria-label": label });
  if (!empty) {
    for (const p of parts) {
      const v = clean(p.value);
      if (v <= 0) continue;
      const seg = h("span", { class: `hbar-seg c-${p.color}`, title: `${p.label}: ${plain(v)} (${pct(v / total)})` });
      setVars(seg, { "flex-grow": v });
      bar.append(seg);
    }
  }
  const legend = h(
    "ul",
    { class: "hbar-legend" },
    parts.map((p) =>
      h(
        "li",
        null,
        h("span", { class: `dot c-${p.color}`, "aria-hidden": "true" }),
        h("span", { class: "lbl" }, p.label),
        h("span", { class: "num" }, empty ? "—" : pct(clean(p.value) / total)),
      ),
    ),
  );
  return {
    el: h("div", { class: `hbar-wrap${empty ? " is-empty" : ""}` }, bar, legend),
    empty,
    table: {
      columns: ["", "Count", "Share"],
      rows: parts.map((p) => [p.label, plain(clean(p.value)), empty ? "—" : pct(clean(p.value) / total)]),
    },
  };
}
