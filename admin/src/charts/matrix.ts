// Heat matrix (bank trades: rows give, columns get). Cell strength = fill-opacity scaled to the max cell.
import { s } from "../ui/dom.ts";
import { type ChartOut, type ColorKey, type Frame, emptyOverlay, plain, root } from "./core.ts";
import { clean } from "./scale.ts";

export interface MatrixOptions extends Frame {
  label: string;
  rows: string[];
  cols: string[];
  /** Colour key per row/column label for the axis dots. */
  axisColors?: ColorKey[];
  values: number[][];
  color?: ColorKey;
  rowTitle?: string;
  colTitle?: string;
}

const LEFT = 64;
const TOP = 30;

export function matrix(o: MatrixOptions): ChartOut {
  const fmt = o.format ?? plain;
  const svg = root(o, o.label, "matrix");
  const nr = o.rows.length;
  const nc = o.cols.length;
  const cellW = (o.width - LEFT - 8) / Math.max(1, nc);
  const cellH = (o.height - TOP - 8) / Math.max(1, nr);
  const vals = o.rows.map((_, r) => o.cols.map((__, c) => clean(o.values[r]?.[c])));
  const max = Math.max(0, ...vals.flat());
  const empty = max === 0;
  const color = o.color ?? "gold";
  const anchors: Array<{ x: number; y: number }> = [];

  o.cols.forEach((c, j) => {
    const g = s("g", { class: "matrix-label" });
    if (o.axisColors?.[j])
      g.append(
        s("circle", {
          class: `dot c-${o.axisColors[j]}`,
          // Sits just left of the centred label: ~3.4 px per half-character at the 12 px label size.
          cx: LEFT + cellW * j + cellW / 2 - c.length * 3.4 - 6,
          cy: TOP - 13,
          r: 3,
        }),
      );
    g.append(
      s(
        "text",
        { x: LEFT + cellW * j + cellW / 2 + 2, y: TOP - 12, "text-anchor": "middle", "dominant-baseline": "middle" },
        c,
      ),
    );
    svg.append(g);
  });
  o.rows.forEach((rLabel, i) => {
    const g = s("g", { class: "matrix-label" });
    if (o.axisColors?.[i])
      g.append(s("circle", { class: `dot c-${o.axisColors[i]}`, cx: 8, cy: TOP + cellH * i + cellH / 2, r: 3 }));
    g.append(s("text", { x: 16, y: TOP + cellH * i + cellH / 2, "dominant-baseline": "middle" }, rLabel));
    svg.append(g);
    o.cols.forEach((_, j) => {
      const v = vals[i]?.[j] ?? 0;
      const strength = empty ? 0 : v / max;
      const x = LEFT + cellW * j + 2;
      const y = TOP + cellH * i + 2;
      const cell = s(
        "g",
        { class: "cell", "data-i": i * nc + j },
        s("rect", {
          class: `cell-bg ${empty || v === 0 ? "cell-zero" : `c-${color}`}`,
          x,
          y,
          width: Math.max(0, cellW - 4),
          height: Math.max(0, cellH - 4),
          rx: 6,
          "fill-opacity": empty || v === 0 ? 1 : (0.1 + 0.85 * strength).toFixed(3),
        }),
        s(
          "text",
          {
            x: x + (cellW - 4) / 2,
            y: y + (cellH - 4) / 2,
            "text-anchor": "middle",
            "dominant-baseline": "middle",
            class: strength > 0.55 ? "on-strong" : "",
          },
          i === j && v === 0 ? "·" : fmt(v),
        ),
      );
      anchors.push({ x: x + cellW / 2, y });
      svg.append(cell);
    });
  });
  if (empty) svg.append(emptyOverlay(o.width, o.height));

  return {
    svg,
    empty,
    count: empty ? 0 : nr * nc,
    nearest: () => 0,
    anchor: (k) => anchors[k] ?? { x: 0, y: 0 },
    tip: (k) => {
      const r = Math.floor(k / Math.max(1, nc));
      const c = k % Math.max(1, nc);
      return {
        title: `${o.rowTitle ?? ""} ${o.rows[r] ?? ""} → ${o.colTitle ?? ""} ${o.cols[c] ?? ""}`.trim(),
        rows: [{ color, label: "Trades", value: fmt(vals[r]?.[c] ?? 0) }],
      };
    },
    table: {
      columns: [`${o.rowTitle ?? ""} \\ ${o.colTitle ?? ""}`, ...o.cols],
      rows: o.rows.map((rl, i) => [rl, ...o.cols.map((_, j) => fmt(vals[i]?.[j] ?? 0))]),
    },
  };
}
