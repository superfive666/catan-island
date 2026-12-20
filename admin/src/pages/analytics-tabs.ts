// The six analytics reports as bento layouts (docs/ADMIN-DESIGN.md §7.2 R1–R6, §11.7). Each builder returns its
// cards, a hook to draw charts once the cards are in the DOM (so widths are real and the draw-in plays), and cleanups.
import type { AnalyticsTab } from "../app/router.ts";
import type {
  AdminActivityReport,
  AdminActorsReport,
  AdminDiceReport,
  AdminEconomyReport,
  AdminGamesReport,
  AdminWinsReport,
  Resource,
} from "../api/types.ts";
import { barChart } from "../charts/bar.ts";
import { ACTOR_COLORS, type ColorKey, RESOURCE_COLORS } from "../charts/core.ts";
import { donut } from "../charts/donut.ts";
import { gauge } from "../charts/gauge.ts";
import { lineChart } from "../charts/line.ts";
import { matrix } from "../charts/matrix.ts";
import { clean } from "../charts/scale.ts";
import { hbar100, stackedBars } from "../charts/stacked.ts";
import { type Child, h } from "../ui/dom.ts";
import { compact, dateTime, dayLabel, duration, fixed, int, pct, relative } from "../ui/format.ts";
import type { IconName } from "../ui/icons.ts";
import { icon } from "../ui/icons.ts";
import { S } from "../ui/strings.ts";
import { avatar, badge, caps } from "../ui/components/basics.ts";
import { card, statTile } from "../ui/components/card.ts";
import { type ChartCardOptions, type LegendItem, type Renderer, chartCard } from "../ui/components/chart-card.ts";
import { type SkeletonKind, emptyState, skeleton } from "../ui/components/states.ts";
import { rateBar, table } from "../ui/components/table.ts";
import { ACTORS, actorLegend, roomLink } from "./shared.ts";

export interface Built {
  cards: HTMLElement[];
  /** Runs after the cards are attached. */
  after: () => void;
  cleanups: Array<() => void>;
}

const RESOURCES: Resource[] = ["brick", "lumber", "wool", "grain", "ore"];
const ROW_H: Record<number, number> = { 2: 110, 3: 196, 4: 290 };

/** Collects cards, deferred draws and cleanups for one tab. */
class Kit {
  readonly cards: HTMLElement[] = [];
  private readonly draws: Array<() => void> = [];
  readonly cleanups: Array<() => void> = [];
  truncated: number | null = null;

  tile(
    label: string,
    ico: IconName,
    tone: string,
    span: [number, number],
    value: number,
    opts: { format?: (v: number) => string; sub?: Child; danger?: boolean; hint?: string } = {},
  ): void {
    const t = statTile({ label, icon: ico, tone, span, format: opts.format, hint: opts.hint });
    this.cards.push(t.el);
    this.draws.push(() => t.update(value, { sub: opts.sub, danger: opts.danger }));
  }

  chart(o: ChartCardOptions & { rows: number }, render: Renderer, legend: LegendItem[] = [], note?: Child): void {
    const c = chartCard({ ...o, height: o.height ?? ROW_H[o.rows] ?? 196 });
    this.cards.push(c.el);
    this.cleanups.push(() => c.dispose());
    const truncated = this.truncated;
    this.draws.push(() => c.draw(render, legend, { truncated, note }));
  }

  add(el: HTMLElement, after?: () => void): void {
    this.cards.push(el);
    if (after) this.draws.push(after);
  }

  built(): Built {
    return { cards: this.cards, cleanups: this.cleanups, after: () => this.draws.forEach((fn) => fn()) };
  }
}

const sub = (text: string): HTMLElement => h("span", { class: "tile-sub" }, text);
const resLabels = (): string[] => RESOURCES.map((r) => S.resources[r]);
const resColors = (): ColorKey[] => RESOURCES.map((r) => RESOURCE_COLORS[r]);

/** Resource bars: one bar per resource, each in its resource colour. */
function resourceBars(label: string, values: number[]): Renderer {
  return (f) =>
    barChart({
      ...f,
      label,
      categories: resLabels(),
      series: [{ key: "n", label: "Count", color: "gold", values }],
      colorsByCategory: resColors(),
    });
}

