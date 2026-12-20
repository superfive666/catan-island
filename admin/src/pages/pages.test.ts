// Page-level cases (docs/ADMIN-DESIGN.md §12.2): F-06 XSS, F-11 dashboard, F-12 users, F-13 ban modal, F-14 rooms
// polling, F-15 dice verdicts, F-21 cleanup, F-22 a11y smoke.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "../api/client.ts";
import type { AdminDiceReport, Verdict } from "../api/types.ts";
import type { PageModule } from "../app/page.ts";
import { FX, fakeApi, fakeCtx, flush, host } from "../test/fake.ts";
import { openPalette } from "../ui/components/palette.ts";
import { clearToasts } from "../ui/components/toast.ts";
import { mountAnalytics } from "./analytics.ts";
import { mountAudit } from "./audit.ts";
import { mountDashboard } from "./dashboard.ts";
import { mountGameDetail } from "./game-detail.ts";
import { mountGames } from "./games.ts";
import { mountLogin } from "./login.ts";
import { mountNotFound } from "./not-found.ts";
import { ROOMS_POLL_MS, mountRooms } from "./rooms.ts";
import { mountSystem } from "./system.ts";
import { TAB_BUILDERS } from "./analytics-tabs.ts";
import { mountUserDetail } from "./user-detail.ts";
import { PAGE_SIZE, SEARCH_DEBOUNCE_MS, mountUsers } from "./users.ts";

const EVIL = "<img src=x onerror=alert(1)>";

afterEach(() => {
  // Let count-up animations finish on the fake clock so nothing leaks into the next case.
  if (vi.isFakeTimers()) vi.advanceTimersByTime(2000);
  clearToasts();
  document.body.replaceChildren();
  vi.useRealTimers();
  vi.restoreAllMocks();
});

/** Waits for fake-timer and promise work to settle. */
async function settle(ms = 0): Promise<void> {
  await flush();
  await vi.advanceTimersByTimeAsync(ms);
  await flush();
}

describe("F-06 XSS", () => {
  beforeEach(() => vi.useFakeTimers());

  it("a hostile nickname renders as text in the users table, palette and detail", async () => {
    const list = FX.users();
    list.users[0]!.nickname = EVIL;
    const detail = FX.user();
    detail.nickname = EVIL;
    const api = fakeApi({ users: vi.fn(async () => list), user: vi.fn(async () => detail) });

    const el = host();
    const stop = mountUsers(el, fakeCtx("#/users", api));
    await settle();
    expect(el.querySelector("img")).toBeNull();
    expect(el.textContent).toContain(EVIL);
    stop();

    const el2 = host();
    const stop2 = mountUserDetail(el2, fakeCtx("#/users/30", api));
    await settle();
    expect(el2.querySelector("img")).toBeNull();
    expect(el2.querySelector(".profile-name")?.textContent).toBe(EVIL);
    stop2();

    const close = openPalette({ api, go: () => undefined }, () => undefined);
    const input = document.querySelector<HTMLInputElement>(".palette-input")!;
    input.value = "ab";
    input.dispatchEvent(new Event("input"));
    await settle(250);
    expect(document.querySelector(".palette img")).toBeNull();
    expect(document.querySelector(".palette")?.textContent).toContain(EVIL);
    close();
  });
});

