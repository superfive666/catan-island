// Axis-free sparkline: a 2 px line with a 20% area gradient (stat tiles, the "Online now" hero).
import { s } from "../ui/dom.ts";
import { type ColorKey, areaGradient, nextId } from "./core.ts";
import { clean, linear, points } from "./scale.ts";

export function sparkline(
  values: number[],
  width: number,
  height: number,
  color: ColorKey = "lagoon",
  label = "",
): SVGSVGElement {
  const w = Math.max(40, Math.round(width));
  const hgt = Math.max(16, Math.round(height));
  const svg = s("svg", {
    class: "sparkline",
    viewBox: `0 0 ${w} ${hgt}`,
    width: "100%",
    height: hgt,
    preserveAspectRatio: "none",
    role: "img",
    "aria-label": label || "Trend",
    "data-id": nextId("spark"),
  });
  const vals = values.map(clean);
  if (vals.length === 0) {
    svg.append(s("line", { class: "spark-base", x1: 0, x2: w, y1: hgt - 1, y2: hgt - 1 }));
    return svg;
  }
  const max = Math.max(0, ...vals);
  const y = linear(max, hgt - 2, 3);
  const x = points(vals.length, 1, w - 1);
  const xs = vals.map((_, i) => x(i));
  const line = vals.map((v, i) => `${i ? "L" : "M"}${(xs[i] ?? 0).toFixed(2)} ${y(v).toFixed(2)}`).join("");
  const grad = areaGradient(color);
  const first = (xs[0] ?? 0).toFixed(2);
  const last = (xs[xs.length - 1] ?? w).toFixed(2);
  svg.append(
    s("defs", null, grad.def),
    s("path", { class: `area c-${color}`, d: `${line}L${last} ${hgt}L${first} ${hgt}Z`, fill: grad.url }),
    s("path", {
      class: `line c-${color}`,
      d: vals.length === 1 ? `M1 ${y(vals[0] ?? 0)}H${w - 1}` : line,
      "vector-effect": "non-scaling-stroke",
    }),
  );
  return svg;
}