// ── R1 Activity ──────────────────────────────────────────────────────────────────────────────────────────────────
function activity(r: AdminActivityReport): Built {
  const k = new Kit();
  const t = r.totals;
  k.tile("New players", "user", "ok", [2, 1], t.new_users);
  k.tile("Players seated", "users", "gold", [2, 1], t.players_seated, {
    hint: "Distinct humans who took a seat; lobby leavers are not counted",
  });
  k.tile("Rooms created", "rooms", "lagoon", [2, 1], t.rooms_created);
  k.tile("Games started", "dice", "lagoon", [2, 1], t.games_started);
  k.tile("Games finished", "trophy", "gold", [2, 1], t.games_finished);
  k.tile("Abandoned", "hourglass", "warn", [2, 1], t.games_abandoned, { danger: t.games_abandoned > 0 });
  const labels = r.days.map((d) => dayLabel(d.date));
  const last = r.days.length - 1;
  k.chart(
    {
      title: "New players vs players seated",
      subtitle: "Per local day · seated = distinct humans who sat down",
      span: [12, 3],
      rows: 3,
    },
    (f, hidden) =>
      lineChart({
        ...f,
        label: `New players and players seated per day, ${r.range.days} days`,
        labels,
        highlight: last,
        series: [
          {
            key: "seated",
            label: "Players seated",
            color: "lagoon" as const,
            values: r.days.map((d) => d.players_seated),
            area: true,
          },
          { key: "new", label: "New players", color: "gold" as const, values: r.days.map((d) => d.new_users) },
        ].filter((s) => !hidden.has(s.key)),
      }),
    [
      { key: "seated", label: "Players seated", color: "lagoon" },
      { key: "new", label: "New players", color: "gold" },
    ],
  );
  const games: Array<{ key: string; label: string; color: ColorKey; values: number[] }> = [
    { key: "finished", label: "Finished", color: "gold", values: r.days.map((d) => d.games_finished) },
    { key: "abandoned", label: "Abandoned", color: "warn", values: r.days.map((d) => d.games_abandoned) },
    { key: "playing", label: "Still playing", color: "lagoon", values: r.days.map((d) => d.games_playing) },
  ];
  k.chart(
    {
      title: "Rooms and games",
      subtitle: "Games by start day and outcome · line = rooms created",
      span: [8, 3],
      rows: 3,
    },
    (f, hidden) =>
      stackedBars({
        ...f,
        label: "Games per day stacked by outcome, with rooms created as a line",
        categories: labels,
        highlight: last,
        series: games.filter((s) => !hidden.has(s.key)),
        line: hidden.has("rooms")
          ? undefined
          : { key: "rooms", label: "Rooms created", color: "violet", values: r.days.map((d) => d.rooms_created) },
      }),
    [
      ...games.map(({ key, label, color }) => ({ key, label, color })),
      { key: "rooms", label: "Rooms created", color: "violet" },
    ],
  );
  const firstTimers = Math.max(0, t.players_seated - t.returning_players);
  k.chart(
    { title: "Returning players", subtitle: "Seated players who joined before this range", span: [4, 3], rows: 3 },
    (f) =>
      donut({
        ...f,
        label: `${t.returning_players} of ${t.players_seated} seated players were returning`,
        segments: [
          { key: "ret", label: "Returning", color: "gold", value: t.returning_players },
          { key: "new", label: "New in range", color: "lagoon", value: firstTimers },
        ],
        centerValue: t.players_seated ? pct(t.returning_players / t.players_seated, 0) : "—",
        centerCaption: "returning",
      }),
    [
      { key: "ret", label: "Returning", color: "gold", fixed: true },
      { key: "new", label: "New in range", color: "lagoon", fixed: true },
    ],
  );
  const pts = r.concurrency.points;
  k.chart(
    {
      title: "Concurrency",
      subtitle: r.concurrency.sampling_since
        ? `5-minute samples · peak per bucket · since ${dateTime(r.concurrency.sampling_since)}`
        : "No samples yet: history starts with the first 5-minute sample",
      span: [12, 3],
      rows: 3,
    },
    (f, hidden) =>
      lineChart({
        ...f,
        label: "Players online and tables playing over time",
        labels: pts.map((p) => dateTime(p.at)),
        series: [
          { key: "online", label: "Online", color: "lagoon" as const, values: pts.map((p) => p.online), area: true },
          { key: "playing", label: "Tables playing", color: "gold" as const, values: pts.map((p) => p.rooms_playing) },
          {
            key: "open",
            label: "Open rooms",
            color: "info" as const,
            values: pts.map((p) => p.rooms_open),
            dashed: true,
          },
        ].filter((s) => !hidden.has(s.key)),
      }),
    [
      { key: "online", label: "Online", color: "lagoon" },
      { key: "playing", label: "Tables playing", color: "gold" },
      { key: "open", label: "Open rooms", color: "info" },
    ],
  );
  return k.built();
}

