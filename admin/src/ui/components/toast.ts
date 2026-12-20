// Toasts (docs/ADMIN-DESIGN.md §11.5): bottom-right stack, max 3, a 3 px bar in the semantic colour, auto-dismiss
// after 5 s (errors 8 s), pop-in with --e-pop.
import { h } from "../dom.ts";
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
  const dismiss = (): void => {
    clearTimeout(timer);
    el.classList.add("leaving");
    setTimeout(() => el.remove(), 160);
  };
  el.append(
    h(
      "button",
      { type: "button", class: "toast-x", "aria-label": S.modals.close, onclick: dismiss },
      icon("close", 14),
    ),
  );
  root.append(el);
  while (root.children.length > MAX) root.firstElementChild?.remove();
  const timer = setTimeout(dismiss, tone === "danger" ? 8000 : 5000);
  return dismiss;
}

/** Removes every toast (tests, logout). */
export function clearToasts(): void {
  host?.replaceChildren();
}
