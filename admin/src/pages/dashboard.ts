// Dashboard (docs/ADMIN-DESIGN.md §7.1 W1–W13, bento of §11.7). Polls /overview and /rooms/live every 15 s while
// visible; numbers count from their old value, charts redraw without replaying the draw-in.
import type { PageModule } from "../app/page.ts";
import { poll } from "../app/poll.ts";
import type { AdminLiveRooms, AdminOverview } from "../api/types.ts";
import { barChart } from "../charts/bar.ts";
import { lineChart } from "../charts/line.ts";
import { sparkline } from "../charts/sparkline.ts";
import { hbar100 } from "../charts/stacked.ts";
import { type Child, disposer, h, replace } from "../ui/dom.ts";
import { bytes, compact, dayLabel, duration, int, ms, relative } from "../ui/format.ts";
import { icon } from "../ui/icons.ts";
import { countUp, spotlight, staggerCards } from "../ui/motion.ts";
import { S } from "../ui/strings.ts";
import { badge, caps, kvList, livePulse, seatChip } from "../ui/components/basics.ts";
import { card, grid, statTile } from "../ui/components/card.ts";
import { chartCard } from "../ui/components/chart-card.ts";
import { emptyState, errorState, skeleton } from "../ui/components/states.ts";
import { table } from "../ui/components/table.ts";
import { auditTimeline, gameColumns, load } from "./shared.ts";

export const DASHBOARD_POLL_MS = 15_000;

function heroCard(): { el: HTMLElement; update(o: AdminOverview): void } {
  const value = h("div", { class: "hero-value num" }, "—");
  const spark = h("div", { class: "hero-spark" }, skeleton("tile"));
  const note = h("p", { class: "hero-note" });
  const c = card(
    { span: [3, 2], hero: true, widget: "W1", cls: "hero-online" },
    h("div", { class: "tile-top" }, caps(S.dashboard.onlineNow), livePulse(S.nav.live.toUpperCase())),
    value,
    h("p", { class: "hero-hint" }, S.dashboard.onlineHint),
    spark,
    note,
  );
  return {
    el: c.el,
    update(o) {
      value.classList.remove("swap");
      void value.offsetWidth;
      value.classList.add("swap");
      countUp(value, o.live.online_players, int);
      const pts = o.concurrency_24h;
      replace(
        spark,
        sparkline(
          pts.map((p) => p.online),
          spark.clientWidth || 260,
          64,
          "lagoon",
          "Online players, last 24 hours",
        ),
      );
      note.textContent = pts.length ? S.dashboard.sampling(relative(pts[0]?.at)) : S.dashboard.noSamples;
    },
  };
}

function tablesTile(): { el: HTMLElement; update(o: AdminOverview): void } {
  const t = statTile({ label: S.dashboard.tables, icon: "rooms", tone: "lagoon", widget: "W2" });
  return {
    el: t.el,
    update(o) {
      const mix = hbar100("Seats in play", [
        { key: "h", label: `${int(o.live.humans_seated)} humans`, color: "gold", value: o.live.humans_seated },
        { key: "b", label: `${int(o.live.bots_seated)} bots`, color: "lagoon", value: o.live.bots_seated },
      ]);
      t.update(o.live.rooms_playing, {
        sub: h("span", { class: "tile-sub" }, S.dashboard.tablesSub(int(o.live.rooms_open))),
      });
      const host = t.el.querySelector(".tile-spark");
      if (host) replace(host, mix.el);
    },
  };
}

function healthCard(): { el: HTMLElement; update(o: AdminOverview): void } {
  const c = card(
    { title: S.dashboard.health, subtitle: S.dashboard.healthSub, span: [4, 3], widget: "W9" },
    skeleton("lines", 6),
  );
  return {
    el: c.el,
    update(o) {
      const hl = o.health;
      const row = (ico: Parameters<typeof icon>[0], v: Child, warn = false): Child =>
        h("span", { class: `health-v${warn ? " warn" : ""}` }, icon(ico, 14), v);
      c.set(
        h(
          "div",
          { class: `health-status hs-${hl.status}` },
          h("span", { class: "health-orb", "aria-hidden": "true" }),
          badge(hl.status === "ok" ? "ok" : "degraded", { large: true }),
          h("span", { class: "muted" }, `up ${duration(hl.uptime_seconds)}`),
        ),
        kvList([
          ["DB ping", row("database", ms(hl.db_ping_ms), hl.db_ping_ms > 200)],
          ["Goroutines", row("pulse", int(hl.goroutines))],
          ["Heap", row("system", bytes(hl.heap_bytes))],
          ["Fallbacks · 24h", row("alert", int(hl.fallbacks_24h), hl.fallbacks_24h >= 5)],
          ["Abandoned · 24h", row("hourglass", int(hl.abandoned_24h), hl.abandoned_24h > 0)],
        ]),
      );
    },
  };
}

