// Spring physics for the motion pass (docs/ADMIN-DESIGN.md §11.4, §18 M-1). Pure and DOM-free: the same curves
// drive the WAAPI keyframes in fx.ts and the static CSS `linear()` easings in tokens.css (a test keeps them in sync).

export interface Spring {
  stiffness: number;
  damping: number;
  mass: number;
}

/** Bouncy press release: ~30 % overshoot, so squash and stretch swap axes once or twice before settling. */
export const JELLY: Spring = { stiffness: 380, damping: 14, mass: 1 };
/** Settling moves (segmented thumb, tab bar, toast stack, folds): a ~5 % overshoot, no visible wobble. */
export const SOFT: Spring = { stiffness: 300, damping: 24, mass: 1 };
/** Leading edge of a liquid stretch: fast and nearly critical. */
export const LEAD: Spring = { stiffness: 520, damping: 40, mass: 1 };
/** Trailing edge of a liquid stretch: slower, so the shape stretches before it catches up. */
export const TRAIL: Spring = { stiffness: 190, damping: 24, mass: 1 };

const SETTLE_EPS = 0.002;
const MAX_SECONDS = 3;

/**
 * Unit step response at `t` seconds: 0 at t ≤ 0, settling at 1. Under-damped springs overshoot; critically or
 * over-damped ones are treated as critically damped (no overshoot).
 */
export function springAt(s: Spring, t: number): number {
  if (t <= 0) return 0;
  const w0 = Math.sqrt(s.stiffness / s.mass);
  const zeta = s.damping / (2 * Math.sqrt(s.stiffness * s.mass));
  if (zeta >= 1) return 1 - Math.exp(-w0 * t) * (1 + w0 * t);
  const wd = w0 * Math.sqrt(1 - zeta * zeta);
  return 1 - Math.exp(-zeta * w0 * t) * (Math.cos(wd * t) + ((zeta * w0) / wd) * Math.sin(wd * t));
}

/** Milliseconds until the spring stays within 0.2 % of its target (rounded up to 10 ms, capped at 3 s). */
export function springDuration(s: Spring): number {
  const dt = 1 / 240;
  let last = 0;
  for (let t = dt; t <= MAX_SECONDS; t += dt) {
    if (Math.abs(1 - springAt(s, t)) > SETTLE_EPS) last = t;
  }
  return Math.ceil((last * 1000) / 10) * 10 + 10;
}

/** `n + 1` evenly spaced samples over the settle duration; the last one is exactly 1. */
export function springSamples(s: Spring, n: number): number[] {
  const secs = springDuration(s) / 1000;
  const out: number[] = [];
  for (let i = 0; i <= n; i++) out.push(i === n ? 1 : springAt(s, (i / n) * secs));
  return out;
}

const round3 = (v: number): string => String(Math.round(v * 1000) / 1000);

/** The spring as a CSS `linear()` easing (Chrome 113+, Firefox 112+, Safari 17.2+). */
export function springLinear(s: Spring, n = 32): string {
  return `linear(${springSamples(s, n).map(round3).join(", ")})`;
}

/** Linear interpolation. */
export function lerp(a: number, b: number, t: number): number {
  return a + (b - a) * t;
}
