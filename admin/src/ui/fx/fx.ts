// The motion pass (docs/ADMIN-DESIGN.md §11.4, §18 M-1): eight interaction effects, each on a user action and never
// on a poll. Every helper is a no-op under prefers-reduced-motion and when the browser lacks WAAPI, so callers can
// use them unconditionally. Nothing here sets a style attribute: CSS variables go through the CSSOM.
import { reducedMotion, s, setVars } from "../dom.ts";
import { type Box, islandFrames, jellyFrames, revealFrames, squashFor, stackOffsets, stretchFrames } from "./frames.ts";

export { dissolve } from "./particles.ts";

/** Elements that answer a press with the jelly squash and the fingertip ripple. */
export const PRESSABLE = ".btn, .seg-btn, .tab, .nav-item, .palette-item, .search-btn, .toast-x, .legend-chip";
const GOO_ID = "hm-goo";
const POINTER_TTL_MS = 1000;

let lastPointer: { x: number; y: number; t: number } | null = null;

/** True when the user asked for reduced transparency (the luminous ripple and beam halo turn off). */
export function reducedTransparency(): boolean {
  return typeof matchMedia === "function" && matchMedia("(prefers-reduced-transparency: reduce)").matches;
}

function canAnimate(el: Element): boolean {
  return !reducedMotion() && typeof (el as HTMLElement).animate === "function";
}

/** The last pointer-down position if it happened within the last second (keyboard opens get null). */
export function recentPointer(now = performance.now()): { x: number; y: number } | null {
  return lastPointer && now - lastPointer.t <= POINTER_TTL_MS ? { x: lastPointer.x, y: lastPointer.y } : null;
}

/** Installs the SVG goo filter once (feGaussianBlur + alpha threshold, the classic metaball trick). */
export function ensureGoo(): void {
  if (typeof document === "undefined" || document.getElementById(GOO_ID)) return;
  const svg = s(
    "svg",
    { class: "fx-defs", "aria-hidden": "true", focusable: "false" },
    s(
      "filter",
      { id: GOO_ID, "color-interpolation-filters": "sRGB" },
      s("feGaussianBlur", { in: "SourceGraphic", stdDeviation: 4, result: "blur" }),
      s("feColorMatrix", {
        in: "blur",
        mode: "matrix",
        values: "1 0 0 0 0  0 1 0 0 0  0 0 1 0 0  0 0 0 18 -7",
        result: "goo",
      }),
      s("feComposite", { in: "SourceGraphic", in2: "goo", operator: "atop" }),
    ),
  );
  document.body.append(svg);
}

/** 深色模式指尖扩散: a luminous ripple spreading from the exact press point, clipped to the element. */
export function ripple(el: HTMLElement, x: number, y: number): void {
  if (reducedMotion() || reducedTransparency()) return;
  const r = el.getBoundingClientRect();
  const lx = x - r.left;
  const ly = y - r.top;
  const d = 2 * Math.hypot(Math.max(lx, r.width - lx), Math.max(ly, r.height - ly));
  const dot = document.createElement("span");
  dot.className = "ripple";
  setVars(dot, { "--rx": `${lx.toFixed(1)}px`, "--ry": `${ly.toFixed(1)}px`, "--rd": `${d.toFixed(1)}px` });
  const host = document.createElement("span");
  host.className = "ripple-host";
  host.setAttribute("aria-hidden", "true");
  host.append(dot);
  el.append(host);
  const done = (): void => host.remove();
  dot.addEventListener("animationend", done, { once: true });
  setTimeout(done, 900);
}

const squashed = new WeakMap<HTMLElement, Animation>();

/** 弹性果冻, press: flatten and widen quickly. */
export function jellyPress(el: HTMLElement): void {
  if (!canAnimate(el)) return;
  const [sx, sy] = squashFor(el.offsetWidth, el.offsetHeight);
  squashed.get(el)?.cancel();
  squashed.set(
    el,
    el.animate([{ scale: "1 1" }, { scale: `${sx} ${sy}` }], { duration: 90, easing: "ease-out", fill: "forwards" }),
  );
}

/** 弹性果冻, release: spring back with counter-phase overshoot. */
export function jellyRelease(el: HTMLElement): void {
  const held = squashed.get(el);
  if (!held) return;
  squashed.delete(el);
  const [sx, sy] = squashFor(el.offsetWidth, el.offsetHeight);
  const { frames, duration } = jellyFrames([sx, sy]);
  held.cancel();
  el.animate(frames, { duration, easing: "linear" });
}

function pressable(target: EventTarget | null): HTMLElement | null {
  const el = target instanceof Element ? target.closest<HTMLElement>(PRESSABLE) : null;
  if (!el || (el as HTMLButtonElement).disabled || el.getAttribute("aria-disabled") === "true") return null;
  return el;
}