// ── R2 Games ─────────────────────────────────────────────────────────────────────────────────────────────────────
function games(r: AdminGamesReport): Built {
  const k = new Kit();
  k.truncated = r.truncated ? r.scanned : null;
  const o = r.outcomes;
  const total = o.finished + o.abandoned + o.playing;
  k.chart(
    { title: "Outcomes", subtitle: "Games started in range", span: [4, 3], rows: 3 },
    (f) =>
      donut({
        ...f,
        label: `${total} games: ${o.finished} finished, ${o.abandoned} abandoned, ${o.playing} playing`,
        segments: [
          { key: "finished", label: "Finished", color: "gold", value: o.finished },
          { key: "abandoned", label: "Abandoned", color: "warn", value: o.abandoned },
          { key: "playing", label: "Playing", color: "lagoon", value: o.playing },
        ],
        centerValue: compact(total),
        centerCaption: "games",
      }),
    [
      { key: "finished", label: "Finished", color: "gold", fixed: true },
      { key: "abandoned", label: "Abandoned", color: "warn", fixed: true },
      { key: "playing", label: "Playing", color: "lagoon", fixed: true },
    ],
  );
  const du = r.duration;
  k.chart(
    { title: "Game length", subtitle: "Finished games · wall-clock minutes", span: [8, 3], rows: 3 },
    (f) =>
      barChart({
        ...f,
        label: `Duration histogram; median ${duration(du.median_seconds)}`,
        categories: du.buckets.map((b) => b.label),
        categoryTitle: "Length",
        series: [{ key: "n", label: "Games", color: "gold", values: du.buckets.map((b) => b.count) }],
      }),
    [],
    h(
      "div",
      { class: "chart-stats" },
      [
        ["Median", duration(du.median_seconds)],
        ["p90", duration(du.p90_seconds)],
        ["Mean", duration(du.mean_seconds)],
      ].map(([l, v]) => h("span", { class: "chart-stat" }, caps(l ?? ""), h("b", { class: "num" }, v ?? ""))),
    ),
  );
  const ro = r.rounds;
  k.chart(
    { title: "Rounds", subtitle: "Finished games · rounds played", span: [6, 3], rows: 3 },
    (f) =>
      barChart({
        ...f,
        label: `Rounds histogram; median ${fixed(ro.median, 0)}`,
        categories: ro.buckets.map((b) => b.label),
        categoryTitle: "Rounds",
        series: [{ key: "n", label: "Games", color: "lagoon", values: ro.buckets.map((b) => b.count) }],
      }),
    [],
    h(
      "div",
      { class: "chart-stats" },
      h("span", { class: "chart-stat" }, caps("Median"), h("b", { class: "num" }, fixed(ro.median, 0))),
      h("span", { class: "chart-stat" }, caps("Mean"), h("b", { class: "num" }, fixed(ro.mean, 1))),
    ),
  );
  const er = r.end_reasons;
  k.chart(
    { title: "End reason", subtitle: "Finished games", span: [3, 3], rows: 3 },
    (f) =>
      donut({
        ...f,
        label: `${er.victory} by victory points, ${er.round_cap} by the round cap`,
        segments: [
          { key: "v", label: "Victory", color: "gold", value: er.victory },
          { key: "c", label: "Round cap", color: "violet", value: er.round_cap },
        ],
        centerValue: compact(er.victory + er.round_cap),
        centerCaption: "finished",
      }),
    [
      { key: "v", label: "Victory", color: "gold", fixed: true },
      { key: "c", label: "Round cap", color: "violet", fixed: true },
    ],
  );
  const size = hbar100(
    "Table size",
    r.table_size.map((t, i) => ({
      key: String(t.players),
      label: `${t.players} players`,
      color: i ? "gold" : "lagoon",
      value: t.count,
    })),
  );
  k.chart(
    { title: "Tables", subtitle: "Humans per game · table size below", span: [3, 3], rows: 3, height: 140 },
    (f) =>
      barChart({
        ...f,
        label: "Games by number of human players",
        categories: r.humans_per_game.map((x) => String(x.humans)),
        categoryTitle: "Humans:",
        series: [{ key: "n", label: "Games", color: "gold", values: r.humans_per_game.map((x) => x.count) }],
      }),
    [],
    size.el,
  );
  k.chart(
    { title: "Max-rounds setting", subtitle: "Rooms' round cap, top 6 values", span: [6, 2], rows: 2, height: 120 },
    (f) =>
      barChart({
        ...f,
        label: "Games by max-rounds setting",
        categories: r.max_rounds_setting.map((x) => String(x.max_rounds)),
        categoryTitle: "Cap",
        series: [{ key: "n", label: "Games", color: "violet", values: r.max_rounds_setting.map((x) => x.count) }],
      }),
  );
  const lv = r.leavers;
  k.tile("Leavers", "door", "warn", [3, 2], lv.rate, {
    format: (v) => pct(v),
    sub: sub(`${int(lv.left_game)} of ${int(lv.human_seats)} human seats left mid-game`),
  });
  k.tile("Average length", "clock", "lagoon", [3, 2], clean(du.mean_seconds), {
    format: (v) => (du.mean_seconds === null ? "—" : duration(v)),
    sub: sub(`median ${duration(du.median_seconds)}`),
  });
  return k.built();
}

