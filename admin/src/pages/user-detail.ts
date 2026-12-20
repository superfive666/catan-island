// User detail (docs/ADMIN-DESIGN.md §7.3, §11.7): ban banner, profile hero, moderation actions (each a modal with an
// effects preview), stat tiles, recent games, action mix and the audit trail. Refetches after every action.
import { ApiError } from "../api/client.ts";
import type { ModerationAction } from "../api/endpoints.ts";
import type { AdminLiveRoom, AdminModerationResult, AdminUserDetail, RoomEffect } from "../api/types.ts";
import type { PageContext, PageModule } from "../app/page.ts";
import { ACTOR_COLORS } from "../charts/core.ts";
import { donut } from "../charts/donut.ts";
import { h, replace } from "../ui/dom.ts";
import { date, dateTime, duration, int, pct, relative } from "../ui/format.ts";
import { type IconName, icon } from "../ui/icons.ts";
import { S } from "../ui/strings.ts";
import { avatar, badge, button } from "../ui/components/basics.ts";
import { card, statTile } from "../ui/components/card.ts";
import { chartCard } from "../ui/components/chart-card.ts";
import { type Effect, actionModal } from "../ui/components/modal.ts";
import { emptyState, errorState, isAbort, skeleton } from "../ui/components/states.ts";
import { table } from "../ui/components/table.ts";
import { toast } from "../ui/components/toast.ts";
import { ACTORS, actorLegend, auditTimeline, load } from "./shared.ts";

const ROOM_EFFECT_TEXT: Record<RoomEffect, string | null> = {
  none: null,
  seat_removed: "lobby seat freed",
  room_closed: "room closed",
  seat_to_bot: "seat now played by a bot",
  error: "room step failed (see server log)",
};

/** The toast line after a moderation action, e.g. "Banned curl_bob · 1 session revoked · seat now played by a bot". */
export function resultSummary(verb: string, res: AdminModerationResult): string {
  const parts = [`${verb} ${res.user.nickname}`];
  if (!res.changed) parts.push("no change");
  const n = res.effects.sessions_revoked;
  if (n > 0) parts.push(`${int(n)} session${n === 1 ? "" : "s"} revoked`);
  const room = ROOM_EFFECT_TEXT[res.effects.room_effect];
  if (room) parts.push(room);
  return parts.join(" · ");
}

/** What leaving the room does, from the live snapshot when we have it (§7.3 ban step 4). */
export function roomEffectPreview(u: AdminUserDetail, room: AdminLiveRoom | null): string | null {
  if (!u.in_room) return null;
  const n = u.in_room;
  if (!room)
    return `Leave room ${n} with player rules: a lobby seat is freed, an owner closes the room, a game seat becomes a bot.`;
  if (room.status === "playing") {
    const humans = room.seats.filter((st) => st.kind === "human" && !st.left_game).length;
    return humans <= 1
      ? `Leave room ${n}: the last human leaves, so the game is abandoned.`
      : `Leave room ${n}: seat becomes a bot for the rest of the game.`;
  }
  return room.owner?.user_id === u.id
    ? `Leave room ${n}: they own it, so the room closes for everyone.`
    : `Leave room ${n}: their lobby seat is freed.`;
}

/** The effects preview list for an action. */
export function effectsFor(action: ModerationAction, u: AdminUserDetail, room: AdminLiveRoom | null): Effect[] {
  const out: Effect[] = [];
  const sessions = (): void => {
    out.push({
      icon: "key",
      text: u.sessions_active
        ? `Revoke ${int(u.sessions_active)} active session${u.sessions_active === 1 ? "" : "s"}`
        : "No active sessions to revoke",
    });
    if (u.online) out.push({ icon: "plug", text: "Disconnect live socket" });
  };
  const leave = roomEffectPreview(u, room);
  switch (action) {
    case "ban":
      sessions();
      if (leave) out.push({ icon: "door", text: leave });
      out.push({ icon: "ban", text: "Sign-ins are refused with “account suspended” until unbanned" });
      break;
    case "unban":
      out.push({ icon: "check", text: "They can sign in again; no sessions are restored" });
      break;
    case "revoke-sessions":
      sessions();
      if (u.in_room)
        out.push({
          icon: "clock",
          text: `Their seat in room ${u.in_room} stays; the clock plays for them until they sign in`,
        });
      break;
    case "remove-from-room":
      if (leave) out.push({ icon: "door", text: leave });
      out.push({ icon: "info", text: "Not a ban: they can sign in and join again" });
      break;
    case "reset-nickname":
      out.push({ icon: "edit", text: `“${u.nickname}” becomes “Player ${u.id}”` });
      if (u.in_room) out.push({ icon: "rooms", text: `Room ${u.in_room} sees the new name at once` });
      break;
  }
  return out;
}

interface ActionSpec {
  action: ModerationAction;
  label: string;
  icon: IconName;
  title: (n: string) => string;
  confirm: string;
  verb: string;
  reason: "required" | "optional" | "none";
  danger: boolean;
}

