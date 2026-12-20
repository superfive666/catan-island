// Donut (≤ 6 segments): 14 px ring, 2 px gaps, centre value + caption, segments sweep in on first render.
import { s } from "../ui/dom.ts";
import { pct } from "../ui/format.ts";
import { type ChartOut, type ColorKey, type Frame, emptyOverlay, plain, root, stagger } from "./core.ts";
import { clean } from "./scale.ts";

export interface DonutSegment {
  key: string;
  label: string;
  color: ColorKey;
  value: number;
}

export interface DonutOptions extends Frame {
  label: string;
  segments: DonutSegment[];
  centerValue?: string;
  centerCaption?: string;
  thickness?: number;
}

const TAU = Math.PI * 2;

function polar(cx: number, cy: number, r: number, a: number): [number, number] {
  return [cx + r * Math.sin(a), cy - r * Math.cos(a)];
}

/** Arc path along the ring's centre line from angle a0 to a1 (radians, clockwise from 12 o'clock). */
export function arcPath(cx: number, cy: number, r: number, a0: number, a1: number): string {
  const [x0, y0] = polar(cx, cy, r, a0);
  const [x1, y1] = polar(cx, cy, r, a1);
  const large = a1 - a0 > Math.PI ? 1 : 0;
  return `M${x0.toFixed(3)} ${y0.toFixed(3)}A${r} ${r} 0 ${large} 1 ${x1.toFixed(3)} ${y1.toFixed(3)}`;
}

export function donut(o: DonutOptions): ChartOut {
  const fmt = o.format ?? plain;
  const svg = root(o, o.label, "donut");
  const th = o.thickness ?? 14;
  const cx = o.width / 2;
  const cy = o.height / 2;
  const r = Math.max(10, Math.min(o.width, o.height) / 2 - th / 2 - 4);
  const vals = o.segments.map((sg) => clean(sg.value));
  const total = vals.reduce((a, v) => a + v, 0);
  const empty = total === 0;
  svg.append(s("circle", { class: "donut-track", cx, cy, r, "stroke-width": th }));

  const live = o.segments.map((sg, i) => ({ sg, v: vals[i] ?? 0, i })).filter((x) => x.v > 0);
  const anchors: Array<{ x: number; y: number }> = o.segments.map(() => ({ x: cx, y: cy }));
  if (!empty) {
    const gap = live.length > 1 ? 2 / r : 0;
    let a = 0;
    live.forEach(({ sg, v, i }, k) => {
      const span = (v / total) * TAU;
      const a0 = a;
      const a1 = a + span;
      a = a1;
      const deg0 = (a0 * 360) / TAU;
      const deg1 = (a1 * 360) / TAU;
      const attrs = {
        class: `arc c-${sg.color}`,
        "stroke-width": th,
        "data-i": i,
        "data-a0": deg0.toFixed(4),
        "data-a1": deg1.toFixed(4),
      };
      const el =
        live.length === 1
          ? s("circle", { ...attrs, cx, cy, r, pathLength: 1, transform: `rotate(-90 ${cx} ${cy})` })
          : s("path", {
              ...attrs,
              d: arcPath(cx, cy, r, a0 + gap / 2, Math.max(a0 + gap / 2, a1 - gap / 2)),
              pathLength: 1,
            });
      stagger(el, k, 90);
      svg.append(el);
      const [ax, ay] = polar(cx, cy, r, (a0 + a1) / 2);
      anchors[i] = { x: ax, y: ay };
    });
  }
  const centre = s("g", { class: "donut-centre" });
  if (o.centerValue !== undefined) {
    centre.append(
      s(
        "text",
        {
          x: cx,
          y: cy - (o.centerCaption ? 6 : 0),
          class: "donut-value",
          "text-anchor": "middle",
          "dominant-baseline": "middle",
        },
        o.centerValue,
      ),
    );
  }
  if (o.centerCaption) {
    centre.append(
      s(
        "text",
        { x: cx, y: cy + 16, class: "donut-caption", "text-anchor": "middle", "dominant-baseline": "middle" },
        o.centerCaption,
      ),
    );
  }
  if (!empty) svg.append(centre);
  else svg.append(emptyOverlay(o.width, o.height));

  const order = live.map((x) => x.i);
  return {
    svg,
    empty,
    count: empty ? 0 : o.segments.length,
    nearest: (x) => (order.length ? (x < cx ? (order[order.length - 1] ?? 0) : (order[0] ?? 0)) : 0),
    anchor: (i) => anchors[i] ?? { x: cx, y: cy },
    tip: (i) => {
      const sg = o.segments[i];
      return {
        title: sg?.label ?? "",
        rows: sg
          ? [{ color: sg.color, label: pct(total ? clean(sg.value) / total : 0), value: fmt(clean(sg.value)) }]
          : [],
      };
    },
    table: {
      columns: ["", "Count", "Share"],
      rows: o.segments.map((sg) => [sg.label, fmt(clean(sg.value)), total ? pct(clean(sg.value) / total) : "—"]),
    },
  };
}