// ── R3 Dice ──────────────────────────────────────────────────────────────────────────────────────────────────────
export function verdictSentence(r: AdminDiceReport): string {
  const n = int(r.rolls);
  const cs = r.chi_square;
  const worst =
    cs.sums.statistic / cs.sums.critical_05 >= cs.faces.statistic / cs.faces.critical_05 ? cs.sums : cs.faces;
  switch (r.verdict) {
    case "insufficient_data":
      return S.dice.insufficient(n);
    case "suspicious":
      return S.dice.suspicious(n, fixed(worst.statistic, 1), fixed(worst.critical_01, 1));
    case "watch":
      return S.dice.watch(n, fixed(worst.statistic, 1), fixed(worst.critical_05, 1));
    default:
      return S.dice.ok(n, fixed(cs.sums.statistic, 1), fixed(cs.sums.critical_05, 1));
  }
}

/** Verdict → gauge colour. */
const VERDICT_COLOR: Record<AdminDiceReport["verdict"], ColorKey> = {
  ok: "ok",
  watch: "warn",
  suspicious: "danger",
  insufficient_data: "mist",
};

function verdictCard(r: AdminDiceReport): HTMLElement {
  const cs = r.chi_square;
  const color = VERDICT_COLOR[r.verdict];
  const g = (title: string, c: typeof cs.sums): HTMLElement =>
    h(
      "figure",
      { class: "gauge-fig" },
      gauge({
        label: `${title}: χ² ${fixed(c.statistic, 2)} with ${c.df} degrees of freedom`,
        value: c.statistic,
        color,
        marks: [
          { at: c.critical_05, label: "5%" },
          { at: c.critical_01, label: "1%" },
        ],
      }),
      h("figcaption", null, title, h("span", { class: "muted" }, ` · df ${c.df}`)),
    );
  return card(
    {
      title: "Fairness verdict",
      subtitle: "χ² goodness of fit vs fair dice",
      span: [4, 4],
      cls: `verdict v-${r.verdict}`,
      widget: "verdict",
    },
    h("div", { class: "verdict-badge" }, badge(r.verdict, { large: true, pill: true })),
    h("div", { class: "gauges" }, g("Sums", cs.sums), g("Faces", cs.faces)),
    h("p", { class: "verdict-text" }, verdictSentence(r)),
    r.skipped ? h("p", { class: "muted small" }, `${int(r.skipped)} unreadable rolls skipped`) : null,
  ).el;
}

