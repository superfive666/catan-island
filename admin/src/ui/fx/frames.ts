// Keyframe and geometry generators for the motion pass (docs/ADMIN-DESIGN.md §11.4, §18 M-1). Pure and DOM-free so
// every curve is unit-tested; fx.ts feeds the results to the Web Animations API. Only transform, scale, opacity and
// clip-path are ever animated: no layout properties.
import { JELLY, LEAD, SOFT, type Spring, TRAIL, lerp, springAt, springDuration } from "./spring.ts";

export interface Box {
  x: number;
  y: number;
  w: number;
  h: number;
}

export interface Frames {
  frames: Keyframe[];
  duration: number;
}

const px = (v: number): string => `${Math.round(v * 10) / 10}px`;

/** Squash on press, scaled to the element so wide rows barely widen while small buttons visibly flatten. */
export function squashFor(w: number, h: number): [number, number] {
  const sx = 1 + Math.min(0.06, 6 / Math.max(w, 1));
  const sy = 1 - Math.min(0.1, 4 / Math.max(h, 1));
  return [sx, sy];
}

/**
 * Jelly release: from the squash back to 1 on a bouncy spring. Both axes share the spring, so because they start on
 * opposite sides of 1 they overshoot in counter-phase: the wide-flat press springs tall-narrow, then settles.
 */
export function jellyFrames(squash: [number, number], steps = 24, s: Spring = JELLY): Frames {
  const duration = springDuration(s);
  const frames: Keyframe[] = [];
  for (let i = 0; i <= steps; i++) {
    const p = i === steps ? 1 : springAt(s, ((i / steps) * duration) / 1000);
    const sx = lerp(squash[0], 1, p);
    const sy = lerp(squash[1], 1, p);
    frames.push({ scale: `${sx.toFixed(4)} ${sy.toFixed(4)}` });
  }
  return { frames, duration };
}

/**
 * Dynamic-island morph: the `from` capsule (e.g. the topbar search pill) grows into the `to` panel. Width leads and
 * height follows `lagMs` later, both on a soft spring. The panel keeps its final layout; a translate moves its
 * top-centre onto the capsule and an inset clip shows only a capsule-sized window, so nothing reflows.
 */
export function islandFrames(
  from: Box,
  to: Box,
  o: { lagMs?: number; steps?: number; radiusTo?: number; spring?: Spring } = {},
): Frames {
  const lag = o.lagMs ?? 80;
  const steps = o.steps ?? 28;
  const s = o.spring ?? SOFT;
  const radiusTo = o.radiusTo ?? 22;
  const duration = springDuration(s) + lag;
  const fcx = from.x + from.w / 2;
  const tcx = to.x + to.w / 2;
  const frames: Keyframe[] = [];
  for (let i = 0; i <= steps; i++) {
    const t = (i / steps) * duration;
    const ph = i === steps ? 1 : springAt(s, t / 1000);
    const pv = i === steps ? 1 : springAt(s, (t - lag) / 1000);
    const w = lerp(from.w, to.w, ph);
    const hgt = lerp(from.h, to.h, pv);
    const side = Math.max(0, (to.w - w) / 2);
    const bottom = Math.max(0, to.h - hgt);
    const r = lerp(from.h / 2, radiusTo, Math.min(1, pv));
    frames.push({
      transform: `translate(${px(lerp(fcx, tcx, ph) - tcx)}, ${px(lerp(from.y, to.y, pv) - to.y)})`,
      clipPath: `inset(0px ${px(side)} ${px(bottom)} ${px(side)} round ${px(r)})`,
    });
  }
  return { frames, duration };
}

/** Left and right edges of a liquid stretch at `ms`: the edge in the direction of travel leads, the other trails. */
export function stretchEdges(
  from: { x: number; w: number },
  to: { x: number; w: number },
  ms: number,
): [number, number] {
  const right = to.x >= from.x;
  const fast = springAt(LEAD, ms / 1000);
  const slow = springAt(TRAIL, ms / 1000);
  const l = lerp(from.x, to.x, right ? slow : fast);
  const r = lerp(from.x + from.w, to.x + to.w, right ? fast : slow);
  return [l, Math.max(r, l + 2)];
}

/** Liquid tab underline: clip-path insets over a full-width bar, from one tab to another. */
export function stretchFrames(
  from: { x: number; w: number },
  to: { x: number; w: number },
  total: number,
  steps = 24,
): Frames {
  const duration = Math.max(springDuration(LEAD), springDuration(TRAIL));
  const frames: Keyframe[] = [];
  for (let i = 0; i <= steps; i++) {
    const [l, r] = i === steps ? [to.x, to.x + to.w] : stretchEdges(from, to, (i / steps) * duration);
    frames.push({ clipPath: `inset(0px ${px(Math.max(0, total - r))} 0px ${px(Math.max(0, l))} round 6px)` });
  }
  return { frames, duration };
}

/** Radius that covers the whole viewport from `pt` (the farthest corner). */
export function revealRadius(pt: { x: number; y: number }, vw: number, vh: number): number {
  const dx = Math.max(pt.x, vw - pt.x);
  const dy = Math.max(pt.y, vh - pt.y);
  return Math.ceil(Math.hypot(dx, dy));
}

/** Circular reveal from the fingertip: a clip-path circle grows from 0 to cover the viewport. */
export function revealFrames(pt: { x: number; y: number }, vw: number, vh: number): Keyframe[] {
  const at = `at ${px(pt.x)} ${px(pt.y)}`;
  return [{ clipPath: `circle(0px ${at})` }, { clipPath: `circle(${revealRadius(pt, vw, vh)}px ${at})` }];
}

export interface StackSlot {
  /** translateY when the stack is collapsed (a peeking deck). */
  y: number;
  /** translateY when the stack is fanned out (hover or keyboard focus). */
  open: number;
  scale: number;
}

/**
 * Card-stack offsets for toasts. `heights` is newest first; every toast sits in the same bottom-anchored cell, so
 * collapsed, older ones peek `peek` px above the one in front and shrink 5 % per layer; open, they spread upwards
 * with `gap` between them.
 */
export function stackOffsets(heights: number[], gap = 8, peek = 10): StackSlot[] {
  let above = 0;
  return heights.map((hgt, i) => {
    const slot = { y: -i * peek, open: -above, scale: 1 - i * 0.05 };
    above += hgt + gap;
    return slot;
  });
}
