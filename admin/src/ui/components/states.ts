// Designed states (ADMIN-UI-RESEARCH §3.12): skeletons shaped like the content, empty states with the hex island,
// and error states with the server's fixed message, Retry and the request id.
import { ApiError } from "../../api/client.ts";
import { type Child, h } from "../dom.ts";
import { icon } from "../icons.ts";
import { S } from "../strings.ts";
import { button } from "./basics.ts";

export type SkeletonKind = "chart" | "tile" | "lines" | "table" | "donut" | "hero";

/** A shimmer placeholder in the shape of what is coming. */
export function skeleton(kind: SkeletonKind, rows = 5): HTMLElement {
  const el = h("div", { class: `skeleton sk-${kind}`, "aria-hidden": "true", "data-skeleton": kind });
  if (kind === "chart") {
    for (let i = 0; i < 12; i++) el.append(h("span", { class: `sk-bar sk-h${(i * 7) % 5}` }));
  } else if (kind === "table" || kind === "lines") {
    for (let i = 0; i < rows; i++) el.append(h("span", { class: "sk-line" }));
  } else if (kind === "tile") {
    el.append(
      h("span", { class: "sk-line sk-short" }),
      h("span", { class: "sk-block" }),
      h("span", { class: "sk-line sk-mid" }),
    );
  } else if (kind === "donut") {
    el.append(h("span", { class: "sk-ring" }));
  } else {
    el.append(
      h("span", { class: "sk-line sk-short" }),
      h("span", { class: "sk-block sk-big" }),
      h("span", { class: "sk-spark" }),
    );
  }
  return h("div", { class: "sk-wrap", role: "status", "aria-label": S.states.loading }, el);
}

/** Centred empty state: hex island glyph, title, hint, optional action. */
export function emptyState(title: string, hint?: string, action?: Child): HTMLElement {
  return h(
    "div",
    { class: "state state-empty" },
    h("span", { class: "state-icon" }, icon("island", 40)),
    h("p", { class: "state-title" }, title),
    hint ? h("p", { class: "state-hint" }, hint) : null,
    action ?? null,
  );
}

/** Error state with the server's fixed message, Retry, and a copyable request id when the server sent one. */
export function errorState(err: unknown, onRetry?: () => void): HTMLElement {
  const e = err instanceof ApiError ? err : null;
  const message = e?.message ?? (err instanceof Error ? err.message : S.states.errorTitle);
  const hint = e?.status === 503 ? S.states.narrowRange : null;
  const rid = e?.requestId ?? null;
  const copy = rid
    ? button({
        label: S.states.copy,
        icon: "copy",
        size: "sm",
        variant: "ghost",
        onClick: (ev) => {
          const btn = ev.currentTarget as HTMLButtonElement;
          void navigator.clipboard?.writeText(rid).then(() => {
            const lbl = btn.querySelector(".btn-label");
            if (lbl) lbl.textContent = S.states.copied;
          });
        },
      })
    : null;
  return h(
    "div",
    { class: "state state-error", role: "alert" },
    h("span", { class: "state-icon" }, icon("alert", 36)),
    h("p", { class: "state-title" }, message),
    hint ? h("p", { class: "state-hint" }, hint) : null,
    onRetry ? button({ label: S.states.retry, icon: "refresh", size: "sm", onClick: () => onRetry() }) : null,
    rid ? h("p", { class: "state-rid" }, `${S.states.requestId} `, h("code", { class: "mono" }, rid), copy) : null,
  );
}

/** True for a cancelled request (navigation): callers render nothing. */
export function isAbort(err: unknown): boolean {
  return err instanceof ApiError && err.aborted;
}
