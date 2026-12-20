// Game detail (docs/ADMIN-DESIGN.md §7.4, §11.7): header hero, one card per seat (VP only once the game is over,
// otherwise public VP), dice sums and action types. No hidden information is ever requested or shown.
import { ApiError } from "../api/client.ts";
import type { AdminGameDetail, AdminGameSeat } from "../api/types.ts";
import type { PageModule } from "../app/page.ts";
import { barChart } from "../charts/bar.ts";
import { hbar100 } from "../charts/stacked.ts";
import { ACTOR_COLORS } from "../charts/core.ts";
import { h, replace } from "../ui/dom.ts";
import { dateTime, duration, int } from "../ui/format.ts";
import { icon } from "../ui/icons.ts";
import { staggerCards } from "../ui/motion.ts";
import { S } from "../ui/strings.ts";
import { badge, caps, seatChip } from "../ui/components/basics.ts";
import { card } from "../ui/components/card.ts";
import { chartCard } from "../ui/components/chart-card.ts";
import { emptyState, errorState, skeleton } from "../ui/components/states.ts";
import { ACTORS, load, winnerCell } from "./shared.ts";

function seatCard(g: AdminGameDetail, st: AdminGameSeat): HTMLElement {
  const showVp = st.vp !== null;
  const awards = [
    g.awards.longest_route_seat === st.seat
      ? h("span", { class: "badge b-gold" }, icon("route", 12), S.games.longestRoute)
      : null,
    g.awards.largest_army_seat === st.seat
      ? h("span", { class: "badge b-danger" }, icon("sword", 12), S.games.largestArmy)
      : null,
  ];
  const mix = hbar100(
    "Moves by actor",
    ACTORS.map((a) => ({ key: a, label: S.actors[a], color: ACTOR_COLORS[a], value: st.actions[a] })),
  );
  return card(
    { span: [3, 3], cls: `seat-card seat-band-${st.seat % 4}${g.winner?.seat === st.seat ? " is-winner" : ""}` },
    h("div", { class: "seat-card-head" }, seatChip(st, { link: true }), badge(st.outcome)),
    h(
      "div",
      { class: "seat-vp" },
      h("span", { class: "vp-big num" }, String(showVp ? st.vp : st.public_vp)),
      h("span", { class: "vp-cap" }, showVp ? "VP" : `VP · ${S.games.vpPublic}`),
      g.winner?.seat === st.seat ? icon("crown", 18, "crown") : null,
    ),
    h("div", { class: "seat-awards" }, awards),
    h(
      "dl",
      { class: "kv kv-inline" },
      [
        [S.games.turn, `#${st.turn_position}`],
        [S.games.knights, int(st.knights_played)],
        [S.games.route, int(st.route_length)],
      ].map(([k, v]) => h("div", { class: "kv-row" }, h("dt", null, k ?? ""), h("dd", { class: "num" }, v ?? ""))),
    ),
    mix.el,
  ).el;
}

export const mountGameDetail: PageModule = (el, ctx) => {
  const id = ctx.route.params.id ?? "";
  ctx.setCrumbs([{ label: S.games.title, href: "#/games" }, { label: `#${id}` }]);
  const root = h(
    "div",
    { class: "bento game-detail" },
    card({ span: [12, 2] }, skeleton("hero")).el,
    [0, 1, 2, 3].map(() => card({ span: [3, 3] }, skeleton("lines", 4)).el),
  );
  el.append(root);
  const charts: Array<ReturnType<typeof chartCard>> = [];

  function render(g: AdminGameDetail): void {
    ctx.setCrumbs([{ label: S.games.title, href: "#/games" }, { label: `Room ${g.room_number} · #${g.id}` }]);
    const hero = card(
      { span: [12, 2], hero: true, cls: "game-hero" },
      h(
        "div",
        { class: "game-hero-row" },
        h(
          "div",
          null,
          caps("Room"),
          h("h1", { class: "game-room mono" }, g.room_number),
          h(
            "div",
            { class: "profile-badges" },
            badge(g.status, { pill: true }),
            h("span", { class: "muted mono" }, `game #${g.id} · ${g.phase.replace(/_/g, " ")}`),
          ),
        ),
        h(
          "dl",
          { class: "hero-facts" },
          [
            ["Started", dateTime(g.started_at)],
            ["Finished", dateTime(g.finished_at)],
            ["Duration", duration(g.duration_seconds)],
            ["Rounds", `${int(g.rounds)} / ${int(g.max_rounds)}`],
            ["Moves", int(g.actions)],
            ["Table", `${g.humans} human${g.humans === 1 ? "" : "s"} · ${g.bots} bot${g.bots === 1 ? "" : "s"}`],
          ].map(([k, v]) => h("div", { class: "fact" }, h("dt", null, k ?? ""), h("dd", { class: "num" }, v ?? ""))),
        ),
        h(
          "div",
          { class: "hero-winner" },
          caps(S.games.cols.winner),
          g.winner ? winnerCell(g.winner) : h("span", { class: "muted" }, g.status === "playing" ? "In progress" : "—"),
        ),
      ),
    );
    charts.forEach((c) => c.dispose());
    charts.length = 0;
    const dice = chartCard({
      title: S.games.dice,
      subtitle: `${S.games.diceSub} · ${int(g.dice.rolls)} rolls`,
      span: [6, 3],
      height: 200,
    });
    const types = Object.entries(g.action_types).sort((a, b) => b[1] - a[1]);
    const kinds = chartCard({
      title: S.games.actionTypes,
      subtitle: S.games.actionTypesSub,
      span: [6, 3],
      height: 200,
    });
    charts.push(dice, kinds);
    const seats = g.seats.map((st) => seatCard(g, st));
    replace(
      root,
      hero.el,
      seats.length ? seats : card({ span: [12, 2] }, emptyState("No seats recorded.")).el,
      dice.el,
      kinds.el,
    );
    staggerCards(root);
    const seven = 5;
    dice.draw((f) =>
      barChart({
        ...f,
        label: `Dice sums in this game, ${g.dice.rolls} rolls`,
        categories: Array.from({ length: 11 }, (_, i) => String(i + 2)),
        categoryTitle: "Sum",
        highlight: seven,
        glow: seven,
        series: [{ key: "n", label: "Rolls", color: "gold", values: g.dice.sums }],
      }),
    );
    kinds.draw((f) =>
      barChart({
        ...f,
        label: "Moves in this game by type",
        categories: types.map(([t]) => t.replace(/_/g, " ")),
        series: [{ key: "n", label: "Moves", color: "lagoon", values: types.map(([, n]) => n) }],
      }),
    );
  }

  void load(
    () => ctx.api.game(id, { signal: ctx.signal }),
    render,
    (e) => {
      const nf = e instanceof ApiError && e.status === 404;
      replace(
        root,
        card(
          { span: [12] },
          nf
            ? emptyState(
                "No game with this id.",
                `#${id} does not exist.`,
                h("a", { class: "btn btn-secondary", href: "#/games" }, S.games.title),
              )
            : errorState(e),
        ).el,
      );
    },
  );
  return () => charts.forEach((c) => c.dispose());
};
