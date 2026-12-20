// Particle dissolve (docs/ADMIN-DESIGN.md §11.4, §18 M-1): the element is sampled on a grid, then wiped away right to
// left while its samples drift up-right and fade. The math is pure; `dissolve` runs it on one short-lived canvas that
// is destroyed when the last particle fades. No libraries, no DOM rasterising: colours come from computed styles.
import { setVars } from "../dom.ts";

export interface DissolveConfig {
  /** Time for the wipe to cross the element (right → left). */
  sweepMs: number;
  /** Lifetime of one particle after it detaches. */
  lifeMs: number;
  /** Hard cap on particles; the grid step grows to respect it. */
  maxParticles: number;
  /** Largest drift over a lifetime (x to the right, y upwards). */
  driftX: number;
  driftY: number;
}

export const DISSOLVE: DissolveConfig = { sweepMs: 300, lifeMs: 460, maxParticles: 2200, driftX: 96, driftY: 72 };

export interface Particle {
  x: number;
  y: number;
  dx: number;
  dy: number;
  delay: number;
  size: number;
  color: string;
}

export interface Pad {
  top: number;
  right: number;
  bottom: number;
  left: number;
}

/** The smallest grid step (≥ 2 px) whose grid over w×h stays within `max` cells. */
export function gridStep(w: number, h: number, max: number): number {
  let step = Math.max(2, Math.ceil(Math.sqrt((Math.max(w, 1) * Math.max(h, 1)) / max)));
  while (Math.ceil(w / step) * Math.ceil(h / step) > max) step += 1;
  return step;
}

/** Canvas padding around the element so every particle stays on the canvas for its whole life. */
export function canvasPad(c: DissolveConfig = DISSOLVE): Pad {
  return { top: Math.ceil(c.driftY) + 4, right: Math.ceil(c.driftX) + 4, bottom: 4, left: 4 };
}

/**
 * Seeds one particle per grid cell where `colorAt` returns a colour (null = transparent, e.g. outside a rounded
 * corner). Cells on the right detach first, matching the right-to-left wipe.
 */
export function seedParticles(
  w: number,
  h: number,
  colorAt: (x: number, y: number) => string | null,
  rand: () => number = Math.random,
  c: DissolveConfig = DISSOLVE,
): Particle[] {
  const step = gridStep(w, h, c.maxParticles);
  const size = Math.min(3, Math.max(1.5, step / 2));
  const out: Particle[] = [];
  for (let y = 0; y < h; y += step) {
    for (let x = 0; x < w; x += step) {
      const color = colorAt(x + step / 2, y + step / 2);
      if (!color) continue;
      out.push({
        x,
        y,
        dx: (0.25 + 0.75 * rand()) * c.driftX,
        dy: -(0.2 + 0.8 * rand()) * c.driftY,
        delay: (1 - x / Math.max(w, 1)) * c.sweepMs,
        size,
        color,
      });
    }
  }
  return out;
}

/** Where a particle is at `ms` and how opaque; null before it detaches and after it has faded. */
export function particleAt(
  p: Particle,
  ms: number,
  c: DissolveConfig = DISSOLVE,
): { x: number; y: number; alpha: number } | null {
  const k = (ms - p.delay) / c.lifeMs;
  if (k < 0 || k >= 1) return null;
  const e = 1 - (1 - k) ** 2;
  return { x: p.x + p.dx * e, y: p.y + p.dy * e, alpha: 1 - k ** 1.4 };
}

/** Total run time of a dissolve. */
export function dissolveMs(c: DissolveConfig = DISSOLVE): number {
  return c.sweepMs + c.lifeMs;
}

const TRANSPARENT = /rgba?\([^)]*,\s*0(?:\.0+)?\)$|^transparent$/;

