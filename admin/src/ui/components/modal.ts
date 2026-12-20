// Modal (docs/ADMIN-DESIGN.md §11.5): 480 px strong glass, focus trapped, Esc closes, focus restored on close.
// `actionModal` is the moderation flavour: effects preview, reason textarea with counter, Confirm gated on validity.
import { ApiError } from "../../api/client.ts";
import { type Child, h, reducedMotion } from "../dom.ts";
import { beam, dissolve, recentPointer, revealFrom } from "../fx/fx.ts";
import { type IconName, icon } from "../icons.ts";
import { S } from "../strings.ts";
import { type ButtonVariant, button, setBusy } from "./basics.ts";
import { textArea } from "./inputs.ts";

export const REASON_MAX = 200;
const FOCUSABLE = 'a[href], button:not([disabled]), input:not([disabled]), select, textarea, [tabindex="0"]';

/** Reason rule shared with the server: trimmed, 1–200 code points, no control characters. Optional = 0 allowed. */
export function validReason(text: string, optional = false): boolean {
  const t = text.trim();
  const n = Array.from(t).length;
  if (/[\u0000-\u001f\u007f-\u009f]/.test(t)) return false;
  return (optional ? n >= 0 : n >= 1) && n <= REASON_MAX;
}

export interface ModalHandle {
  el: HTMLElement;
  /** "dissolve" (粒子消散) is for a consummated action; Esc, Cancel and the backdrop use the plain fade. */
  close(how?: "fade" | "dissolve"): void;
}

let seq = 0;

/** Opens a modal dialog. The returned handle closes it; Esc and the backdrop close it too. */
export function openModal(o: {
  title: string;
  icon?: IconName;
  tone?: "danger" | "default";
  body: Child;
  footer?: Child;
  onClose?: () => void;
}): ModalHandle {
  seq += 1;
  const titleId = `modal-title-${seq}`;
  const opener = document.activeElement as HTMLElement | null;
  const dialog = h(
    "div",
    {
      class: `modal${o.tone === "danger" ? " modal-danger" : ""}`,
      role: "dialog",
      "aria-modal": "true",
      "aria-labelledby": titleId,
    },
    h(
      "header",
      { class: "modal-head" },
      o.icon ? h("span", { class: "modal-icon" }, icon(o.icon, 18)) : null,
      h("h2", { id: titleId, class: "modal-title" }, o.title),
      button({
        label: S.modals.close,
        icon: "close",
        iconOnly: true,
        variant: "ghost",
        size: "sm",
        onClick: () => close(),
      }),
    ),
    h("div", { class: "modal-body" }, o.body),
    o.footer ? h("footer", { class: "modal-foot" }, o.footer) : null,
  );
  const backdrop = h("div", { class: "modal-backdrop" }, dialog);
  let closed = false;

  function onKey(ev: KeyboardEvent): void {
    if (ev.key === "Escape") {
      ev.preventDefault();
      close();
      return;
    }
    if (ev.key !== "Tab") return;
    const items = [...dialog.querySelectorAll<HTMLElement>(FOCUSABLE)].filter((el) => !el.hidden);
    if (!items.length) return;
    const first = items[0] as HTMLElement;
    const last = items[items.length - 1] as HTMLElement;
    if (ev.shiftKey && document.activeElement === first) {
      ev.preventDefault();
      last.focus();
    } else if (!ev.shiftKey && document.activeElement === last) {
      ev.preventDefault();
      first.focus();
    }
  }

  function fadeOut(): void {
    backdrop.classList.add("closing");
    const done = (): void => backdrop.remove();
    if (typeof requestAnimationFrame === "function") setTimeout(done, 150);
    else done();
  }

  function close(how: "fade" | "dissolve" = "fade"): void {
    if (closed) return;
    closed = true;
    document.removeEventListener("keydown", onKey, true);
    if (how === "dissolve") {
      // Sample the dialog first (hit-testing needs it interactive), then let clicks fall through at once.
      const run = dissolve(dialog, reducedMotion());
      backdrop.classList.add("dissolving");
      void run.then((ran) => (ran ? backdrop.remove() : fadeOut()));
    } else fadeOut();
    o.onClose?.();
    opener?.focus?.();
  }

  backdrop.addEventListener("mousedown", (ev) => {
    if (ev.target === backdrop) close();
  });
  document.addEventListener("keydown", onKey, true);
  document.body.append(backdrop);
  // 径向主题切换, adapted: the dimmed focus layer spreads as a circle from the press that opened it.
  revealFrom(backdrop, recentPointer());
  const firstField =
    dialog.querySelector<HTMLElement>("textarea, input, select") ??
    dialog.querySelector<HTMLElement>(".modal-foot button");
  firstField?.focus();
  return { el: dialog, close };
}

export interface Effect {
  icon: IconName;
  text: string;
}

export interface ActionModalOptions {
  title: string;
  icon: IconName;
  tone?: "danger" | "default";
  intro?: string;
  effects: Effect[];
  /** "required": 1–200; "optional": 0–200; "none": no textarea. */
  reason: "required" | "optional" | "none";
  confirmLabel: string;
  confirmVariant?: ButtonVariant;
  /** Runs the action; on success the modal closes, on failure it stays open with the error inline. */
  onConfirm: (reason: string) => Promise<void>;
}

/** The moderation modal: effects preview list, optional reason with counter, gated Confirm with busy state. */
export function actionModal(o: ActionModalOptions): ModalHandle {
  let reason = "";
  const err = h("p", { class: "modal-error", role: "alert", hidden: true });
  const confirm = button({
    label: o.confirmLabel,
    variant: o.confirmVariant ?? (o.tone === "danger" ? "danger" : "primary"),
    cls: "modal-confirm",
  });
  const sync = (): void => {
    confirm.disabled = o.reason !== "none" && !validReason(reason, o.reason === "optional");
  };
  const ta =
    o.reason === "none"
      ? null
      : textArea({
          label: o.reason === "required" ? S.modals.reason : S.modals.note,
          max: REASON_MAX,
          onInput: (v) => {
            reason = v;
            sync();
          },
        });
  const body = h(
    "div",
    null,
    o.intro ? h("p", { class: "modal-intro" }, o.intro) : null,
    o.effects.length
      ? h(
          "div",
          { class: "effects" },
          h("p", { class: "caps" }, S.modals.effects),
          h(
            "ul",
            { class: "effects-list" },
            o.effects.map((e) => h("li", null, h("span", { class: "eff-ico" }, icon(e.icon, 15)), e.text)),
          ),
        )
      : null,
    ta?.el ?? null,
    ta ? h("p", { class: "field-hint" }, S.modals.reasonHint) : null,
    err,
  );
  const cancel = button({ label: S.modals.cancel, variant: "ghost", onClick: () => handle.close() });
  const handle = openModal({ title: o.title, icon: o.icon, tone: o.tone, body, footer: [cancel, confirm] });
  confirm.addEventListener("click", async () => {
    if (confirm.disabled) return;
    setBusy(confirm, true);
    beam(handle.el, true);
    err.hidden = true;
    try {
      await o.onConfirm(reason.trim());
      handle.close("dissolve");
    } catch (e) {
      beam(handle.el, false);
      setBusy(confirm, false);
      sync();
      err.textContent = e instanceof ApiError || e instanceof Error ? e.message : S.states.errorTitle;
      err.hidden = false;
    }
  });
  sync();
  return handle;
}
