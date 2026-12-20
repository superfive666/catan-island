// Form controls (docs/ADMIN-DESIGN.md §11.5): search input with ⌘K hint, select, segmented control with a sliding
// thumb, and text tabs with a sliding gold underline.
import { h, setVars } from "../dom.ts";
import { ensureGoo, liquidDrop, liquidStretch } from "../fx/fx.ts";
import { icon } from "../icons.ts";

/** Search input with a ⌕ icon; `kbd` adds the ⌘K hint chip. */
export function searchInput(o: {
  placeholder: string;
  value?: string;
  label: string;
  onInput: (v: string) => void;
  kbd?: boolean;
}): {
  el: HTMLElement;
  input: HTMLInputElement;
} {
  const input = h("input", {
    type: "search",
    class: "input",
    placeholder: o.placeholder,
    "aria-label": o.label,
    maxlength: 40,
    autocomplete: "off",
    spellcheck: "false",
    oninput: (ev: Event) => o.onInput((ev.target as HTMLInputElement).value),
  });
  input.value = o.value ?? "";
  return {
    el: h(
      "div",
      { class: "search" },
      h("span", { class: "search-ico", "aria-hidden": "true" }, icon("search", 16)),
      input,
      o.kbd ? h("kbd", { class: "kbd" }, "⌘K") : null,
    ),
    input,
  };
}

/** A labelled native select. */
export function select(o: {
  label: string;
  value: string;
  options: Array<{ value: string; label: string }>;
  onChange: (v: string) => void;
}): HTMLElement {
  const sel = h(
    "select",
    {
      class: "input select",
      "aria-label": o.label,
      onchange: (ev: Event) => o.onChange((ev.target as HTMLSelectElement).value),
    },
    o.options.map((op) => h("option", { value: op.value }, op.label)),
  );
  sel.value = o.value;
  return h(
    "div",
    { class: "select-wrap" },
    sel,
    h("span", { class: "select-chev", "aria-hidden": "true" }, icon("chevronDown", 14)),
  );
}

export interface Segmented {
  el: HTMLElement;
  set(value: string): void;
}

/** Pill group on --tide with a sliding --shoal thumb; buttons with aria-pressed. */
export function segmented(o: {
  label: string;
  value: string;
  options: Array<{ value: string; label: string }>;
  onChange: (v: string) => void;
}): Segmented {
  ensureGoo();
  const thumb = h("span", { class: "seg-thumb" });
  const goo = h("span", { class: "seg-goo", "aria-hidden": "true" }, thumb);
  let placed: { x: number; w: number } | null = null;
  const buttons = o.options.map((op) =>
    h(
      "button",
      {
        type: "button",
        class: "seg-btn",
        "data-value": op.value,
        onclick: () => (set(op.value), o.onChange(op.value)),
      },
      op.label,
    ),
  );
  const el = h("div", { class: "segmented", role: "group", "aria-label": o.label }, goo, buttons);
  function place(): void {
    const on = buttons.find((b) => b.classList.contains("on"));
    if (!on) return;
    const next = { x: on.offsetLeft, w: on.offsetWidth };
    // 液态融合: a droplet stays at the old slot and pinches off as the thumb springs away (user changes only).
    if (placed && next.w > 0 && placed.x !== next.x) liquidDrop(goo, placed);
    if (next.w > 0) placed = next;
    setVars(thumb, { "--x": `${next.x}px`, "--w": `${next.w}px` });
    el.classList.toggle("ready", on.offsetWidth > 0);
  }
  function set(v: string): void {
    for (const b of buttons) {
      const on = b.dataset.value === v;
      b.classList.toggle("on", on);
      b.setAttribute("aria-pressed", String(on));
    }
    place();
  }
  set(o.value);
  requestAnimationFrame(place);
  return { el, set };
}

/** Last underline position per tab set (keyed by label), so a re-mounted tab bar can flow from the old tab. */
const lastBar = new Map<string, { x: number; w: number }>();

/** Text tabs (links) with a sliding 2 px gold underline. */
export function tabs(o: {
  label: string;
  items: Array<{ key: string; label: string; href: string }>;
  active: string;
}): HTMLElement {
  const bar = h("span", { class: "tab-bar", "aria-hidden": "true" });
  const links = o.items.map((it) =>
    h(
      "a",
      {
        class: `tab${it.key === o.active ? " on" : ""}`,
        href: it.href,
        "aria-current": it.key === o.active ? "page" : null,
      },
      it.label,
    ),
  );
  const el = h("nav", { class: "tabs", "aria-label": o.label }, links, bar);
  const place = (): void => {
    const on = links.find((l) => l.classList.contains("on"));
    if (on && on.offsetWidth > 0) {
      const next = { x: on.offsetLeft, w: on.offsetWidth };
      const prev = lastBar.get(o.label);
      lastBar.set(o.label, next);
      setVars(bar, { "--x": `${next.x}px`, "--w": `${next.w}px` });
      // 液态融合: tab routes re-mount the page, so stretch from where this tab set's bar was last drawn.
      if (prev && prev.x !== next.x) liquidStretch(bar, prev, next);
    }
    el.classList.toggle("ready", Boolean(on && on.offsetWidth > 0));
  };
  requestAnimationFrame(place);
  return el;
}

let taSeq = 0;

/** A labelled textarea with a live "n/max" counter. */
export function textArea(o: { label: string; max: number; placeholder?: string; onInput: (v: string) => void }): {
  el: HTMLElement;
  input: HTMLTextAreaElement;
} {
  const counter = h("span", { class: "counter num" }, `0/${o.max}`);
  taSeq += 1;
  const id = `ta-${taSeq}`;
  const input = h("textarea", {
    id,
    class: "input textarea",
    rows: 3,
    placeholder: o.placeholder ?? "",
    oninput: (ev: Event) => {
      const v = (ev.target as HTMLTextAreaElement).value;
      const n = Array.from(v.trim()).length;
      counter.textContent = `${n}/${o.max}`;
      counter.classList.toggle("over", n > o.max);
      o.onInput(v);
    },
  });
  return {
    el: h(
      "div",
      { class: "field" },
      h("div", { class: "field-head" }, h("label", { for: id }, o.label), counter),
      input,
    ),
    input,
  };
}
