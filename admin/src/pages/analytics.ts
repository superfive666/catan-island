// Analytics (docs/ADMIN-DESIGN.md §7.2, §11.7): a sticky sub-header (tabs, range picker, "as of · cached", refresh)
// over one report per tab. The range lives in the URL (`?from&to`), so links and refreshes keep it.
import type { PageModule } from "../app/page.ts";
import { ANALYTICS_TABS, type AnalyticsTab, buildHash } from "../app/router.ts";
import type { ReportByName, ReportName } from "../api/types.ts";
import { disposer, h, replace } from "../ui/dom.ts";
import { clock, duration } from "../ui/format.ts";
import { spotlight, staggerCards } from "../ui/motion.ts";
import { S } from "../ui/strings.ts";
import { button, setBusy } from "../ui/components/basics.ts";
import { grid } from "../ui/components/card.ts";
import { tabs } from "../ui/components/inputs.ts";
import { type DayRange, rangeFromQuery, rangePicker } from "../ui/components/range-picker.ts";
import { errorState } from "../ui/components/states.ts";
import { TAB_BUILDERS, tabSkeleton } from "./analytics-tabs.ts";
import { load } from "./shared.ts";

/** The API report behind each tab (`bots` → `actors`). */
export const REPORT_OF: Record<AnalyticsTab, ReportName> = {
  activity: "activity",
  games: "games",
  dice: "dice",
  wins: "wins",
  economy: "economy",
  bots: "actors",
};

export const mountAnalytics: PageModule = (el, ctx) => {
  const tab = (ctx.route.params.tab ?? "activity") as AnalyticsTab;
  const report = REPORT_OF[tab];
  ctx.setCrumbs([{ label: S.analytics.title, href: "#/analytics/activity" }, { label: S.analytics.tabs[tab] }]);
  const d = disposer();
  let range: DayRange = rangeFromQuery(ctx.route.query);
  let cleanups: Array<() => void> = [];

  const asOf = h("span", { class: "as-of num" });
  const refreshBtn = button({
    label: S.analytics.refresh,
    icon: "refresh",
    size: "sm",
    variant: "ghost",
    iconOnly: true,
  });
  const tabsEl = h("div", { class: "tabs-host" });
  const picker = rangePicker({
    value: range,
    onChange: (r) => {
      range = r;
      ctx.setQuery({ from: r.from, to: r.to });
      paintTabs();
      void fetchReport();
    },
  });
  const body = grid(`analytics a-${tab}`);
  el.append(
    h("div", { class: "subhead" }, tabsEl, h("div", { class: "subhead-right" }, picker.el, asOf, refreshBtn)),
    body,
  );
  spotlight(body, d);

  function paintTabs(): void {
    replace(
      tabsEl,
      tabs({
        label: S.analytics.title,
        active: tab,
        items: ANALYTICS_TABS.map((t) => ({
          key: t,
          label: S.analytics.tabs[t],
          href: buildHash(`/analytics/${t}`, { from: range.from, to: range.to }),
        })),
      }),
    );
  }

  function dropCards(): void {
    for (const fn of cleanups) fn();
    cleanups = [];
  }

  function show(data: ReportByName[ReportName]): void {
    dropCards();
    const built = TAB_BUILDERS[tab](data as never);
    cleanups = built.cleanups;
    replace(body, built.cards);
    staggerCards(body);
    built.after();
    asOf.textContent = S.analytics.asOf(clock(new Date(data.generated_at)), duration(data.cache_age_seconds));
    asOf.title = `Range ${data.range.from} → ${data.range.to} (${data.range.days} days)`;
  }

  async function fetchReport(): Promise<void> {
    dropCards();
    replace(body, tabSkeleton(tab));
    staggerCards(body);
    asOf.textContent = S.states.loading;
    setBusy(refreshBtn, true);
    await load(
      () => ctx.api.report(report, range, { signal: ctx.signal }),
      (data) => show(data),
      (e) => {
        replace(
          body,
          h(
            "div",
            { class: "col-12 card state-card" },
            errorState(e, () => void fetchReport()),
          ),
        );
        asOf.textContent = "";
      },
    );
    setBusy(refreshBtn, false);
  }

  refreshBtn.addEventListener("click", () => {
    ctx.api.clearCache();
    void fetchReport();
  });
  paintTabs();
  void fetchReport();
  return () => {
    dropCards();
    d.dispose();
  };
};
