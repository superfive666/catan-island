// Toasts (docs/ADMIN-DESIGN.md §11.5): bottom-right stack, max 3, a 3 px bar in the semantic colour, auto-dismiss
// after 5 s (errors 8 s), pop-in with --e-pop. The stack is a deck (层叠卡片) that fans out on hover/focus, and the
// close button dissolves a toast into particles (粒子消散); auto-dismiss stays a quiet fade.
import { h, reducedMotion } from "../dom.ts";
import { dissolve, restack } from "../fx/fx.ts";
import { type IconName, icon } from "../icons.ts";
import { S } from "../strings.ts";

export type ToastTone = "ok" | "info" | "warn" | "danger";
const ICONS: Record<ToastTone, IconName> = { ok: "check", info: "info", warn: "alert", danger: "alert" };
const MAX = 3;

let host: HTMLElement | null = null;

function ensureHost(): HTMLElement {
  if (host && host.isConnected) return host;
  host = h("div", { class: "toasts", role: "status", "aria-live": "polite" });
  document.body.append(host);
  return host;
}

/** Shows a toast; returns a function that dismisses it early. */
export function toast(tone: ToastTone, title: string, body?: string): () => void {
  const root = ensureHost();
  const el = h(
    "div",
    { class: `toast t-${tone}` },
    h("span", { class: "toast-ico" }, icon(ICONS[tone], 16)),
    h(
      "div",
      { class: "toast-text" },
      h("p", { class: "toast-title" }, title),
      body ? h("p", { class: "toast-body" }, body) : null,
    ),
  );
  const remove = (): void => {
    el.remove();
    restack(root);
  };
  const dismiss = (how: "fade" | "dissolve" = "fade"): void => {
    if (!el.isConnected || el.classList.contains("leaving")) return;
    clearTimeout(timer);
    const run = how === "dissolve" ? dissolve(el, reducedMotion()) : Promise.resolve(false);
    el.classList.add("leaving", how === "dissolve" ? "dissolving" : "fading");
    restack(root);
    void run.then((ran) => (ran ? remove() : setTimeout(remove, 160)));
  };
  el.append(
    h(
      "button",
      { type: "button", class: "toast-x", "aria-label": S.modals.close, onclick: () => dismiss("dissolve") },
      icon("close", 14),
    ),
  );
  root.append(el);
  while (root.children.length > MAX) root.firstElementChild?.remove();
  restack(root);
  const timer = setTimeout(dismiss, tone === "danger" ? 8000 : 5000);
  return () => dismiss();
}

/** Removes every toast (tests, logout). */
export function clearToasts(): void {
  host?.replaceChildren();
}
