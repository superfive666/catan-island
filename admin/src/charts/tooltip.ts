// The one shared chart tooltip: a glass panel that follows the pointer with a 12 px offset and flips at the edges.
// Positioned through style.setProperty (CSSOM), never a style attribute.
import { h, replace } from "../ui/dom.ts";
import type { Tip } from "./core.ts";

let host: HTMLElement | null = null;

function ensure(): HTMLElement {
  if (host && host.isConnected) return host;
  host = h("div", { class: "tooltip", role: "presentation", "aria-hidden": "true" });
  document.body.append(host);
  return host;
}

/** Shows tip near the viewport point (x, y). */
export function showTip(tip: Tip, x: number, y: number): void {
  const el = ensure();
  replace(
    el,
    h("div", { class: "tooltip-title" }, tip.title),
    tip.rows.map((r) =>
      h(
        "div",
        { class: "tooltip-row" },
        h("span", { class: `dot c-${r.color}` }),
        h("span", { class: "lbl" }, r.label),
        h("span", { class: "val" }, r.value),
      ),
    ),
  );
  el.classList.add("on");
  const w = el.offsetWidth || 160;
  const hh = el.offsetHeight || 60;
  const vw = window.innerWidth || 1280;
  const vh = window.innerHeight || 800;
  const left = x + 12 + w > vw - 8 ? x - 12 - w : x + 12;
  const top = y + 12 + hh > vh - 8 ? y - 12 - hh : y + 12;
  el.style.setProperty("transform", `translate(${Math.max(8, left)}px, ${Math.max(8, top)}px)`);
}

export function hideTip(): void {
  host?.classList.remove("on");
}
