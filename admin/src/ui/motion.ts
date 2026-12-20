// Count-up numbers, card stagger and the grid spotlight (docs/ADMIN-DESIGN.md §11.4, ADMIN-UI-RESEARCH §3.7–3.10).
import { type Disposer, reducedMotion, setVars } from "./dom.ts";

export const COUNT_MS = 900;
const easeOut = (t: number): number => 1 - (1 - t) ** 3;
const running = new WeakMap<Element, number>();

/**
 * Animates el's text from its previous value (first time: 0) to `to` over 900 ms ease-out. Under reduced motion,
 * or when nothing changes, the final text is set synchronously.
 */
export function countUp(el: HTMLElement, to: number, format: (v: number) => string): void {
  const prev = Number(el.dataset.value ?? "0");
  const from = Number.isFinite(prev) ? prev : 0;
  el.dataset.value = String(to);
  const prevFrame = running.get(el);
  if (prevFrame !== undefined) cancelAnimationFrame(prevFrame);
  if (reducedMotion() || from === to || !Number.isFinite(to) || typeof requestAnimationFrame !== "function") {
    el.textContent = format(to);
    return;
  }
  const start = performance.now();
  const integer = Number.isInteger(to) && Number.isInteger(from);
  const step = (now: number): void => {
    const t = Math.min(1, (now - start) / COUNT_MS);
    const v = from + (to - from) * easeOut(t);
    el.textContent = format(t >= 1 ? to : integer ? Math.round(v) : v);
    if (t < 1) running.set(el, requestAnimationFrame(step));
    else running.delete(el);
  };
  el.textContent = format(from);
  running.set(el, requestAnimationFrame(step));
}

/** Gives the first 10 `.card` children a 40 ms stagger index for the enter animation; the rest enter together. */
export function staggerCards(container: Element): void {
  container.querySelectorAll<HTMLElement>(":scope > .card, :scope > * > .card").forEach((c, i) => {
    setVars(c, { "--enter-delay": `${Math.min(i, 10) * 40}ms` });
  });
}

/**
 * The spotlight: on pointermove over the grid (rAF-throttled), every card gets --mx/--my relative to itself so its
 * ::before radial highlight follows the pointer across cards.
 */
export function spotlight(grid: HTMLElement, d: Disposer): void {
  let frame = 0;
  let px = 0;
  let py = 0;
  const paint = (): void => {
    frame = 0;
    grid.querySelectorAll<HTMLElement>(".card").forEach((c) => {
      const r = c.getBoundingClientRect();
      setVars(c, { "--mx": `${(px - r.left).toFixed(0)}px`, "--my": `${(py - r.top).toFixed(0)}px` });
    });
  };
  d.listen(grid, "pointermove", (ev: Event) => {
    const e = ev as PointerEvent;
    px = e.clientX;
    py = e.clientY;
    if (!frame) frame = requestAnimationFrame(paint);
  });
  d.add(() => {
    if (frame) cancelAnimationFrame(frame);
  });
}
