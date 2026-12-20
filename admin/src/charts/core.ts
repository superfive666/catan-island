// Shared chart types and SVG building blocks. Colours are token keys mapped to CSS classes (`c-gold` → var(--gold)),
// so every colour stays in tokens.css and nothing needs an inline style attribute.
import { s, setVars } from "../ui/dom.ts";
import { S } from "../ui/strings.ts";

export type ColorKey =
  | "gold"
  | "lagoon"
  | "violet"
  | "ok"
  | "warn"
  | "info"
  | "danger"
  | "foam"
  | "sea"
  | "mist"
  | "parchment"
  | "brick"
  | "lumber"
  | "wool"
  | "grain"
  | "ore"
  | "seat0"
  | "seat1"
  | "seat2"
  | "seat3";

/** Categorical order for unordered series (§11.1). */
export const CATEGORICAL: ColorKey[] = ["gold", "lagoon", "violet", "ok", "warn", "info"];
export const ACTOR_COLORS = { human: "gold", bot: "lagoon", timeout: "warn", fallback: "danger" } as const;
export const RESOURCE_COLORS = { brick: "brick", lumber: "lumber", wool: "wool", grain: "grain", ore: "ore" } as const;

export interface Series {
  key: string;
  label: string;
  color: ColorKey;
  values: number[];
}

export interface TipRow {
  color: ColorKey;
  label: string;
  value: string;
}

export interface Tip {
  title: string;
  rows: TipRow[];
}

export interface TableData {
  columns: string[];
  rows: Array<Array<string | number>>;
}

/** What every renderer returns: the SVG plus what the chart card needs for tooltips, keys and the table view. */
export interface ChartOut {
  svg: SVGSVGElement;
  /** Number of hoverable positions (0 = no interaction). */
  count: number;
  tip(i: number): Tip;
  /** Anchor of position i in SVG user units. */
  anchor(i: number): { x: number; y: number };
  /** Position closest to an x in SVG user units. */
  nearest(x: number): number;
  empty: boolean;
  table: TableData;
}

export interface Frame {
  width: number;
  height: number;
  animate?: boolean;
  format?: (v: number) => string;
}

export const M = { top: 12, right: 12, bottom: 26, left: 40 };

let uid = 0;
/** Unique ids for gradients within the document. */
export function nextId(prefix: string): string {
  uid += 1;
  return `${prefix}-${uid}`;
}

/** The root `<svg>`: responsive width, fixed viewBox, image role with a one-sentence label. */
export function root(f: Frame, label: string, cls = ""): SVGSVGElement {
  const w = Math.max(80, Math.round(f.width));
  const h = Math.max(60, Math.round(f.height));
  return s("svg", {
    class: `chart ${f.animate ? "animate" : ""} ${cls}`.trim(),
    viewBox: `0 0 ${w} ${h}`,
    width: "100%",
    height: h,
    preserveAspectRatio: "xMidYMid meet",
    role: "img",
    "aria-label": label,
  });
}

/** Sets the per-mark animation delay (stagger) through the CSSOM. */
export function stagger(el: Element, i: number, stepMs = 30): void {
  setVars(el, { "--delay": `${Math.min(i, 20) * stepMs}ms` });
}

/** A vertical area gradient (28% → 0%) in a series colour. */
export function areaGradient(color: ColorKey): { def: SVGLinearGradientElement; url: string } {
  const id = nextId("area");
  const def = s(
    "linearGradient",
    { id, x1: 0, y1: 0, x2: 0, y2: 1, class: `c-${color}` },
    s("stop", { offset: "0%", class: "stop-top" }),
    s("stop", { offset: "100%", class: "stop-bottom" }),
  );
  return { def, url: `url(#${id})` };
}

/** Rect path with only the top corners rounded (bars). Zero-height bars collapse to a flat line. */
export function topRoundedBar(x: number, y: number, w: number, h: number, r = 4): string {
  const hh = Math.max(0, h);
  const rr = Math.max(0, Math.min(r, w / 2, hh));
  const f = (n: number): string => n.toFixed(2);
  return [
    `M${f(x)} ${f(y + hh)}`,
    `V${f(y + rr)}`,
    `Q${f(x)} ${f(y)} ${f(x + rr)} ${f(y)}`,
    `H${f(x + w - rr)}`,
    `Q${f(x + w)} ${f(y)} ${f(x + w)} ${f(y + rr)}`,
    `V${f(y + hh)}`,
    "Z",
  ].join("");
}

/** The centred "No data in this range" overlay. */
export function emptyOverlay(width: number, height: number): SVGGElement {
  return s(
    "g",
    { class: "chart-empty" },
    s(
      "text",
      { x: width / 2, y: height / 2, "text-anchor": "middle", "dominant-baseline": "middle" },
      S.states.emptyRange,
    ),
  );
}

/** Interaction stub for charts without hover positions. */
export function noInteraction(): Pick<ChartOut, "count" | "tip" | "anchor" | "nearest"> {
  return { count: 0, tip: () => ({ title: "", rows: [] }), anchor: () => ({ x: 0, y: 0 }), nearest: () => 0 };
}

/** Plain number formatter used when a chart is given none. */
export const plain = (v: number): string => (Number.isInteger(v) ? v.toLocaleString("en-US") : v.toFixed(2));