function dice(r: AdminDiceReport): Built {
  const k = new Kit();
  k.truncated = r.truncated ? r.scanned : null;
  const seven = r.sums.findIndex((x) => x.sum === 7);
  k.chart(
    {
      title: "Dice sums",
      subtitle: `${int(r.rolls)} rolls · dotted = expected from fair dice`,
      span: [8, 4],
      rows: 4,
      widget: "dice-sums",
    },
    (f) =>
      barChart({
        ...f,
        label: `Distribution of ${r.rolls} dice sums against the fair expectation`,
        categories: r.sums.map((x) => String(x.sum)),
        categoryTitle: "Sum",
        series: [{ key: "obs", label: "Observed", color: "gold", values: r.sums.map((x) => x.observed) }],
        expected: r.sums.map((x) => x.expected),
        highlight: seven,
        glow: seven,
      }),
    [
      { key: "obs", label: "Observed", color: "gold", fixed: true },
      { key: "exp", label: "Expected", color: "foam", fixed: true },
    ],
  );
  k.add(verdictCard(r));
  k.chart(
    { title: "Faces", subtitle: "Each roll counts both dice", span: [6, 3], rows: 3, widget: "dice-faces" },
    (f) =>
      barChart({
        ...f,
        label: "Distribution of die faces against the fair expectation",
        categories: r.faces.map((x) => String(x.face)),
        categoryTitle: "Face",
        series: [{ key: "obs", label: "Observed", color: "lagoon", values: r.faces.map((x) => x.observed) }],
        expected: r.faces.map((x) => x.expected),
      }),
    [
      { key: "obs", label: "Observed", color: "lagoon", fixed: true },
      { key: "exp", label: "Expected", color: "foam", fixed: true },
    ],
  );
  const sv = r.sevens;
  k.tile("Sevens", "sun", "gold", [3, 3], sv.observed, {
    sub: h(
      "div",
      { class: "tile-rows" },
      h("span", null, caps("Expected"), h("b", { class: "num" }, fixed(sv.expected, 1))),
      h("span", null, caps("Rate"), h("b", { class: "num" }, pct(sv.rate)), h("span", { class: "muted" }, " vs 16.7%")),
    ),
  });
  const who = hbar100(
    "Who rolled",
    ACTORS.map((a) => ({ key: a, label: S.actors[a], color: ACTOR_COLORS[a], value: r.by_actor[a] })),
  );
  k.add(
    card(
      { title: "Who rolled", subtitle: "By actor", span: [3, 3] },
      who.empty ? emptyState(S.states.emptyRange) : who.el,
    ).el,
  );
  return k.built();
}

// ── R4 Wins ──────────────────────────────────────────────────────────────────────────────────────────────────────
function leaderboard(r: AdminWinsReport): HTMLElement {
  const rows = r.top_players.slice(0, 10);
  return card(
    { title: "Top players", subtitle: "Wins in range · ties: more games, then lower id", span: [5, 3] },
    rows.length
      ? h(
          "ol",
          { class: "leaders" },
          rows.map((p, i) =>
            h(
              "li",
              { class: `leader${i < 3 ? ` top-${i + 1}` : ""}` },
              h("span", { class: "leader-rank num" }, String(i + 1)),
              avatar(p.user_id, p.nickname),
              h("a", { class: "leader-name", href: `#/users/${p.user_id}` }, p.nickname),
              h("span", { class: "leader-wins num" }, `${int(p.wins)}W`),
              h("span", { class: "muted num leader-games" }, `${int(p.games)} games`),
              rateBar(p.win_rate, pct(p.win_rate, 0)),
            ),
          ),
        )
      : emptyState("No finished games with human winners in this range."),
  ).el;
}