describe("F-11 dashboard", () => {
  beforeEach(() => vi.useFakeTimers());
  const WIDGETS = ["W1", "W2", "W3", "W4", "W5", "W6", "W7", "W8", "W9", "W10", "W11", "W12", "W13a", "W13b"];

  it("shows skeletons first, then all 13 widgets (W13 as a pair)", async () => {
    let release: () => void = () => undefined;
    const gate = new Promise<void>((r) => (release = r));
    const api = fakeApi({
      overview: vi.fn(async () => {
        await gate;
        return FX.overview();
      }),
    });
    const el = host();
    const stop = mountDashboard(el, fakeCtx("#/", api));
    expect(el.querySelectorAll("[data-skeleton]").length).toBeGreaterThan(0);
    release();
    await settle(1000);
    const ids = [...el.querySelectorAll("[data-widget]")].map((w) => w.getAttribute("data-widget"));
    expect(ids).toEqual(WIDGETS);
    expect(el.querySelectorAll(".state-error")).toHaveLength(0);
    expect(el.querySelectorAll("svg[role=img]").length).toBeGreaterThan(0);
    stop();
  });

  it("renders empty states and no errors for an empty island", async () => {
    const api = fakeApi({
      overview: vi.fn(async () => FX.overviewEmpty()),
      liveRooms: vi.fn(async () => FX.liveRoomsEmpty()),
    });
    const el = host();
    const stop = mountDashboard(el, fakeCtx("#/", api));
    await settle(1000);
    expect(el.querySelectorAll(".state-error")).toHaveLength(0);
    expect(el.querySelectorAll(".state-empty, .chart-empty").length).toBeGreaterThan(0);
    for (const a of el.querySelectorAll("*"))
      for (const at of a.attributes) expect(at.value).not.toMatch(/NaN|Infinity/);
    stop();
  });
});

describe("F-12 users", () => {
  beforeEach(() => vi.useFakeTimers());

  it("debounces search, syncs the query, paginates and toggles sort", async () => {
    const api = fakeApi();
    const el = host();
    const ctx = fakeCtx("#/users", api);
    const stop = mountUsers(el, ctx);
    await settle();
    expect(api.users).toHaveBeenCalledTimes(1);
    expect(el.querySelector<HTMLButtonElement>(".pg-prev")?.disabled).toBe(true);
    expect(el.querySelector<HTMLButtonElement>(".pg-next")?.disabled).toBe(false);

    const input = el.querySelector<HTMLInputElement>("input[type=search]")!;
    for (const v of ["m", "mi", "mir"]) {
      input.value = v;
      input.dispatchEvent(new Event("input"));
      await vi.advanceTimersByTimeAsync(100);
    }
    await settle(SEARCH_DEBOUNCE_MS);
    expect(api.users).toHaveBeenCalledTimes(2);
    expect(api.users.mock.calls[1]?.[0]).toMatchObject({ q: "mir", limit: PAGE_SIZE, offset: 0 });
    expect(ctx.queries.at(-1)).toMatchObject({ q: "mir" });

    el.querySelector<HTMLButtonElement>(".pg-next")!.click();
    await settle();
    expect(api.users.mock.calls.at(-1)?.[0]).toMatchObject({ offset: PAGE_SIZE });
    expect(ctx.queries.at(-1)).toMatchObject({ page: 2 });
    expect(el.querySelector<HTMLButtonElement>(".pg-next")?.disabled).toBe(true);
    expect(el.querySelector<HTMLButtonElement>(".pg-prev")?.disabled).toBe(false);

    const sortGames = (): HTMLButtonElement =>
      [...el.querySelectorAll<HTMLButtonElement>(".sort-btn")].find((b) => b.textContent?.startsWith("Games"))!;
    sortGames().click();
    await settle();
    expect(api.users.mock.calls.at(-1)?.[0]).toMatchObject({ sort: "games", order: "desc" });
    sortGames().click();
    await settle();
    expect(api.users.mock.calls.at(-1)?.[0]).toMatchObject({ sort: "games", order: "asc" });
    stop();
  });
});

