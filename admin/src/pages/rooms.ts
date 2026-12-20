// Live tables (docs/ADMIN-DESIGN.md §7.4, §11.7, ADMIN-UI-RESEARCH §6.4): summary strip and a grid of table cards
// with seat chips around a hex glyph, public VP bars and a client-side idle timer. Polls every 10 s; `?highlight=`
// scrolls to a card and flashes it once. Quarantine goes through a reason modal.
import { ApiError } from "../api/client.ts";
import type { AdminLiveRoom, AdminLiveRooms } from "../api/types.ts";
import type { PageModule } from "../app/page.ts";
import { poll } from "../app/poll.ts";
import { type Child, disposer, h, replace, s, setVars } from "../ui/dom.ts";
import { countdown, int } from "../ui/format.ts";
import { icon } from "../ui/icons.ts";
import { countUp, spotlight, staggerCards } from "../ui/motion.ts";
import { S } from "../ui/strings.ts";
import { badge, button, caps, seatChip } from "../ui/components/basics.ts";
import { card } from "../ui/components/card.ts";
import { actionModal } from "../ui/components/modal.ts";
import { emptyState, errorState, skeleton } from "../ui/components/states.ts";
import { toast } from "../ui/components/toast.ts";
import { load } from "./shared.ts";

export const ROOMS_POLL_MS = 10_000;
const VP_TARGET = 10;

function hexGlyph(status: string): SVGSVGElement {
  return s(
    "svg",
    { class: `table-hex th-${status}`, viewBox: "0 0 64 64", width: 64, height: 64, "aria-hidden": "true" },
    s("path", { class: "th-outer", d: "M32 4 56.2 18v28L32 60 7.8 46V18Z" }),
    s("path", { class: "th-inner", d: "M32 17 45 24.5v15L32 47 19 39.5v-15Z" }),
  );
}

function vpBars(room: AdminLiveRoom): Child {
  const g = room.game;
  if (!g) return null;
  return h(
    "div",
    { class: "vp-bars", "aria-label": `Public victory points: ${g.public_vp.join(", ")}` },
    g.public_vp.map((vp, i) => {
      const fill = h("span", { class: `vp-fill seat-bg-${i % 4}` });
      setVars(fill, { width: `${Math.min(100, (vp / VP_TARGET) * 100).toFixed(1)}%` });
      return h(
        "div",
        { class: "vp-row" },
        h("span", { class: `seat-dot seat-${i % 4}` }),
        h("span", { class: "vp-track" }, fill),
        h("span", { class: "num vp-n" }, String(vp)),
      );
    }),
  );
}

function roomCard(room: AdminLiveRoom, fetchedAt: number, onQuarantine: (r: AdminLiveRoom) => void): HTMLElement {
  const idle = h(
    "span",
    { class: "idle num", "data-idle": room.idle_seconds, "data-at": fetchedAt },
    countdown(room.idle_seconds),
  );
  const seats = [0, 1, 2, 3].map((i) => {
    const st = room.seats.find((x) => x.seat === i);
    if (st)
      return h(
        "div",
        { class: `seat-slot slot-${i}` },
        seatChip(st, { current: room.game?.current_seat === i, link: true }),
      );
    return h(
      "div",
      { class: `seat-slot slot-${i} empty` },
      i < room.max_players ? h("span", { class: "seat-chip open" }, S.rooms.emptySeat) : null,
    );
  });
  const c = card(
    { span: [4, 3], cls: `room-card st-${room.status}`, widget: "room" },
    h(
      "header",
      { class: "room-head" },
      h("span", { class: "room-no mono" }, room.number),
      badge(room.status, { pill: true }),
      room.has_password ? h("span", { class: "lock", title: S.rooms.locked }, icon("lock", 14)) : null,
      h(
        "span",
        { class: "room-idle", title: "Time since the last change" },
        icon("clock", 13),
        idle,
        ` ${S.rooms.idle}`,
      ),
    ),
    h("div", { class: "table-layout" }, seats, h("div", { class: "hex-slot" }, hexGlyph(room.status))),
    h(
      "footer",
      { class: "room-foot" },
      h(
        "div",
        { class: "room-meta" },
        room.game
          ? h(
              "span",
              null,
              h("b", null, room.game.phase.replace(/_/g, " ")),
              ` · ${S.rooms.round(room.game.round)} of ${room.max_rounds}`,
            )
          : h("span", null, S.rooms.lobby, ` · ${room.seats.length}/${room.max_players}`),
        room.owner
          ? h("a", { class: "muted", href: `#/users/${room.owner.user_id}` }, icon("crown", 12), room.owner.nickname)
          : null,
      ),
      vpBars(room),
      h(
        "div",
        { class: "room-actions" },
        button({
          label: S.rooms.quarantine,
          icon: "shield",
          variant: "danger",
          size: "sm",
          cls: "ghost-danger",
          onClick: () => onQuarantine(room),
        }),
      ),
    ),
  );
  c.el.id = `room-${room.number}`;
  return c.el;
}