function wins(r: AdminWinsReport): Built {
  const k = new Kit();
  k.truncated = r.truncated ? r.scanned : null;
  const wk = r.winner_kind;
  k.chart(
    {
      title: "Who wins",
      subtitle: `${int(r.finished_games)} finished games · winner's seat kind`,
      span: [4, 3],
      rows: 3,
    },
    (f) =>
      donut({
        ...f,
        label: `${wk.human} human wins and ${wk.bot} bot wins`,
        segments: [
          { key: "human", label: "Humans", color: "gold", value: wk.human },
          { key: "bot", label: "Bots", color: "lagoon", value: wk.bot },
        ],
        centerValue: wk.human + wk.bot ? pct(wk.human / (wk.human + wk.bot), 0) : "—",
        centerCaption: "human wins",
      }),
    [
      { key: "human", label: "Humans", color: "gold", fixed: true },
      { key: "bot", label: "Bots", color: "lagoon", fixed: true },
    ],
  );
  const rates = r.seat_win_rates;
  k.add(
    card(
      { title: "Seat win rates", subtitle: "Wins per seat of each kind", span: [4, 3] },
      h(
        "div",
        { class: "duo" },
        (["human", "bot"] as const).map((kind) =>
          h(
            "div",
            { class: `duo-item k-${kind}` },
            h(
              "span",
              { class: "duo-label" },
              icon(kind === "bot" ? "bot" : "user", 15),
              caps(kind === "bot" ? "Bot seats" : "Human seats"),
            ),
            h("span", { class: "duo-value num" }, pct(rates[kind])),
            rateBar(rates[kind], ""),
          ),
        ),
      ),
    ).el,
  );
  k.chart({ title: "Turn position", subtitle: "Win rate by place in the turn order", span: [4, 3], rows: 3 }, (f) =>
    barChart({
      ...f,
      label: "Win rate by turn position",
      categories: r.by_turn_position.map(
        (x) => `${x.position}${["st", "nd", "rd", "th"][Math.min(3, x.position - 1)] ?? "th"}`,
      ),
      categoryTitle: "Position",
      format: (v) => pct(v, 0),
      series: [{ key: "rate", label: "Win rate", color: "gold", values: r.by_turn_position.map((x) => x.rate) }],
    }),
  );
  const bh = r.by_humans;
  k.chart(
    {
      title: "Bots vs humans by table mix",
      subtitle: "Finished games grouped by humans at the table",
      span: [7, 3],
      rows: 3,
    },
    (f, hidden) =>
      barChart({
        ...f,
        label: "Human and bot wins by number of humans in the game",
        categories: bh.map((x) => `${x.humans} human${x.humans === 1 ? "" : "s"}`),
        series: [
          { key: "hw", label: "Human wins", color: "gold" as const, values: bh.map((x) => x.human_wins) },
          { key: "bw", label: "Bot wins", color: "lagoon" as const, values: bh.map((x) => x.bot_wins) },
        ].filter((s) => !hidden.has(s.key)),
      }),
    [
      { key: "hw", label: "Human wins", color: "gold" },
      { key: "bw", label: "Bot wins", color: "lagoon" },
    ],
  );
  k.add(leaderboard(r));
  k.tile("Round-cap wins", "hourglass", "violet", [3, 1], r.round_cap_wins);
  return k.built();
}

// ── R5 Economy ───────────────────────────────────────────────────────────────────────────────────────────────────
function funnel(r: AdminEconomyReport): HTMLElement {
  const t = r.player_trades;
  const steps: Array<[string, number, ColorKey]> = [
    ["Proposed", t.proposed, "gold"],
    ["Accepted", t.responses.accept, "ok"],
    ["Countered", t.responses.counter, "info"],
    ["Rejected", t.responses.reject, "warn"],
    ["Confirmed", t.confirmed, "lagoon"],
    ["Cancelled", t.cancelled, "mist"],
  ];
  const max = Math.max(1, ...steps.map((s) => s[1]));
  return card(
    { title: "Player trades", subtitle: `Offers between players · acceptance ${pct(t.acceptance_rate)}`, span: [8, 3] },
    t.proposed === 0 && t.cancelled === 0
      ? emptyState(S.states.emptyRange)
      : h(
          "ul",
          {
            class: "funnel",
            role: "img",
            "aria-label": `Trade funnel: ${steps.map(([l, v]) => `${l} ${v}`).join(", ")}`,
          },
          steps.map(([label, v, color], i) => {
            const bar = h("span", { class: `funnel-bar c-${color}` });
            bar.style.setProperty("--w", `${((v / max) * 100).toFixed(2)}%`);
            bar.style.setProperty("--delay", `${i * 60}ms`);
            return h(
              "li",
              { class: "funnel-row" },
              h("span", { class: "funnel-label" }, label),
              h("span", { class: "funnel-track" }, bar),
              h("span", { class: "num funnel-v" }, int(v)),
            );
          }),
        ),
  ).el;
}