function liveTablesCard(): { el: HTMLElement; update(r: AdminLiveRooms | null, err?: unknown): void } {
  const c = card(
    {
      title: S.dashboard.liveTables,
      subtitle: S.dashboard.liveTablesSub,
      span: [5, 3],
      widget: "W10",
      actions: h("a", { class: "link-more", href: "#/rooms" }, S.dashboard.viewAll, icon("chevronRight", 14)),
    },
    skeleton("lines", 5),
  );
  return {
    el: c.el,
    update(r, err) {
      if (err) return c.set(errorState(err));
      const rooms = (r?.rooms ?? []).slice(0, 6);
      if (!rooms.length) return c.set(emptyState(S.dashboard.noLiveTables));
      c.set(
        h(
          "ul",
          { class: "mini-rooms" },
          rooms.map((room) =>
            h(
              "li",
              { class: `mini-room st-${room.status}` },
              h(
                "a",
                { class: "mini-room-head", href: `#/rooms?highlight=${room.number}` },
                h("span", { class: "mono room-no" }, room.number),
                badge(room.status),
                room.has_password ? icon("lock", 13, "muted") : null,
                h(
                  "span",
                  { class: "muted mini-room-round" },
                  room.game ? S.rooms.round(room.game.round) : S.rooms.lobby,
                ),
              ),
              h(
                "div",
                { class: "mini-seats" },
                room.seats.map((st) => seatChip(st, { current: room.game?.current_seat === st.seat })),
              ),
            ),
          ),
        ),
      );
    },
  };
}

