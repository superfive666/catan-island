// Range picker (docs/ADMIN-DESIGN.md §11.5): presets 7D/30D/90D/1Y plus a Custom popover with two date inputs.
// Spans over 366 days (or a start after the end) disable Apply. Label: "Dec 1 – Dec 20 · UTC+8".
import { h, replace } from "../dom.ts";
import { dayLabel, isoDay, utcLabel } from "../format.ts";
import { icon } from "../icons.ts";
import { S } from "../strings.ts";
import { button } from "./basics.ts";
import { segmented } from "./inputs.ts";

export const PRESETS = { "7d": 7, "30d": 30, "90d": 90, "1y": 365 } as const;
export type Preset = keyof typeof PRESETS;
export const MAX_SPAN_DAYS = 366;
const DAY_RE = /^\d{4}-\d{2}-\d{2}$/;

export interface DayRange {
  from: string;
  to: string;
}

function dayUtc(d: string): number {
  const [y, m, dd] = d.split("-").map(Number) as [number, number, number];
  return Date.UTC(y, m - 1, dd);
}

/** Inclusive number of days in [from, to]; NaN-safe (invalid → 0). */
export function spanDays(r: DayRange): number {
  if (!DAY_RE.test(r.from) || !DAY_RE.test(r.to)) return 0;
  return Math.round((dayUtc(r.to) - dayUtc(r.from)) / 86_400_000) + 1;
}

/** Valid = well-formed, from ≤ to, ≤ 366 days, from ≥ 2020-01-01 (§8.1). */
export function validRange(r: DayRange): boolean {
  const n = spanDays(r);
  return n >= 1 && n <= MAX_SPAN_DAYS && r.from >= "2020-01-01";
}

/** The local-day range of a preset ending today. */
export function presetRange(p: Preset, today: Date = new Date()): DayRange {
  const start = new Date(today.getFullYear(), today.getMonth(), today.getDate() - (PRESETS[p] - 1));
  return { from: isoDay(start), to: isoDay(today) };
}

/** Which preset (if any) a range equals. */
export function matchPreset(r: DayRange, today: Date = new Date()): Preset | null {
  for (const p of Object.keys(PRESETS) as Preset[]) {
    const pr = presetRange(p, today);
    if (pr.from === r.from && pr.to === r.to) return p;
  }
  return null;
}

/** Reads `from`/`to` from a query, falling back to the 30-day default (also the server default). */
export function rangeFromQuery(q: Record<string, string>, today: Date = new Date()): DayRange {
  const r = { from: q.from ?? "", to: q.to ?? "" };
  return validRange(r) ? r : presetRange("30d", today);
}

export function rangeLabel(r: DayRange): string {
  return `${dayLabel(r.from)} – ${dayLabel(r.to)} · ${utcLabel(-new Date().getTimezoneOffset())}`;
}

export interface RangePicker {
  el: HTMLElement;
  set(r: DayRange): void;
}

export function rangePicker(o: { value: DayRange; onChange: (r: DayRange) => void }): RangePicker {
  let value = o.value;
  const label = h("span", { class: "range-label num" });
  const pop = h("div", { class: "range-pop", role: "dialog", "aria-label": S.range.custom, hidden: true });
  const seg = segmented({
    label: "Range",
    value: matchPreset(value) ?? "custom",
    options: [
      { value: "7d", label: "7D" },
      { value: "30d", label: "30D" },
      { value: "90d", label: "90D" },
      { value: "1y", label: "1Y" },
      { value: "custom", label: S.range.custom },
    ],
    onChange: (v) => {
      if (v === "custom") return openPop();
      closePop();
      apply(presetRange(v as Preset));
    },
  });

  function apply(r: DayRange): void {
    value = r;
    label.textContent = rangeLabel(r);
    o.onChange(r);
  }

  function openPop(): void {
    const from = h("input", {
      type: "date",
      class: "input",
      "aria-label": S.range.from,
      min: "2020-01-01",
      value: value.from,
    });
    const to = h("input", {
      type: "date",
      class: "input",
      "aria-label": S.range.to,
      min: "2020-01-01",
      value: value.to,
    });
    const msg = h("p", { class: "range-msg", "aria-live": "polite" });
    const ok = button({ label: S.range.apply, variant: "primary", size: "sm", cls: "range-apply" });
    const check = (): void => {
      const r = { from: from.value, to: to.value };
      const valid = validRange(r);
      ok.disabled = !valid;
      msg.textContent = valid ? "" : spanDays(r) > MAX_SPAN_DAYS ? S.range.tooLong : S.range.invalid;
    };
    from.addEventListener("input", check);
    to.addEventListener("input", check);
    ok.addEventListener("click", () => {
      closePop();
      apply({ from: from.value, to: to.value });
    });
    const cancel = button({
      label: S.range.cancel,
      variant: "ghost",
      size: "sm",
      onClick: () => {
        closePop();
        seg.set(matchPreset(value) ?? "custom");
      },
    });
    replace(
      pop,
      h("div", { class: "range-fields" }, h("label", null, S.range.from, from), h("label", null, S.range.to, to)),
      msg,
      h("div", { class: "range-actions" }, cancel, ok),
    );
    pop.hidden = false;
    check();
    from.focus();
  }

  function closePop(): void {
    pop.hidden = true;
  }

  pop.addEventListener("keydown", (ev) => {
    if (ev.key === "Escape") {
      closePop();
      seg.set(matchPreset(value) ?? "custom");
    }
  });
  label.textContent = rangeLabel(value);
  return {
    el: h(
      "div",
      { class: "range" },
      h("span", { class: "range-ico", "aria-hidden": "true" }, icon("calendar", 15)),
      label,
      seg.el,
      pop,
    ),
    set(r) {
      value = r;
      label.textContent = rangeLabel(r);
      seg.set(matchPreset(r) ?? "custom");
    },
  };
}
