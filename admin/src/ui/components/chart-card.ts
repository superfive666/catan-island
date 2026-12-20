// Chart card (docs/ADMIN-DESIGN.md §11.5, §10.5): a glass card holding one chart, with skeleton/empty/error states,
// clickable legend chips that toggle series, a "Table" toggle, a shared tooltip, keyboard stepping with a polite
// live region, and re-rendering on resize (without replaying the draw-in animation).
import { ApiError } from "../../api/client.ts";
import type { ChartOut, ColorKey } from "../../charts/core.ts";
import { tableFallback } from "../../charts/table-fallback.ts";
import { hideTip, showTip } from "../../charts/tooltip.ts";
import { type Child, h, reducedMotion, replace, setVars } from "../dom.ts";
import { compact } from "../format.ts";
import { S } from "../strings.ts";
import { button } from "./basics.ts";
import { card } from "./card.ts";
import { errorState, skeleton } from "./states.ts";

export type ChartHeight = "sm" | "md" | "lg" | number;
const HEIGHTS = { sm: 160, md: 240, lg: 320 } as const;

export interface LegendItem {
  key: string;
  label: string;
  color: ColorKey;
  /** Not toggleable (e.g. the "expected" overlay). */
  fixed?: boolean;
}

export interface ChartFrame {
  width: number;
  height: number;
  animate: boolean;
}

export type Renderer = (frame: ChartFrame, hidden: ReadonlySet<string>) => ChartOut;

export interface ChartCardOptions {
  title: string;
  subtitle?: string;
  height?: ChartHeight;
  span?: [number, number?];
  widget?: string;
  extra?: Child;
}

export interface ChartCard {
  el: HTMLElement;
  loading(): void;
  error(err: unknown, retry?: () => void): void;
  /** Draws (or redraws) the chart; `truncated` adds the warn pill. */
  draw(render: Renderer, legend?: LegendItem[], opts?: { truncated?: number | null; note?: Child }): void;
  dispose(): void;
}

/** Converts a pointer x to the SVG's user units. */
function svgX(svg: SVGSVGElement, clientX: number): number {
  const r = svg.getBoundingClientRect();
  const vb = svg.viewBox.baseVal;
  return r.width > 0 && vb ? ((clientX - r.left) * vb.width) / r.width : 0;
}

