// Hyperscript helpers (docs/ADMIN-DESIGN.md §10.1). Text goes through text nodes only and attributes through
// setAttribute; markup is never parsed from strings, and inline styles are only ever set through the CSSOM.

export type Child = Node | string | number | null | undefined | false | Child[];
type Handler = (ev: never) => void;
export type Attrs = Record<string, string | number | boolean | null | undefined | Handler>;

const SVG_NS = "http://www.w3.org/2000/svg";

function applyAttrs(el: Element, attrs: Attrs | null | undefined): void {
  if (!attrs) return;
  for (const [key, value] of Object.entries(attrs)) {
    if (value === null || value === undefined || value === false) continue;
    if (key === "style") throw new Error("style attributes are forbidden; use setVars/style.setProperty");
    if (key.startsWith("on") && typeof value === "function") {
      el.addEventListener(key.slice(2).toLowerCase(), value as EventListener);
    } else if (value === true) {
      el.setAttribute(key, "");
    } else {
      el.setAttribute(key, String(value));
    }
  }
}

function append(el: Node, children: Child[]): void {
  for (const c of children) {
    if (c === null || c === undefined || c === false) continue;
    if (Array.isArray(c)) append(el, c);
    else el.appendChild(typeof c === "string" || typeof c === "number" ? document.createTextNode(String(c)) : c);
  }
}

/** Creates an HTML element. `on*` function attrs become listeners; `true` booleans become empty attributes. */
export function h<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  attrs?: Attrs | null,
  ...children: Child[]
): HTMLElementTagNameMap[K] {
  const el = document.createElement(tag);
  applyAttrs(el, attrs);
  append(el, children);
  return el;
}

/** Creates an SVG element (presentation attributes such as fill/stroke/transform are fine under the CSP). */
export function s<K extends keyof SVGElementTagNameMap>(
  tag: K,
  attrs?: Attrs | null,
  ...children: Child[]
): SVGElementTagNameMap[K] {
  const el = document.createElementNS(SVG_NS, tag);
  applyAttrs(el, attrs);
  append(el, children);
  return el;
}

/** Sets CSS custom properties (or plain properties) through the CSSOM, which the CSP allows. */
export function setVars(el: Element, vars: Record<string, string | number>): void {
  const style = (el as HTMLElement | SVGElement).style;
  for (const [k, v] of Object.entries(vars)) style.setProperty(k, String(v));
}

/** Replaces all children of el. */
export function replace(el: Element, ...children: Child[]): void {
  el.replaceChildren();
  append(el, children);
}

/** Minimal disposer bag: pages and components register cleanups here and call `dispose()` once. */
export interface Disposer {
  add(fn: () => void): void;
  listen<K extends keyof WindowEventMap>(
    target: Window | Document | Element,
    type: K | string,
    fn: (ev: WindowEventMap[K]) => void,
    opts?: AddEventListenerOptions,
  ): void;
  dispose(): void;
}

export function disposer(): Disposer {
  let fns: Array<() => void> = [];
  return {
    add: (fn) => void fns.push(fn),
    listen(target, type, fn, opts) {
      target.addEventListener(type, fn as EventListener, opts);
      fns.push(() => target.removeEventListener(type, fn as EventListener, opts));
    },
    dispose() {
      const run = fns.reverse();
      fns = [];
      for (const fn of run) fn();
    },
  };
}

/** True when the user asked for reduced motion (count-ups jump, charts do not animate). */
export function reducedMotion(): boolean {
  return typeof matchMedia === "function" && matchMedia("(prefers-reduced-motion: reduce)").matches;
}
