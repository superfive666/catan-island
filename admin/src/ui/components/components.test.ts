// F-16 range picker, F-17 reduced-motion count-up, F-18 command palette (docs/ADMIN-DESIGN.md §12.2).
import { afterEach, describe, expect, it, vi } from "vitest";
import { mountAnalytics } from "../../pages/analytics.ts";
import { fakeApi, fakeCtx, flush, host } from "../../test/fake.ts";
import { disposer } from "../dom.ts";
import { countUp } from "../motion.ts";
import { installPalette, openPalette, staticItems } from "./palette.ts";
import { MAX_SPAN_DAYS, presetRange, rangeFromQuery, rangePicker, spanDays, validRange } from "./range-picker.ts";

afterEach(() => {
  document.body.replaceChildren();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const TODAY = new Date(2026, 11, 20);

describe("F-16 range picker", () => {
  it("presets set from/to", () => {
    expect(presetRange("7d", TODAY)).toEqual({ from: "2026-12-14", to: "2026-12-20" });
    expect(spanDays(presetRange("30d", TODAY))).toBe(30);
    expect(spanDays(presetRange("1y", TODAY))).toBe(365);
  });

  it("rejects spans over 366 days, reversed and malformed ranges", () => {
    expect(validRange({ from: "2025-01-01", to: "2026-01-01" })).toBe(true);
    expect(spanDays({ from: "2025-01-01", to: "2026-01-02" })).toBe(MAX_SPAN_DAYS + 1);
    expect(validRange({ from: "2025-01-01", to: "2026-01-02" })).toBe(false);
    expect(validRange({ from: "2026-02-01", to: "2026-01-01" })).toBe(false);
    expect(validRange({ from: "2019-12-31", to: "2020-01-05" })).toBe(false);
    expect(rangeFromQuery({ from: "x", to: "y" }, TODAY)).toEqual(presetRange("30d", TODAY));
  });

  it("clicking a preset reports the range; a long custom span disables Apply", () => {
    const onChange = vi.fn();
    const p = rangePicker({ value: presetRange("30d"), onChange });
    document.body.append(p.el);
    p.el.querySelector<HTMLButtonElement>("[data-value='7d']")!.click();
    expect(onChange).toHaveBeenLastCalledWith(presetRange("7d"));

    p.el.querySelector<HTMLButtonElement>("[data-value='custom']")!.click();
    const [from, to] = [...p.el.querySelectorAll<HTMLInputElement>("input[type=date]")];
    const apply = p.el.querySelector<HTMLButtonElement>(".range-apply")!;
    from!.value = "2024-01-01";
    to!.value = "2025-06-01";
    from!.dispatchEvent(new Event("input"));
    expect(apply.disabled).toBe(true);
    to!.value = "2024-03-01";
    to!.dispatchEvent(new Event("input"));
    expect(apply.disabled).toBe(false);
    apply.click();
    expect(onChange).toHaveBeenLastCalledWith({ from: "2024-01-01", to: "2024-03-01" });
  });

  it("syncs the range into the URL on the analytics page", async () => {
    vi.useFakeTimers();
    const ctx = fakeCtx("#/analytics/activity", fakeApi());
    const el = host();
    const stop = mountAnalytics(el, ctx);
    await flush();
    el.querySelector<HTMLButtonElement>(".segmented [data-value='90d']")!.click();
    const r = presetRange("90d");
    expect(ctx.queries.at(-1)).toMatchObject({ from: r.from, to: r.to });
    expect(ctx.api.report).toHaveBeenLastCalledWith("activity", r, expect.anything());
    stop();
    await vi.advanceTimersByTimeAsync(2000);
  });
});

describe("F-17 reduced motion", () => {
  it("count-up renders the final value synchronously", () => {
    vi.stubGlobal("matchMedia", (q: string) => ({ matches: q.includes("reduce"), media: q }) as MediaQueryList);
    const el = document.createElement("span");
    countUp(el, 1234, (v) => String(v));
    expect(el.textContent).toBe("1234");
  });

  it("without reduced motion it starts from the previous value", () => {
    vi.stubGlobal("matchMedia", (q: string) => ({ matches: false, media: q }) as MediaQueryList);
    const el = document.createElement("span");
    countUp(el, 1234, (v) => String(v));
    expect(el.textContent).toBe("0");
  });
});

describe("F-18 palette", () => {
  const key = (k: string, mods: KeyboardEventInit = {}): KeyboardEvent =>
    new KeyboardEvent("keydown", { key: k, bubbles: true, cancelable: true, ...mods });

  it("Ctrl+K and ⌘K open, Esc closes and restores focus", () => {
    const d = disposer();
    const opener = document.createElement("button");
    document.body.append(opener);
    opener.focus();
    installPalette({ api: fakeApi(), go: () => undefined }, d, () => true);
    for (const mods of [{ ctrlKey: true }, { metaKey: true }]) {
      document.dispatchEvent(key("k", mods));
      const input = document.querySelector<HTMLInputElement>(".palette-input");
      expect(input).not.toBeNull();
      expect(document.activeElement).toBe(input);
      input!.dispatchEvent(key("Escape"));
      expect(document.querySelector(".palette")).toBeNull();
      expect(document.activeElement).toBe(opener);
    }
    d.dispose();
  });

  it("arrows + Enter navigate", () => {
    const go = vi.fn();
    openPalette({ api: fakeApi(), go }, () => undefined);
    const input = document.querySelector<HTMLInputElement>(".palette-input")!;
    input.dispatchEvent(key("ArrowDown"));
    input.dispatchEvent(key("ArrowDown"));
    input.dispatchEvent(key("ArrowUp"));
    input.dispatchEvent(key("Enter"));
    expect(go).toHaveBeenCalledWith(staticItems("")[1]?.href);
    expect(document.querySelector(".palette")).toBeNull();
  });

  it.each([
    ["#42", "#/users/42"],
    ["482913", "#/rooms?highlight=482913"],
  ])("%s → %s", (q, href) => {
    const go = vi.fn();
    openPalette({ api: fakeApi(), go }, () => undefined);
    const input = document.querySelector<HTMLInputElement>(".palette-input")!;
    input.value = q;
    input.dispatchEvent(new Event("input"));
    input.dispatchEvent(key("Enter"));
    expect(go).toHaveBeenCalledWith(href);
  });
});