export function chartCard(o: ChartCardOptions): ChartCard {
  const height = typeof o.height === "number" ? o.height : HEIGHTS[o.height ?? "md"];
  const live = h("div", { class: "sr-only", "aria-live": "polite" });
  const legendEl = h("ul", { class: "legend" });
  const bannerEl = h("div", { class: "chart-banner" });
  const stage = h("div", { class: "chart-stage" });
  let showTable = false;
  const toggle = button({
    label: S.states.table,
    icon: "table",
    size: "sm",
    variant: "ghost",
    cls: "table-toggle",
    onClick: () => {
      showTable = !showTable;
      toggle.setAttribute("aria-pressed", String(showTable));
      const lbl = toggle.querySelector(".btn-label");
      if (lbl) lbl.textContent = showTable ? S.states.chart : S.states.table;
      paint(false);
    },
  });
  toggle.setAttribute("aria-pressed", "false");
  toggle.hidden = true;
  const c = card(
    { title: o.title, subtitle: o.subtitle, span: o.span, widget: o.widget, cls: "chart-card", actions: toggle },
    bannerEl,
    stage,
    o.extra ?? null,
    legendEl,
    live,
  );
  setVars(stage, { "min-height": `${height}px` });

  let render: Renderer | null = null;
  let legend: LegendItem[] = [];
  const hidden = new Set<string>();
  let out: ChartOut | null = null;
  let active = -1;
  let lastWidth = 0;
  let observer: ResizeObserver | null = null;

  function setActive(i: number, clientPoint?: { x: number; y: number }): void {
    if (!out || out.count === 0) return;
    active = Math.max(0, Math.min(out.count - 1, i));
    const tip = out.tip(active);
    const svg = out.svg;
    const a = out.anchor(active);
    svg.querySelectorAll(".is-active").forEach((el) => el.classList.remove("is-active"));
    svg.querySelectorAll(`[data-i="${active}"]`).forEach((el) => el.classList.add("is-active"));
    const guide = svg.querySelector(".guide");
    if (guide) {
      guide.setAttribute("transform", `translate(${a.x.toFixed(2)},0)`);
      guide.classList.add("on");
    }
    let p = clientPoint;
    if (!p) {
      const r = svg.getBoundingClientRect();
      const vb = svg.viewBox.baseVal;
      const k = vb && vb.width ? r.width / vb.width : 1;
      p = { x: r.left + a.x * k, y: r.top + a.y * k };
    }
    showTip(tip, p.x, p.y);
    if (!clientPoint) live.textContent = `${tip.title}: ${tip.rows.map((r) => `${r.label} ${r.value}`).join(", ")}`;
  }

  function clearActive(): void {
    hideTip();
    out?.svg.querySelector(".guide")?.classList.remove("on");
    out?.svg.querySelectorAll(".is-active").forEach((el) => el.classList.remove("is-active"));
  }

  function wire(chart: ChartOut): void {
    const svg = chart.svg;
    if (chart.count === 0) return;
    svg.setAttribute("tabindex", "0");
    svg.addEventListener("pointermove", (ev) => {
      const target = (ev.target as Element | null)?.closest("[data-i]");
      const idx = target ? Number(target.getAttribute("data-i")) : chart.nearest(svgX(svg, ev.clientX));
      setActive(idx, { x: ev.clientX, y: ev.clientY });
    });
    svg.addEventListener("pointerleave", clearActive);
    svg.addEventListener("blur", clearActive);
    svg.addEventListener("keydown", (ev) => {
      if (ev.key === "ArrowRight" || ev.key === "ArrowLeft") {
        ev.preventDefault();
        setActive(active < 0 ? 0 : active + (ev.key === "ArrowRight" ? 1 : -1));
      } else if (ev.key === "Escape") clearActive();
    });
  }

  function paint(animate: boolean): void {
    if (!render) return;
    clearActive();
    const width = stage.clientWidth || 560;
    lastWidth = width;
    out = render({ width, height, animate: animate && !reducedMotion() }, hidden);
    wire(out);
    toggle.hidden = false;
    replace(stage, showTable ? tableFallback(o.title, out.table) : out.svg);
    stage.classList.toggle("is-empty", out.empty);
  }

  function paintLegend(): void {
    replace(
      legendEl,
      legend.length > 1 || legend.some((l) => l.fixed)
        ? legend.map((l) => {
            const off = hidden.has(l.key);
            const chip = h(
              "button",
              {
                type: "button",
                class: `legend-chip${off ? " off" : ""}`,
                "aria-pressed": String(!off),
                disabled: l.fixed,
                onclick: () => {
                  if (hidden.has(l.key)) hidden.delete(l.key);
                  else if (legend.filter((x) => !x.fixed).length - hidden.size > 1) hidden.add(l.key);
                  paintLegend();
                  paint(false);
                },
              },
              h("span", { class: `dot c-${l.color}${l.fixed ? " dotted" : ""}`, "aria-hidden": "true" }),
              l.label,
            );
            return h("li", null, chip);
          })
        : null,
    );
  }

  if (typeof ResizeObserver === "function") {
    observer = new ResizeObserver(() => {
      const w = stage.clientWidth;
      if (render && w > 0 && Math.abs(w - lastWidth) > 4 && !showTable) paint(false);
    });
    observer.observe(stage);
  }

  return {
    el: c.el,
    loading() {
      toggle.hidden = true;
      replace(stage, skeleton(height < 200 ? "tile" : "chart"));
    },
    error(err, retry) {
      toggle.hidden = true;
      replace(bannerEl);
      replace(stage, errorState(err instanceof ApiError || err instanceof Error ? err : new Error(String(err)), retry));
    },
    draw(r, lg = [], opts = {}) {
      const first = render === null;
      render = r;
      legend = lg;
      for (const k of [...hidden]) if (!lg.some((l) => l.key === k)) hidden.delete(k);
      replace(
        bannerEl,
        opts.truncated ? h("span", { class: "badge pill b-warn" }, S.states.truncated(compact(opts.truncated))) : null,
        opts.note ?? null,
      );
      paintLegend();
      paint(first);
    },
    dispose() {
      observer?.disconnect();
      clearActive();
    },
  };
}