function opaque(color: string): string | null {
  if (!color || TRANSPARENT.test(color)) return null;
  const m = /rgba\(([^,]+),([^,]+),([^,]+),\s*([\d.]+)\)/.exec(color);
  if (!m) return color;
  return `rgba(${m[1]},${m[2]},${m[3]},${Math.min(1, Number(m[4]) * 1.5).toFixed(2)})`;
}

/**
 * Colour sampler for el: the element under each point (hit-tested, cached per element) gives its own background,
 * or, for text-bearing elements, its text colour some of the time. Points outside el (rounded corners) are skipped.
 */
function sampler(el: HTMLElement, rect: DOMRect, rand: () => number): (x: number, y: number) => string | null {
  const cache = new Map<Element, { bg: string | null; fg: string | null; text: boolean }>();
  const style = (node: Element): { bg: string | null; fg: string | null; text: boolean } => {
    let v = cache.get(node);
    if (!v) {
      const cs = getComputedStyle(node);
      const text = [...node.childNodes].some((n) => n.nodeType === 3 && (n.textContent ?? "").trim() !== "");
      v = { bg: opaque(cs.backgroundColor), fg: opaque(cs.color), text: text || node instanceof SVGElement };
      cache.set(node, v);
    }
    return v;
  };
  const base = opaque(getComputedStyle(el).backgroundColor) ?? "rgba(20,48,66,0.9)";
  return (x, y) => {
    const hit = document.elementFromPoint(rect.left + x, rect.top + y);
    if (!hit || !el.contains(hit)) return null;
    const own = style(hit);
    if (own.text && own.fg && rand() < 0.45) return own.fg;
    return own.bg ?? base;
  };
}

function paint(ctx: CanvasRenderingContext2D, ps: Particle[], ms: number, pad: Pad): boolean {
  let alive = false;
  for (const p of ps) {
    const s = particleAt(p, ms);
    if (!s) {
      if (ms < p.delay) alive = true;
      continue;
    }
    alive = true;
    ctx.globalAlpha = s.alpha;
    ctx.fillStyle = p.color;
    ctx.fillRect(s.x + pad.left, s.y + pad.top, p.size, p.size);
  }
  return alive;
}

/**
 * Dissolves `el` into particles and resolves once it is gone. The caller removes the element afterwards. Under
 * reduced motion, or without canvas / WAAPI support, it resolves at once so callers fall back to a plain exit.
 */
export function dissolve(el: HTMLElement, reduced: boolean): Promise<boolean> {
  const rect = el.getBoundingClientRect();
  const canvas = document.createElement("canvas");
  const ctx = reduced || rect.width < 1 || typeof el.animate !== "function" ? null : canvas.getContext("2d");
  if (!ctx) return Promise.resolve(false);
  const pad = canvasPad();
  const ps = seedParticles(rect.width, rect.height, sampler(el, rect, Math.random));
  canvas.width = Math.ceil(rect.width + pad.left + pad.right);
  canvas.height = Math.ceil(rect.height + pad.top + pad.bottom);
  canvas.className = "fx-canvas";
  canvas.setAttribute("aria-hidden", "true");
  setVars(canvas, { left: `${rect.left - pad.left}px`, top: `${rect.top - pad.top}px` });
  document.body.append(canvas);
  el.animate([{ clipPath: "inset(0 0 0 0)" }, { clipPath: "inset(0 100% 0 0)" }], {
    duration: DISSOLVE.sweepMs,
    easing: "linear",
    fill: "forwards",
  });
  return new Promise((resolve) => {
    const start = performance.now();
    const end = (): void => {
      canvas.remove();
      resolve(true);
    };
    const safety = setTimeout(end, dissolveMs() + 400);
    const frame = (now: number): void => {
      ctx.clearRect(0, 0, canvas.width, canvas.height);
      if (paint(ctx, ps, now - start, pad)) requestAnimationFrame(frame);
      else {
        clearTimeout(safety);
        end();
      }
    };
    requestAnimationFrame(frame);
  });
}