const SPECS: Record<ModerationAction, ActionSpec> = {
  ban: {
    action: "ban",
    label: S.user.ban,
    icon: "ban",
    title: S.modals.banTitle,
    confirm: S.modals.banConfirm,
    verb: "Banned",
    reason: "required",
    danger: true,
  },
  unban: {
    action: "unban",
    label: S.user.unban,
    icon: "check",
    title: S.modals.unbanTitle,
    confirm: S.modals.unbanConfirm,
    verb: "Unbanned",
    reason: "optional",
    danger: false,
  },
  "revoke-sessions": {
    action: "revoke-sessions",
    label: S.user.revoke,
    icon: "key",
    title: S.modals.revokeTitle,
    confirm: S.modals.revokeConfirm,
    verb: "Signed out",
    reason: "none",
    danger: true,
  },
  "remove-from-room": {
    action: "remove-from-room",
    label: S.user.remove,
    icon: "door",
    title: S.modals.removeTitle,
    confirm: S.modals.removeConfirm,
    verb: "Removed",
    reason: "none",
    danger: true,
  },
  "reset-nickname": {
    action: "reset-nickname",
    label: S.user.resetNick,
    icon: "edit",
    title: S.modals.resetTitle,
    confirm: S.modals.resetConfirm,
    verb: "Renamed",
    reason: "none",
    danger: false,
  },
};

/** Opens the modal for an action; resolves after success (the caller refetches). */
export async function openAction(
  ctx: Pick<PageContext, "api" | "signal">,
  spec: ActionSpec,
  u: AdminUserDetail,
  onDone: () => void,
): Promise<void> {
  let room: AdminLiveRoom | null = null;
  if (u.in_room && (spec.action === "ban" || spec.action === "remove-from-room")) {
    room = await ctx.api
      .liveRooms({ signal: ctx.signal })
      .then((r) => r.rooms.find((x) => x.number === u.in_room) ?? null)
      .catch(() => null);
  }
  actionModal({
    title: spec.title(u.nickname),
    icon: spec.action === "ban" ? "anchor" : spec.icon,
    tone: spec.danger ? "danger" : "default",
    effects: effectsFor(spec.action, u, room),
    reason: spec.reason,
    confirmLabel: spec.confirm,
    onConfirm: async (reason) => {
      try {
        const res = await ctx.api.moderate(String(u.id), spec.action, spec.reason === "none" ? undefined : reason);
        toast(spec.danger ? "warn" : "ok", resultSummary(spec.verb, res));
        onDone();
      } catch (e) {
        toast("danger", e instanceof ApiError ? e.message : S.states.errorTitle);
        throw e;
      }
    },
  });
}

function profile(u: AdminUserDetail): HTMLElement {
  return card(
    { span: [8, 2], hero: true, cls: "profile", widget: "profile" },
    h(
      "div",
      { class: "profile-row" },
      avatar(u.id, u.nickname, 56),
      h(
        "div",
        { class: "profile-main" },
        h("h1", { class: "profile-name" }, u.nickname),
        h(
          "div",
          { class: "profile-badges" },
          badge(u.status),
          badge(u.kind),
          h(
            "span",
            { class: `badge b-${u.online ? "ok" : "mist"}` },
            h("span", { class: `presence ${u.online ? "on" : "off"}` }),
            u.online ? S.users.online : S.users.offline,
          ),
        ),
        h(
          "div",
          { class: "profile-meta" },
          h(
            "span",
            null,
            icon("calendar", 13),
            `${S.user.joined} `,
            h("b", { title: dateTime(u.created_at) }, date(u.created_at)),
          ),
          h(
            "span",
            null,
            icon("key", 13),
            `${S.user.lastLogin} `,
            h("b", { title: dateTime(u.last_login_at) }, u.last_login_at ? relative(u.last_login_at) : "—"),
          ),
          h("span", { class: "mono" }, `#${u.id}`),
          h(
            "span",
            null,
            icon("rooms", 13),
            u.in_room
              ? h("a", { class: "mono", href: `#/rooms?highlight=${u.in_room}` }, S.user.inRoom(u.in_room))
              : S.user.noRoom,
          ),
        ),
      ),
    ),
  ).el;
}