describe("F-13 ban modal", () => {
  beforeEach(() => vi.useFakeTimers());

  async function openBan(api = fakeApi()) {
    const el = host();
    const stop = mountUserDetail(el, fakeCtx("#/users/30", api));
    await settle();
    el.querySelector<HTMLButtonElement>(".act-ban")!.click();
    await settle();
    const modal = document.querySelector<HTMLElement>(".modal")!;
    const ta = modal.querySelector<HTMLTextAreaElement>("textarea")!;
    const confirm = modal.querySelector<HTMLButtonElement>(".modal-confirm")!;
    const type = (v: string): void => {
      ta.value = v;
      ta.dispatchEvent(new Event("input"));
    };
    return { api, modal, confirm, type, stop };
  }

  it("gates Confirm on the reason and previews effects", async () => {
    const { modal, confirm, type, stop } = await openBan();
    expect(modal.getAttribute("aria-modal")).toBe("true");
    expect(confirm.disabled).toBe(true);
    type("   ");
    expect(confirm.disabled).toBe(true);
    type("x".repeat(201));
    expect(confirm.disabled).toBe(true);
    type("x".repeat(200));
    expect(confirm.disabled).toBe(false);
    const effects = modal.querySelector(".effects-list")?.textContent ?? "";
    expect(effects).toContain("Revoke 2 active sessions");
    expect(effects).toContain("room 482913");
    stop();
  });

  it("success → toast and refetch", async () => {
    const { api, confirm, type, stop } = await openBan();
    type("griefing");
    confirm.click();
    await settle(200);
    expect(api.moderate).toHaveBeenCalledWith("30", "ban", "griefing");
    expect(api.user).toHaveBeenCalledTimes(2);
    expect(document.querySelector(".toast")?.textContent).toContain("Banned");
    expect(document.querySelector(".modal")).toBeNull();
    stop();
  });

  it("404 → error toast and the modal stays", async () => {
    const api = fakeApi({
      moderate: vi.fn(async () => {
        throw new ApiError(404, "not_found", "Not found");
      }),
    });
    const { confirm, type, stop } = await openBan(api);
    type("griefing");
    confirm.click();
    await settle();
    expect(document.querySelector(".toast")?.textContent).toContain("Not found");
    expect(document.querySelector(".modal .modal-error")?.textContent).toBe("Not found");
    stop();
  });
});

describe("F-14 rooms polling", () => {
  beforeEach(() => vi.useFakeTimers());

  it("polls every 10 s, pauses while hidden, stops on unmount", async () => {
    const api = fakeApi();
    const el = host();
    const stop = mountRooms(el, fakeCtx("#/rooms", api));
    await settle();
    expect(api.liveRooms).toHaveBeenCalledTimes(1);
    await settle(ROOMS_POLL_MS);
    expect(api.liveRooms).toHaveBeenCalledTimes(2);

    const hidden = vi.spyOn(document, "hidden", "get").mockReturnValue(true);
    document.dispatchEvent(new Event("visibilitychange"));
    await settle(ROOMS_POLL_MS * 3);
    expect(api.liveRooms).toHaveBeenCalledTimes(2);
    hidden.mockReturnValue(false);
    document.dispatchEvent(new Event("visibilitychange"));
    await settle();
    expect(api.liveRooms).toHaveBeenCalledTimes(3);

    stop();
    await settle(ROOMS_POLL_MS * 3);
    expect(api.liveRooms).toHaveBeenCalledTimes(3);
  });
});

describe("F-15 dice tab", () => {
  beforeEach(() => vi.useFakeTimers());
  const WANT: Record<Verdict, string> = {
    ok: "b-ok",
    watch: "b-warn",
    suspicious: "b-danger",
    insufficient_data: "b-mist",
  };

  it.each(Object.entries(WANT))("verdict %s → %s", (verdict, cls) => {
    const r: AdminDiceReport = { ...FX.dice(), verdict: verdict as Verdict };
    const built = TAB_BUILDERS.dice(r as never);
    const el = host();
    el.append(...built.cards);
    built.after();
    const badge = el.querySelector(".verdict-badge .badge");
    expect(badge?.classList.contains(cls)).toBe(true);
    for (const c of built.cleanups) c();
  });

  it("the expected overlay has 11 markers", () => {
    const built = TAB_BUILDERS.dice(FX.dice() as never);
    const el = host();
    el.append(...built.cards);
    built.after();
    expect(el.querySelectorAll("[data-widget=dice-sums] .expected .marker")).toHaveLength(11);
    for (const c of built.cleanups) c();
  });
});