function economy(r: AdminEconomyReport): Built {
  const k = new Kit();
  k.truncated = r.truncated ? r.scanned : null;
  const b = r.builds;
  k.tile("Roads built", "route", "lumber", [3, 1], b.roads, { sub: sub(`+${int(r.setup.roads)} placed in setup`) });
  k.tile("Settlements built", "rooms", "ok", [3, 1], b.settlements, {
    sub: sub(`+${int(r.setup.settlements)} placed in setup`),
  });
  k.tile("Cities built", "shield", "gold", [3, 1], b.cities);
  k.tile("Dev cards bought", "coins", "violet", [3, 1], b.dev_cards_bought);
  const m = r.bank_trades.matrix;
  k.chart(
    {
      title: "Bank trades",
      subtitle: `${int(r.bank_trades.total)} trades · rows give, columns get · rates not recorded`,
      span: [6, 4],
      rows: 4,
    },
    (f) =>
      matrix({
        ...f,
        label: "Bank trades by resource given and received",
        rows: resLabels(),
        cols: resLabels(),
        axisColors: resColors(),
        values: m,
        rowTitle: "Give",
        colTitle: "get",
      }),
  );
  k.chart(
    {
      title: "Discards",
      subtitle: `${int(r.discards.events)} discards on a 7 · cards per resource`,
      span: [6, 4],
      rows: 4,
    },
    resourceBars("Cards discarded per resource", r.discards.cards),
  );
  const dc = r.dev_cards_played;
  k.chart(
    { title: "Dev cards played", subtitle: "By card", span: [4, 3], rows: 3 },
    (f) =>
      donut({
        ...f,
        label: `Dev cards played: ${dc.knight} knights, ${dc.road_building} road building, ${dc.monopoly} monopoly, ${dc.invention} invention`,
        segments: [
          { key: "knight", label: "Knight", color: "danger", value: dc.knight },
          { key: "road", label: "Road building", color: "lumber", value: dc.road_building },
          { key: "mono", label: "Monopoly", color: "violet", value: dc.monopoly },
          { key: "inv", label: "Invention", color: "info", value: dc.invention },
        ],
        centerValue: compact(dc.knight + dc.road_building + dc.monopoly + dc.invention),
        centerCaption: "played",
      }),
    [
      { key: "knight", label: "Knight", color: "danger", fixed: true },
      { key: "road", label: "Road building", color: "lumber", fixed: true },
      { key: "mono", label: "Monopoly", color: "violet", fixed: true },
      { key: "inv", label: "Invention", color: "info", fixed: true },
    ],
  );
  k.add(funnel(r));
  k.chart(
    { title: "Monopoly picks", subtitle: "Resource named", span: [6, 3], rows: 3 },
    resourceBars("Monopoly picks per resource", r.monopoly),
  );
  k.chart(
    { title: "Invention picks", subtitle: "Each of the two picks counts", span: [6, 3], rows: 3 },
    resourceBars("Invention picks per resource", r.invention),
  );
  k.tile("Robber moves", "alert", "danger", [3, 1], r.robber_moves);
  if (r.skipped)
    k.tile("Skipped rows", "info", "mist", [3, 1], r.skipped, {
      hint: "Actions that did not decode or named an unknown resource",
    });
  return k.built();
}