export const mountUserDetail: PageModule = (el, ctx) => {
  const id = ctx.route.params.id ?? "";
  ctx.setCrumbs([{ label: S.users.title, href: "#/users" }, { label: `#${id}` }]);
  const root = h(
    "div",
    { class: "bento user-detail" },
    card({ span: [8, 2] }, skeleton("hero")).el,
    card({ span: [4, 2] }, skeleton("lines", 4)).el,
    card({ span: [12, 4] }, skeleton("table", 6)).el,
  );
  el.append(root);
  let mix: ReturnType<typeof chartCard> | null = null;
  let banned = false;

  function render(u: AdminUserDetail): void {
    ctx.setCrumbs([{ label: S.users.title, href: "#/users" }, { label: u.nickname }]);
    mix?.dispose();
    const act = (a: ModerationAction, disabled = false): HTMLButtonElement => {
      const sp = SPECS[a];
      const b = button({
        label: sp.label,
        icon: sp.icon,
        variant: sp.danger ? "danger" : "secondary",
        cls: `act-${a}`,
        disabled,
        onClick: () => void openAction(ctx, sp, u, refresh),
      });
      if (disabled) b.title = S.user.noRoom;
      return b;
    };
    const justBanned = !banned && u.status === "banned";
    banned = u.status === "banned";
    const banner = u.ban
      ? h(
          "div",
          { class: `ban-banner col-12${justBanned ? " slide" : ""}`, role: "status" },
          h("span", { class: "ban-ico" }, icon("ban", 18)),
          h(
            "div",
            { class: "ban-text" },
            h("b", null, S.user.bannedBanner(dateTime(u.ban.at))),
            h("span", null, u.ban.reason),
          ),
          act("unban"),
        )
      : null;
    const actions = card(
      { title: S.user.actions, span: [4, 2], cls: "actions-card", widget: "actions" },
      h(
        "div",
        { class: "action-grid" },
        u.status === "banned" ? act("unban") : act("ban"),
        act("revoke-sessions"),
        act("remove-from-room", !u.in_room),
        act("reset-nickname"),
      ),
    );
    const tiles = h("div", { class: "col-12 tile-row" });
    const stats: Array<[string, number, IconName, string, (v: number) => string]> = [
      [S.user.stats.games, u.stats.games_played, "dice", "lagoon", int],
      [S.user.stats.wins, u.stats.wins, "trophy", "gold", int],
      [S.user.stats.losses, u.stats.losses, "hourglass", "mist", int],
      [S.user.stats.winRate, u.stats.win_rate, "pulse", "ok", (v) => pct(v)],
      [S.user.stats.sessions, u.sessions_active, "key", "info", int],
    ];
    const tileObjs = stats.map(([label, v, ico, tone, fmt]) => {
      const t = statTile({ label, icon: ico, tone, format: fmt, span: [1, 1] });
      tiles.append(t.el);
      return () => t.update(v);
    });
    const games = card(
      { title: S.user.recentGames, subtitle: S.user.recentGamesSub, span: [8, 4] },
      table({
        caption: S.user.recentGames,
        columns: [
          {
            key: "room",
            label: "Room",
            cell: (g) => h("a", { class: "mono", href: `#/games/${g.game_id}` }, g.room_number),
          },
          {
            key: "seat",
            label: "Seat",
            cell: (g) =>
              h("span", { class: "seat-inline" }, h("span", { class: `seat-dot seat-${g.seat % 4}` }), String(g.seat)),
          },
          { key: "outcome", label: "Outcome", cell: (g) => badge(g.outcome) },
          {
            key: "started",
            label: "Started",
            cell: (g) => h("span", { title: dateTime(g.started_at) }, relative(g.started_at)),
          },
          { key: "duration", label: "Duration", num: true, cell: (g) => duration(g.duration_seconds) },
        ],
        rows: u.recent_games,
        href: (g) => `#/games/${g.game_id}`,
        empty: emptyState(S.user.noGames),
      }),
    );
    const m = u.action_mix;
    const human = m.human + m.timeout;
    mix = chartCard({
      title: S.user.actionMix,
      subtitle: S.user.actionMixSub,
      span: [4, 4],
      height: 220,
      extra: h("p", { class: "caption" }, S.user.clockShare(human ? pct(m.timeout / human, 0) : "—")),
    });
    const audit = card(
      { title: S.user.auditTitle, subtitle: S.user.auditSub, span: [12, 3] },
      u.audit.length ? auditTimeline(u.audit) : emptyState(S.user.noAudit),
    );
    replace(root, banner, profile(u), actions.el, tiles, games.el, mix.el, audit.el);
    tileObjs.forEach((fn) => fn());
    const total = ACTORS.reduce((a, k) => a + m[k], 0);
    mix.draw(
      (f) =>
        donut({
          ...f,
          label: `Moves for this player's seats: ${ACTORS.map((a) => `${m[a]} ${a}`).join(", ")}`,
          segments: ACTORS.map((a) => ({ key: a, label: S.actors[a], color: ACTOR_COLORS[a], value: m[a] })),
          centerValue: int(total),
          centerCaption: "moves",
        }),
      actorLegend().map((l) => ({ ...l, fixed: true })),
    );
  }

  function refresh(): void {
    void load(
      () => ctx.api.user(id, { signal: ctx.signal }),
      render,
      (e) => {
        if (isAbort(e)) return;
        const notFound = e instanceof ApiError && e.status === 404;
        replace(
          root,
          card(
            { span: [12] },
            notFound
              ? emptyState(
                  "No player with this id.",
                  `#${id} does not exist.`,
                  h("a", { class: "btn btn-secondary", href: "#/users" }, S.users.title),
                )
              : errorState(e, refresh),
          ).el,
        );
      },
    );
  }

  refresh();
  return () => mix?.dispose();
};
