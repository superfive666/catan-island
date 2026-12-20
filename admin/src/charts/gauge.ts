// Semicircle gauge for χ² against its critical values: the track, the value arc in the verdict colour, and tick
// marks at the .05 and .01 critical values.
import { s } from "../ui/dom.ts";
import { fixed } from "../ui/format.ts";
import { type ColorKey } from "./core.ts";
import { clean } from "./scale.ts";

export interface GaugeOptions {
  label: string;
  value: number;
  marks: Array<{ at: number; label: string }>;
  color: ColorKey;
  width?: number;
}

/** Point on the upper semicircle for fraction t ∈ [0,1] (left → right). */
function at(cx: number, cy: number, r: number, t: number): [number, number] {
  const a = Math.PI * (1 - Math.min(1, Math.max(0, t)));
  return [cx + r * Math.cos(a), cy - r * Math.sin(a)];
}

function arc(cx: number, cy: number, r: number, t0: number, t1: number): string {
  const [x0, y0] = at(cx, cy, r, t0);
  const [x1, y1] = at(cx, cy, r, t1);
  return `M${x0.toFixed(2)} ${y0.toFixed(2)}A${r} ${r} 0 0 1 ${x1.toFixed(2)} ${y1.toFixed(2)}`;
}

export function gauge(o: GaugeOptions): SVGSVGElement {
  const w = o.width ?? 180;
  const hgt = w * 0.62;
  const cx = w / 2;
  const cy = w / 2;
  const r = w / 2 - 14;
  const v = clean(o.value);
  const maxMark = Math.max(1, ...o.marks.map((m) => clean(m.at)));
  const max = Math.max(maxMark * 1.35, v * 1.1);
  const t = v / max;
  const svg = s("svg", {
    class: "gauge",
    viewBox: `0 0 ${w} ${hgt}`,
    width: "100%",
    height: hgt,
    role: "img",
    "aria-label": o.label,
  });
  svg.append(
    s("path", { class: "gauge-track", d: arc(cx, cy, r, 0, 1) }),
    s("path", { class: `gauge-value c-${o.color}`, d: arc(cx, cy, r, 0, Math.max(0.001, t)), pathLength: 1 }),
  );
  o.marks.forEach((m, i) => {
    const tm = clean(m.at) / max;
    const [x0, y0] = at(cx, cy, r - 9, tm);
    const [x1, y1] = at(cx, cy, r + 9, tm);
    const [lx, ly] = at(cx, cy, r + 4, tm);
    svg.append(
      s("line", { class: `gauge-mark m${i}`, x1: x0, y1: y0, x2: x1, y2: y1 }),
      s("text", { class: "gauge-mark-label", x: lx, y: ly - 10, "text-anchor": "middle" }, m.label),
    );
  });
  svg.append(s("text", { class: "gauge-value-text", x: cx, y: cy - 8, "text-anchor": "middle" }, fixed(v, 1)));
  return svg;
}