// ── R6 Bots & pace ───────────────────────────────────────────────────────────────────────────────────────────────
function bots(r: AdminActorsReport): Built {
  const k = new Kit();
  const labels = r.days.map((d) => dayLabel(d.date));
  k.chart(
    { title: "Moves by actor", subtitle: "Per local day · who made each move", span: [12, 3], rows: 3 },
    (f, hidden) =>
      lineChart({
        ...f,
        label: "Stacked moves per day by human, bot, timeout and fallback",
        labels,
        stacked: true,
        highlight: r.days.length - 1,
        series: ACTORS.filter((a) => !hidden.has(a)).map((a) => ({
          key: a,
          label: S.actors[a],
          color: ACTOR_COLORS[a],
          values: r.days.map((d) => d[a]),
        })),
      }),
    actorLegend(),
  );
  const share = r.timeout_share;
  const mini = donut({
    width: 64,
    height: 64,
    thickness: 8,
    label: `Timeout share ${pct(share)}`,
    segments: [
      { key: "t", label: "Timeout", color: "warn", value: r.totals.timeout },
      { key: "h", label: "Human", color: "gold", value: r.totals.human },
    ],
  }).svg;
  k.tile("Timeout share", "clock", "warn", [3, 2], share, {
    format: (v) => pct(v),
    sub: h("div", { class: "tile-mini" }, mini, sub("of human-seat moves were made by the clock")),
  });
  k.tile("Watchdog fallbacks", "alert", "danger", [3, 2], r.totals.fallback, {
    danger: r.totals.fallback > 0,
    sub: sub(`${int(r.fallback_games.length)} games affected`),
  });
  k.tile("Seats", "users", "lagoon", [3, 2], r.seats.human + r.seats.bot, {
    sub: sub(
      `${int(r.seats.human)} human · ${int(r.seats.bot)} bot (${pct(r.seats.human + r.seats.bot ? r.seats.bot / (r.seats.human + r.seats.bot) : 0, 0)} bots)`,
    ),
  });
  k.tile("Moves per game", "pulse", "gold", [3, 2], r.actions_per_game, {
    format: (v) => fixed(v, 1),
    sub: sub(`${int(r.games)} games started in range`),
  });
  k.add(
    card(
      {
        title: "Games with fallbacks",
        subtitle: "Top 10 · the watchdog played a move for a stuck seat",
        span: [12, 3],
      },
      table({
        caption: "Games with fallbacks",
        columns: [
          {
            key: "game",
            label: "Game",
            cell: (g) => h("a", { class: "mono", href: `#/games/${g.game_id}` }, `#${g.game_id}`),
          },
          { key: "room", label: "Room", cell: (g) => roomLink(g.room_number, g.game_id) },
          {
            key: "started",
            label: "Started",
            cell: (g) => h("span", { title: dateTime(g.started_at) }, relative(g.started_at)),
          },
          {
            key: "n",
            label: "Fallbacks",
            num: true,
            cell: (g) => h("span", { class: "danger-text num" }, int(g.fallbacks)),
          },
        ],
        rows: r.fallback_games,
        href: (g) => `#/games/${g.game_id}`,
        empty: emptyState("No fallbacks in this range.", "The watchdog never had to step in."),
      }),
    ).el,
  );
  return k.built();
}

export const TAB_BUILDERS: { [K in AnalyticsTab]: (r: never) => Built } = {
  activity: activity as (r: never) => Built,
  games: games as (r: never) => Built,
  dice: dice as (r: never) => Built,
  wins: wins as (r: never) => Built,
  economy: economy as (r: never) => Built,
  bots: bots as (r: never) => Built,
};

const LAYOUTS: Record<AnalyticsTab, Array<[number, number, SkeletonKind]>> = {
  activity: [
    [2, 1, "tile"],
    [2, 1, "tile"],
    [2, 1, "tile"],
    [2, 1, "tile"],
    [2, 1, "tile"],
    [2, 1, "tile"],
    [12, 3, "chart"],
    [8, 3, "chart"],
    [4, 3, "donut"],
    [12, 3, "chart"],
  ],
  games: [
    [4, 3, "donut"],
    [8, 3, "chart"],
    [6, 3, "chart"],
    [3, 3, "donut"],
    [3, 3, "chart"],
    [6, 2, "chart"],
    [3, 2, "tile"],
    [3, 2, "tile"],
  ],
  dice: [
    [8, 4, "chart"],
    [4, 4, "donut"],
    [6, 3, "chart"],
    [3, 3, "tile"],
    [3, 3, "tile"],
  ],
  wins: [
    [4, 3, "donut"],
    [4, 3, "tile"],
    [4, 3, "chart"],
    [7, 3, "chart"],
    [5, 3, "lines"],
    [3, 1, "tile"],
  ],
  economy: [
    [3, 1, "tile"],
    [3, 1, "tile"],
    [3, 1, "tile"],
    [3, 1, "tile"],
    [6, 4, "chart"],
    [6, 4, "chart"],
    [4, 3, "donut"],
    [8, 3, "lines"],
    [6, 3, "chart"],
    [6, 3, "chart"],
  ],
  bots: [
    [12, 3, "chart"],
    [3, 2, "tile"],
    [3, 2, "tile"],
    [3, 2, "tile"],
    [3, 2, "tile"],
    [12, 3, "table"],
  ],
};

/** Placeholder cards in the tab's exact layout. */
export function tabSkeleton(tab: AnalyticsTab): HTMLElement[] {
  return LAYOUTS[tab].map(([c, r, kind]) => card({ span: [c, r], cls: "sk-card" }, skeleton(kind)).el);
}