export const mountDashboard: PageModule = (el, ctx) => {
  ctx.setCrumbs([{ label: S.dashboard.title }]);
  const d = disposer();
  const hero = heroCard();
  const tables = tablesTile();
  const seated = statTile({ label: S.dashboard.seated, icon: "users", tone: "gold", widget: "W3" });
  const finished = statTile({ label: S.dashboard.finished, icon: "trophy", tone: "gold", widget: "W4" });
  const newPlayers = statTile({ label: S.dashboard.newPlayers, icon: "user", tone: "ok", widget: "W5" });
  const started = statTile({ label: S.dashboard.started, icon: "dice", tone: "lagoon", widget: "W6" });
  const abandoned = statTile({ label: S.dashboard.abandoned, icon: "hourglass", tone: "warn", widget: "W7" });
  const perDay = chartCard({
    title: S.dashboard.gamesPerDay,
    subtitle: S.dashboard.gamesPerDaySub,
    span: [8, 3],
    widget: "W8",
    height: 236,
  });
  const health = healthCard();
  const live = liveTablesCard();
  const recent = card(
    {
      title: S.dashboard.recentGames,
      subtitle: S.dashboard.recentGamesSub,
      span: [7, 3],
      widget: "W11",
      actions: h("a", { class: "link-more", href: "#/games" }, S.dashboard.viewAll, icon("chevronRight", 14)),
    },
    skeleton("table", 6),
  );
  const newChart = chartCard({
    title: S.dashboard.newPlayersChart,
    subtitle: S.dashboard.newPlayersChartSub,
    span: [4, 3],
    widget: "W12",
    height: 200,
  });
  const totals = card(
    { title: S.dashboard.totals, subtitle: S.dashboard.totalsSub, span: [4, 3], widget: "W13a" },
    skeleton("lines", 5),
  );
  const activity = card(
    {
      title: S.dashboard.adminActivity,
      subtitle: S.dashboard.adminActivitySub,
      span: [4, 3],
      widget: "W13b",
      actions: h("a", { class: "link-more", href: "#/audit" }, S.dashboard.viewAll, icon("chevronRight", 14)),
    },
    skeleton("lines", 5),
  );
  perDay.loading();
  newChart.loading();

  const g = grid(
    "dashboard",
    hero.el,
    tables.el,
    seated.el,
    finished.el,
    newPlayers.el,
    started.el,
    abandoned.el,
    perDay.el,
    health.el,
    live.el,
    recent.el,
    newChart.el,
    totals.el,
    activity.el,
  );
  el.append(g);
  staggerCards(g);
  spotlight(g, d);

  function render(o: AdminOverview): void {
    hero.update(o);
    tables.update(o);
    seated.update(o.today.players_seated, {
      delta: { now: o.today.players_seated, prev: o.yesterday.players_seated, goodUp: true },
    });
    finished.update(o.today.games_finished, {
      delta: { now: o.today.games_finished, prev: o.yesterday.games_finished, goodUp: true },
    });
    newPlayers.update(o.today.new_users, {
      delta: { now: o.today.new_users, prev: o.yesterday.new_users, goodUp: true },
    });
    started.update(o.today.games_started, {
      delta: { now: o.today.games_started, prev: o.yesterday.games_started, goodUp: true },
    });
    abandoned.update(o.today.games_abandoned, {
      delta: { now: o.today.games_abandoned, prev: o.yesterday.games_abandoned, goodUp: false },
      danger: o.today.games_abandoned > 0,
    });
    const days = o.series_14d;
    const labels = days.map((x) => dayLabel(x.date));
    perDay.draw(
      (f, hidden) =>
        lineChart({
          ...f,
          label: `Games started per day over the last ${days.length} days, and how many of them have finished`,
          labels,
          highlight: days.length - 1,
          series: [
            {
              key: "started",
              label: "Started",
              color: "sea" as const,
              values: days.map((x) => x.games_started),
              area: true,
            },
            {
              key: "finished",
              label: "Of those, finished",
              color: "gold" as const,
              values: days.map((x) => x.games_finished),
              area: true,
            },
          ].filter((se) => !hidden.has(se.key)),
        }),
      [
        { key: "started", label: "Started", color: "sea" },
        { key: "finished", label: "Of those, finished", color: "gold" },
      ],
    );
    newChart.draw((f) =>
      barChart({
        ...f,
        label: `New players per day over the last ${days.length} days`,
        categories: labels,
        highlight: days.length - 1,
        series: [{ key: "new", label: "New players", color: "ok", values: days.map((x) => x.new_users) }],
      }),
    );
    health.update(o);
    recent.set(
      table({
        caption: S.dashboard.recentGames,
        columns: gameColumns(true),
        rows: o.recent_games.slice(0, 8),
        href: (row) => `#/games/${row.id}`,
        empty: emptyState(S.dashboard.noGames),
      }),
    );
    totals.set(
      h(
        "div",
        { class: "totals" },
        [
          ["Players", o.totals.users, "users", "gold"],
          ["Banned", o.totals.banned_users, "ban", "danger"],
          ["Games finished", o.totals.games_finished, "trophy", "gold"],
          ["Games abandoned", o.totals.games_abandoned, "hourglass", "warn"],
          ["Moves played", o.totals.actions, "pulse", "lagoon"],
        ].map(([label, v, ico, tone]) => {
          const num = h("span", { class: "total-v num" }, "0");
          countUp(num, v as number, compact);
          return h(
            "div",
            { class: "total" },
            h("span", { class: `tile-icon t-${tone}` }, icon(ico as Parameters<typeof icon>[0], 15)),
            h("span", { class: "total-l" }, label as string),
            num,
          );
        }),
      ),
    );
    activity.set(
      o.recent_audit.length ? auditTimeline(o.recent_audit.slice(0, 6), false) : emptyState(S.dashboard.noAudit),
    );
  }

  function fail(err: unknown, retry: () => void): void {
    for (const c of [recent, totals, activity]) c.set(errorState(err, retry));
    health.el.querySelector(".card-body")?.replaceChildren(errorState(err, retry));
    perDay.error(err, retry);
    newChart.error(err, retry);
  }

  async function refresh(): Promise<void> {
    await Promise.all([
      load(
        () => ctx.api.overview({ signal: ctx.signal, onCached: (v) => render(v as AdminOverview) }),
        (o) => {
          render(o);
          ctx.markLive(new Date());
        },
        (e) => fail(e, () => p.now()),
      ),
      load(
        () => ctx.api.liveRooms({ signal: ctx.signal }),
        (r) => live.update(r),
        (e) => live.update(null, e),
      ),
    ]);
  }

  const p = poll(refresh, DASHBOARD_POLL_MS);
  void refresh();
  return () => {
    p.stop();
    perDay.dispose();
    newChart.dispose();
    d.dispose();
  };
};
