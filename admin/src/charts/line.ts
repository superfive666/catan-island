// Multi-series lines with optional gradient areas, drawn in along the path (pathLength=1 + dashoffset). Also the
// stacked-area variant (actors per day). A guide line and dots mark the active x for tooltips.
import { s } from "../ui/dom.ts";
import { yGrid, xLabels } from "./axis.ts";
import { type ChartOut, type Frame, type Series, M, areaGradient, emptyOverlay, plain, root } from "./core.ts";
import { clean, linear, nearestIndex, niceTicks, points } from "./scale.ts";

export interface LineSeries extends Series {
  area?: boolean;
  dashed?: boolean;
}

export interface LineOptions extends Frame {
  label: string;
  labels: string[];
  /** Long labels for tooltips (e.g. full timestamps); defaults to `labels`. */
  tipLabels?: string[];
  series: LineSeries[];
  /** Stack the series (cumulative areas). */
  stacked?: boolean;
  highlight?: number;
}

function pathOf(xs: number[], ys: number[]): string {
  return xs.map((x, i) => `${i ? "L" : "M"}${x.toFixed(2)} ${(ys[i] ?? 0).toFixed(2)}`).join("");
}

/** Cumulative tops for a stacked chart: tops[j][i] = sum of series 0..j at i. */
function stackTops(series: Series[], n: number): number[][] {
  const acc = new Array<number>(n).fill(0);
  return series.map((se) =>
    acc.map((_, i) => {
      acc[i] = (acc[i] ?? 0) + clean(se.values[i]);
      return acc[i] ?? 0;
    }),
  );
}

export function lineChart(o: LineOptions): ChartOut {
  const fmt = o.format ?? plain;
  const n = o.labels.length;
  const svg = root(o, o.label, "line-chart");
  const tops = o.stacked ? stackTops(o.series, n) : o.series.map((se) => se.values.map(clean));
  const all = tops.flat();
  const empty = n === 0 || all.every((v) => v === 0);
  const { max, ticks } = niceTicks(Math.max(0, ...all));
  const y0 = o.height - M.bottom;
  const y = linear(max, y0, M.top);
  const pad = n === 1 ? 0 : 8;
  const xAt = points(n, M.left + pad, o.width - M.right - pad);
  const xs = Array.from({ length: n }, (_, i) => xAt(i));
  const defs = s("defs");
  svg.append(defs, yGrid(o.width, ticks, y));

  const layer = s("g", { class: "lines" });
  o.series.forEach((se, j) => {
    const ys = (tops[j] ?? []).map((v) => y(v));
    if (n === 0) return;
    if (se.area || o.stacked) {
      const lower = o.stacked && j > 0 ? (tops[j - 1] ?? []).map((v) => y(v)) : xs.map(() => y0);
      const grad = areaGradient(se.color);
      defs.append(grad.def);
      const back = xs.map((_, i) => xs[n - 1 - i] ?? 0);
      const backY = lower.slice().reverse();
      const d = `${pathOf(xs, ys)}${back.map((x, i) => `L${x.toFixed(2)} ${(backY[i] ?? y0).toFixed(2)}`).join("")}Z`;
      layer.append(s("path", { class: `area c-${se.color}${o.stacked ? " solid" : ""}`, d, fill: grad.url }));
    }
    if (n === 1) {
      layer.append(s("circle", { class: `point c-${se.color}`, cx: xs[0] ?? 0, cy: ys[0] ?? y0, r: 3.5 }));
    } else {
      layer.append(
        s("path", {
          class: `line c-${se.color}${se.dashed ? " dashed" : ""}`,
          d: pathOf(xs, ys),
          pathLength: se.dashed ? null : 1,
        }),
      );
    }
  });
  svg.append(layer);

  const guide = s("g", { class: "guide" }, s("line", { y1: M.top, y2: y0, x1: 0, x2: 0 }));
  svg.append(guide);
  svg.append(xLabels(o.labels, xAt, o.height, 8, o.highlight ?? -1));
  if (empty) svg.append(emptyOverlay(o.width, y0));

  return {
    svg,
    empty,
    count: empty ? 0 : n,
    nearest: (x) => nearestIndex(xs, x),
    anchor: (i) => ({ x: xs[i] ?? 0, y: y(Math.max(0, ...tops.map((t) => t[i] ?? 0))) }),
    tip: (i) => ({
      title: o.tipLabels?.[i] ?? o.labels[i] ?? "",
      rows: o.series.map((se) => ({ color: se.color, label: se.label, value: fmt(clean(se.values[i])) })),
    }),
    table: {
      columns: ["", ...o.series.map((se) => se.label)],
      rows: o.labels.map((l, i) => [o.tipLabels?.[i] ?? l, ...o.series.map((se) => fmt(clean(se.values[i])))]),
    },
  };
}