const ALL: Array<[string, PageModule, string]> = [
  ["login", mountLogin, "#/login"],
  ["dashboard", mountDashboard, "#/"],
  ["analytics activity", mountAnalytics, "#/analytics/activity"],
  ["analytics games", mountAnalytics, "#/analytics/games"],
  ["analytics dice", mountAnalytics, "#/analytics/dice"],
  ["analytics wins", mountAnalytics, "#/analytics/wins"],
  ["analytics economy", mountAnalytics, "#/analytics/economy"],
  ["analytics bots", mountAnalytics, "#/analytics/bots"],
  ["users", mountUsers, "#/users"],
  ["user", mountUserDetail, "#/users/30"],
  ["rooms", mountRooms, "#/rooms"],
  ["games", mountGames, "#/games"],
  ["game", mountGameDetail, "#/games/1042"],
  ["audit", mountAudit, "#/audit"],
  ["system", mountSystem, "#/system"],
  ["not found", mountNotFound, "#/nope"],
];

describe("F-21 cleanup", () => {
  beforeEach(() => vi.useFakeTimers());

  it.each(ALL)("%s leaves no timers or window listeners", async (_name, mount, hash) => {
    const added = new Map<string, number>();
    const winAdd = vi.spyOn(window, "addEventListener");
    const winRemove = vi.spyOn(window, "removeEventListener");
    const docAdd = vi.spyOn(document, "addEventListener");
    const docRemove = vi.spyOn(document, "removeEventListener");
    const ctx = fakeCtx(hash, fakeApi());
    const el = host();
    const baseline = vi.getTimerCount();
    const stop = mount(el, ctx);
    await settle(1000);
    stop();
    ctx.abort();
    await flush();
    for (const [spy, sign] of [
      [winAdd, 1],
      [winRemove, -1],
      [docAdd, 1],
      [docRemove, -1],
    ] as const)
      for (const call of spy.mock.calls) added.set(String(call[0]), (added.get(String(call[0])) ?? 0) + sign);
    for (const [type, n] of added) expect(n, `listener ${type}`).toBeLessThanOrEqual(0);
    expect(vi.getTimerCount()).toBeLessThanOrEqual(baseline);
  });
});

describe("F-22 a11y smoke", () => {
  beforeEach(() => vi.useFakeTimers());

  it.each(ALL)("%s: clickables are native, charts are labelled images", async (_name, mount, hash) => {
    const el = host();
    const stop = mount(el, fakeCtx(hash, fakeApi()));
    await settle(1000);
    for (const n of el.querySelectorAll("[onclick], [role=button]"))
      expect(["BUTTON", "A", "INPUT"]).toContain(n.tagName);
    for (const svg of el.querySelectorAll(".chart-stage > svg")) {
      expect(svg.getAttribute("role")).toBe("img");
      expect(svg.getAttribute("aria-label")?.length).toBeGreaterThan(0);
    }
    for (const row of el.querySelectorAll("tr[data-href]")) expect(row.getAttribute("tabindex")).toBe("0");
    stop();
  });

  it("modals trap Tab", async () => {
    const el = host();
    const stop = mountUserDetail(el, fakeCtx("#/users/30", fakeApi()));
    await settle();
    el.querySelector<HTMLButtonElement>(".act-reset-nickname")!.click();
    await settle();
    const modal = document.querySelector<HTMLElement>(".modal")!;
    expect(modal.getAttribute("aria-modal")).toBe("true");
    const focusables = [...modal.querySelectorAll<HTMLElement>("button:not([disabled]), textarea")];
    focusables.at(-1)!.focus();
    modal.dispatchEvent(new KeyboardEvent("keydown", { key: "Tab", bubbles: true }));
    expect(modal.contains(document.activeElement)).toBe(true);
    stop();
  });
});