/**
 * Boot-time wiring: remembers the press point (for the circular reveal), and gives every pressable element the
 * jelly squash plus the fingertip ripple through one delegated listener. Returns an uninstaller.
 */
export function installFx(root: Document = document): () => void {
  ensureGoo();
  let held: HTMLElement | null = null;
  const down = (ev: PointerEvent): void => {
    lastPointer = { x: ev.clientX, y: ev.clientY, t: performance.now() };
    if (ev.button !== 0) return;
    const el = pressable(ev.target);
    if (!el) return;
    held = el;
    jellyPress(el);
    ripple(el, ev.clientX, ev.clientY);
  };
  const up = (): void => {
    if (held) jellyRelease(held);
    held = null;
  };
  root.addEventListener("pointerdown", down, true);
  root.addEventListener("pointerup", up, true);
  root.addEventListener("pointercancel", up, true);
  root.addEventListener("dragstart", up, true);
  return () => {
    root.removeEventListener("pointerdown", down, true);
    root.removeEventListener("pointerup", up, true);
    root.removeEventListener("pointercancel", up, true);
    root.removeEventListener("dragstart", up, true);
  };
}

/** 径向主题切换 (adapted): an overlay reveals as a circle growing from the press point; content stays in place. */
export function revealFrom(el: HTMLElement, pt: { x: number; y: number } | null): void {
  if (!pt || !canAnimate(el)) return;
  el.animate(revealFrames(pt, innerWidth, innerHeight), {
    duration: 520,
    easing: "cubic-bezier(0.22, 1, 0.36, 1)",
  });
}

/** 动态岛变形: `panel` grows out of the `origin` capsule, width first, height 80 ms later, with a soft spring. */
export function islandOpen(panel: HTMLElement, origin: Element | null): boolean {
  if (!origin || !canAnimate(panel)) return false;
  const o = origin.getBoundingClientRect();
  const p = panel.getBoundingClientRect();
  if (o.width < 1 || p.width < 1) return false;
  const box = (r: DOMRect): Box => ({ x: r.left, y: r.top, w: r.width, h: r.height });
  const { frames, duration } = islandFrames(box(o), box(p), { radiusTo: 22 });
  panel.classList.add("island");
  panel.animate(frames, { duration, easing: "linear" });
  return true;
}

/** 液态融合 for the segmented control: a droplet stays behind at the old slot and pinches off through the goo. */
export function liquidDrop(goo: HTMLElement, from: { x: number; w: number }): void {
  if (!canAnimate(goo)) return;
  const drop = document.createElement("span");
  drop.className = "seg-drop";
  setVars(drop, { "--x": `${from.x}px`, "--w": `${from.w}px` });
  goo.append(drop);
  const a = drop.animate([{ scale: "1 1" }, { scale: "0.15 0.5" }], {
    duration: 380,
    easing: "cubic-bezier(0.4, 0, 1, 1)",
    fill: "forwards",
  });
  a.onfinish = () => drop.remove();
  setTimeout(() => drop.remove(), 800);
}

/** 液态融合 for the tab underline: the leading edge races ahead, the trailing edge catches up. */
export function liquidStretch(bar: HTMLElement, from: { x: number; w: number }, to: { x: number; w: number }): void {
  const total = bar.offsetWidth;
  if (!total || !canAnimate(bar)) return;
  const { frames, duration } = stretchFrames(from, to, total);
  bar.animate(frames, { duration, easing: "linear" });
}

/** 空间折叠: unfold the rows of an opened <details>, crease by crease. */
export function unfold(details: HTMLElement): void {
  if (reducedMotion()) return;
  details.classList.remove("unfolding");
  void details.offsetWidth;
  details.classList.add("unfolding");
  setTimeout(() => details.classList.remove("unfolding"), 1000);
}

/** 流光边框: two beams chase each other around el's border while work is in flight, then fade out. */
export function beam(el: HTMLElement, on: boolean): void {
  if (on) {
    el.classList.remove("beam-out");
    el.classList.add("beam");
    return;
  }
  if (!el.classList.contains("beam")) return;
  el.classList.add("beam-out");
  setTimeout(() => el.classList.remove("beam", "beam-out"), reducedMotion() ? 0 : 320);
}

/** 层叠卡片: lays the toasts out as a deck (newest in front) with offsets for the collapsed and fanned-out states. */
export function restack(host: HTMLElement): void {
  const toasts = [...host.querySelectorAll<HTMLElement>(":scope > .toast:not(.leaving)")].reverse();
  const slots = stackOffsets(toasts.map((t) => t.offsetHeight));
  toasts.forEach((t, i) => {
    const slot = slots[i];
    if (!slot) return;
    t.dataset.depth = String(i);
    setVars(t, { "--stack-y": `${slot.y}px`, "--stack-open": `${slot.open}px`, "--stack-scale": slot.scale });
  });
}
