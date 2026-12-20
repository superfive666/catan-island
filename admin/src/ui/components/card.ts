// Glass card, hero card and stat tile (docs/ADMIN-DESIGN.md §11.5). Spans place a card on the 12-column bento.
import { type Child, h, replace } from "../dom.ts";
import { compact, int, pct } from "../format.ts";
import { type IconName, icon } from "../icons.ts";
import { countUp } from "../motion.ts";
import { S } from "../strings.ts";
import { sparkline } from "../../charts/sparkline.ts";
import { caps } from "./basics.ts";

export interface CardOptions {
  title?: string;
  subtitle?: string;
  actions?: Child;
  /** [columns, rows] on the 12-column grid. */
  span?: [number, number?];
  hero?: boolean;
  widget?: string;
  cls?: string;
  tone?: "danger" | "warn" | null;
}

export interface Card {
  el: HTMLElement;
  body: HTMLElement;
  /** Replaces the body's content. */
  set(...children: Child[]): void;
}

function spanClass(span?: [number, number?]): string {
  if (!span) return "";
  return `col-${span[0]}${span[1] ? ` row-${span[1]}` : ""}`;
}

/** A glass card with an optional header (title, subtitle, right-hand actions). */
export function card(o: CardOptions = {}, ...children: Child[]): Card {
  const body = h("div", { class: "card-body" }, children);
  const header =
    o.title || o.actions
      ? h(
          "header",
          { class: "card-head" },
          h(
            "div",
            { class: "card-titles" },
            o.title ? h("h2", { class: "card-title" }, o.title) : null,
            o.subtitle ? h("p", { class: "card-sub" }, o.subtitle) : null,
          ),
          o.actions ? h("div", { class: "card-actions" }, o.actions) : null,
        )
      : null;
  const el = h(
    "section",
    {
      class: `card${o.hero ? " hero" : ""}${o.tone ? ` tone-${o.tone}` : ""} ${spanClass(o.span)} ${o.cls ?? ""}`
        .replace(/\s+/g, " ")
        .trim(),
      "data-widget": o.widget ?? null,
      "aria-label": o.title ?? null,
    },
    header,
    body,
  );
  return { el, body, set: (...c) => replace(body, ...c) };
}

export interface Delta {
  now: number;
  prev: number;
  /** true: up is good; false: up is bad (abandoned); null: neutral. */
  goodUp: boolean | null;
}

/** ▲/▼ + absolute + % vs the previous value; the colour follows "good" per metric, the arrow is always shown. */
export function deltaChip(d: Delta): HTMLElement {
  const diff = d.now - d.prev;
  const dir = diff > 0 ? "up" : diff < 0 ? "down" : "flat";
  const good = d.goodUp === null || diff === 0 ? "neutral" : diff > 0 === d.goodUp ? "good" : "bad";
  const rel = d.prev > 0 ? ` (${pct(Math.abs(diff) / d.prev, 0)})` : diff !== 0 ? " (new)" : "";
  const arrow = dir === "up" ? "▲" : dir === "down" ? "▼" : "■";
  return h(
    "span",
    { class: `delta d-${good}`, title: `${int(d.prev)} ${S.dashboard.vsYesterday}` },
    h("span", { class: "delta-arrow", "aria-hidden": "true" }, arrow),
    h("span", { class: "sr-only" }, dir === "up" ? "up " : dir === "down" ? "down " : "no change "),
    `${int(Math.abs(diff))}${rel}`,
    h("span", { class: "delta-ctx" }, ` ${S.dashboard.vsYesterday}`),
  );
}

export interface StatTileOptions {
  label: string;
  icon: IconName;
  tone?: string;
  span?: [number, number?];
  widget?: string;
  format?: (v: number) => string;
  hint?: string;
}

export interface StatTile {
  el: HTMLElement;
  update(value: number, extra?: { delta?: Delta; spark?: number[]; sub?: Child; danger?: boolean }): void;
}

/** Stat tile: caps label, toned icon square, count-up value, optional delta row and sparkline. */
export function statTile(o: StatTileOptions): StatTile {
  const value = h("div", { class: "tile-value num" }, "—");
  const foot = h("div", { class: "tile-foot" });
  const spark = h("div", { class: "tile-spark" });
  const c = card(
    { span: o.span ?? [3, 1], widget: o.widget, cls: "tile" },
    h(
      "div",
      { class: "tile-top" },
      caps(o.label),
      h("span", { class: `tile-icon t-${o.tone ?? "gold"}` }, icon(o.icon, 16)),
    ),
    value,
    foot,
    spark,
  );
  if (o.hint) c.el.title = o.hint;
  const fmt = o.format ?? compact;
  return {
    el: c.el,
    update(v, extra = {}) {
      countUp(value, v, fmt);
      replace(foot, extra.delta ? deltaChip(extra.delta) : null, extra.sub ?? null);
      c.el.classList.toggle("tone-danger", Boolean(extra.danger));
      if (extra.spark) {
        const w = spark.clientWidth || 220;
        replace(spark, sparkline(extra.spark, w, 40, "lagoon", `${o.label} trend`));
      }
    },
  };
}

/** A 12-column bento grid container. */
export function grid(cls = "", ...children: Child[]): HTMLElement {
  return h("div", { class: `bento ${cls}`.trim() }, children);
}