export const mountRooms: PageModule = (el, ctx) => {
  ctx.setCrumbs([{ label: S.rooms.title }]);
  const d = disposer();
  let highlight = /^[1-9][0-9]{5}$/.test(ctx.route.query.highlight ?? "")
    ? (ctx.route.query.highlight as string)
    : null;
  const nums = {
    open: h("span", { class: "strip-v num" }, "—"),
    playing: h("span", { class: "strip-v num" }, "—"),
    humans: h("span", { class: "strip-v num" }, "—"),
    bots: h("span", { class: "strip-v num" }, "—"),
  };
  const strip = card(
    { span: [12], cls: "strip" },
    h(
      "div",
      { class: "strip-row" },
      (
        [
          ["open", S.rooms.open, "rooms", "info"],
          ["playing", S.rooms.playing, "dice", "lagoon"],
          ["humans", S.rooms.humans, "user", "gold"],
          ["bots", S.rooms.bots, "bot", "lagoon"],
        ] as const
      ).map(([k, label, ico, tone]) =>
        h(
          "div",
          { class: "strip-item" },
          h("span", { class: `tile-icon t-${tone}` }, icon(ico, 15)),
          h("div", null, caps(label), nums[k]),
        ),
      ),
    ),
  );
  const gridEl = h(
    "div",
    { class: "bento rooms-grid" },
    [0, 1, 2].map(() => card({ span: [4, 3] }, skeleton("lines", 5)).el),
  );
  el.append(h("div", { class: "bento" }, strip.el), gridEl);
  spotlight(gridEl, d);
  let first = true;

  function quarantine(room: AdminLiveRoom): void {
    const humans = room.seats.filter((x) => x.kind === "human" && !x.left_game).length;
    actionModal({
      title: S.modals.quarantineTitle(room.number),
      icon: "shield",
      tone: "danger",
      reason: "required",
      confirmLabel: S.modals.quarantineConfirm,
      effects: [
        room.game
          ? { icon: "hourglass", text: "The game is abandoned without records: no wins or losses" }
          : { icon: "rooms", text: "The open room closes" },
        {
          icon: "users",
          text: `${int(humans)} player${humans === 1 ? "" : "s"} see the room close (reason: quarantined)`,
        },
        { icon: "door", text: "Every seat is freed; the rows are kept for history" },
      ],
      onConfirm: async (reason) => {
        try {
          await ctx.api.quarantine(room.number, reason);
          toast("warn", `Quarantined room ${room.number}`, room.game ? `Game #${room.game.id} abandoned` : undefined);
          p.now();
        } catch (e) {
          toast(
            "danger",
            e instanceof ApiError && e.status === 404
              ? `Room ${room.number} is no longer live`
              : e instanceof Error
                ? e.message
                : S.states.errorTitle,
          );
          if (e instanceof ApiError && e.status === 404) p.now();
          throw e;
        }
      },
    });
  }

  function render(res: AdminLiveRooms): void {
    const rooms = res.rooms;
    const humans = rooms.reduce((a, r) => a + r.seats.filter((x) => x.kind === "human" && !x.left_game).length, 0);
    const bots = rooms.reduce((a, r) => a + r.seats.filter((x) => x.kind === "bot" || x.left_game).length, 0);
    countUp(nums.open, rooms.filter((r) => r.status === "open").length, int);
    countUp(nums.playing, rooms.filter((r) => r.status === "playing").length, int);
    countUp(nums.humans, humans, int);
    countUp(nums.bots, bots, int);
    const now = Date.now();
    if (!rooms.length) {
      replace(
        gridEl,
        card({ span: [12, 3] }, emptyState(S.rooms.empty, "Tables appear here the moment someone opens a room.")).el,
      );
    } else {
      replace(
        gridEl,
        rooms.map((r) => roomCard(r, now, quarantine)),
      );
      if (first) staggerCards(gridEl);
    }
    first = false;
    if (highlight) {
      const target = document.getElementById(`room-${highlight}`);
      if (target) {
        target.scrollIntoView?.({ block: "center", behavior: "smooth" });
        target.classList.add("flash");
      } else toast("info", `Room ${highlight} is not live`);
      highlight = null;
    }
  }

  async function refresh(): Promise<void> {
    await load(
      () => ctx.api.liveRooms({ signal: ctx.signal }),
      (r) => {
        render(r);
        ctx.markLive(new Date());
      },
      (e) =>
        replace(
          gridEl,
          card(
            { span: [12, 3] },
            errorState(e, () => p.now()),
          ).el,
        ),
    );
  }

  /** Ticks the idle timers locally between polls. */
  const ticker = setInterval(() => {
    const now = Date.now();
    gridEl.querySelectorAll<HTMLElement>(".idle").forEach((t) => {
      const base = Number(t.dataset.idle);
      const at = Number(t.dataset.at);
      t.textContent = countdown(base + (now - at) / 1000);
    });
  }, 1000);

  const p = poll(refresh, ROOMS_POLL_MS);
  void refresh();
  return () => {
    p.stop();
    clearInterval(ticker);
    d.dispose();
  };
};
