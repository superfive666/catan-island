// Pieces several pages share: game table columns, winner cell, the audit timeline, actor legend, load helper.
import { isAbort } from "../ui/components/states.ts";
import type { AdminAuditEntry, AdminGameSummary, AdminGameWinner, Actor } from "../api/types.ts";
import type { ColorKey } from "../charts/core.ts";
import { ACTOR_COLORS } from "../charts/core.ts";
import { type Child, h, setVars } from "../ui/dom.ts";
import { unfold } from "../ui/fx/fx.ts";
import { compact, dateTime, duration, int, relative } from "../ui/format.ts";
import { type IconName, icon } from "../ui/icons.ts";
import { S } from "../ui/strings.ts";
import { badge, pill } from "../ui/components/basics.ts";
import type { Column } from "../ui/components/table.ts";

export const ACTORS: Actor[] = ["human", "bot", "timeout", "fallback"];

export function actorLegend(): Array<{ key: Actor; label: string; color: ColorKey }> {
  return ACTORS.map((a) => ({ key: a, label: S.actors[a], color: ACTOR_COLORS[a] }));
}

/** Winner: crown + name (link for humans) or the bot's name. */
export function winnerCell(w: AdminGameWinner | null): Child {
  if (!w) return h("span", { class: "muted" }, "—");
  const name = w.kind === "bot" ? (w.bot_name ?? `Bot ${w.seat}`) : (w.nickname ?? `Seat ${w.seat}`);
  return h(
    "span",
    { class: "winner" },
    h("span", { class: `seat-dot seat-${w.seat % 4}`, "aria-hidden": "true" }),
    w.kind === "bot" ? icon("bot", 13, "seat-bot") : icon("crown", 13, "crown"),
    w.kind === "human" && w.user_id ? h("a", { href: `#/users/${w.user_id}` }, name) : h("span", null, name),
  );
}

/** "1 human · 3 bots" as two compact chips. */
export function mixCell(humans: number, bots: number): Child {
  return h(
    "span",
    { class: "mix" },
    h("span", { class: "mix-h", title: "Humans" }, icon("user", 12), int(humans)),
    h("span", { class: "mix-b", title: "Bots" }, icon("bot", 12), int(bots)),
  );
}

export function roomLink(n: string, gameId?: number): Child {
  return h("a", { class: "mono room-link", href: gameId ? `#/games/${gameId}` : `#/rooms?highlight=${n}` }, n);
}

/** Columns for game summaries (games page, dashboard W11). */
export function gameColumns(compactMode = false): Column<AdminGameSummary>[] {
  const cols: Column<AdminGameSummary>[] = [
    { key: "room", label: S.games.cols.room, cell: (g) => roomLink(g.room_number, g.id) },
    { key: "status", label: S.games.cols.status, cell: (g) => badge(g.status) },
    {
      key: "started",
      label: S.games.cols.started,
      sort: "started_at",
      cell: (g) =>
        h("span", { title: dateTime(g.started_at) }, compactMode ? relative(g.started_at) : dateTime(g.started_at)),
    },
    {
      key: "duration",
      label: S.games.cols.duration,
      num: true,
      sort: "duration",
      cell: (g) => duration(g.duration_seconds),
    },
    { key: "rounds", label: S.games.cols.rounds, num: true, cell: (g) => int(g.rounds) },
    { key: "players", label: S.games.cols.players, cell: (g) => mixCell(g.humans, g.bots) },
    { key: "winner", label: S.games.cols.winner, cell: (g) => winnerCell(g.winner) },
    { key: "actions", label: S.games.cols.actions, num: true, sort: "actions", cell: (g) => compact(g.actions) },
  ];
  return compactMode ? cols.filter((c) => c.key !== "rounds" && c.key !== "actions") : cols;
}

const AUDIT_ICONS: Record<string, IconName> = {
  login_ok: "key",
  login_failed: "alert",
  login_locked: "lock",
  logout: "logout",
  ban: "ban",
  unban: "check",
  revoke_sessions: "key",
  remove_from_room: "door",
  reset_nickname: "edit",
  quarantine_room: "shield",
};

function auditTarget(e: AdminAuditEntry): Child {
  if (!e.target_id) return null;
  if (e.target_type === "user") return h("a", { href: `#/users/${e.target_id}` }, `#${e.target_id}`);
  if (e.target_type === "room") return h("a", { class: "mono", href: `#/rooms?highlight=${e.target_id}` }, e.target_id);
  return h("span", { class: "mono" }, e.target_id);
}

/** Detail key/values from the server's fixed keys, as text. */
function detailRows(e: AdminAuditEntry): Array<[string, string]> {
  return Object.entries(e.detail ?? {}).map(([k, v]) => [k.replace(/_/g, " "), v === null ? "—" : String(v)]);
}

function onToggle(d: HTMLDetailsElement): void {
  if (d.open) unfold(d);
}

/** Vertical audit timeline. `expandable` adds a details toggle per entry. */
export function auditTimeline(entries: AdminAuditEntry[], expandable = true): HTMLElement {
  return h(
    "ol",
    { class: "timeline" },
    entries.map((e) => {
      const rows = detailRows(e);
      const tone =
        e.outcome === "ok"
          ? e.action === "ban" || e.action === "quarantine_room"
            ? "danger"
            : e.action === "login_failed"
              ? "warn"
              : "ok"
          : "warn";
      return h(
        "li",
        { class: `tl-item tl-${tone}` },
        h("span", { class: "tl-hex" }, icon(AUDIT_ICONS[e.action] ?? "info", 14)),
        h(
          "div",
          { class: "tl-main" },
          h(
            "div",
            { class: "tl-line" },
            h("span", { class: "tl-action" }, S.auditActions[e.action] ?? e.action),
            auditTarget(e),
            e.outcome !== "ok" ? badge(e.outcome) : null,
            h("time", { class: "tl-time", datetime: e.at, title: dateTime(e.at) }, relative(e.at)),
          ),
          h("div", { class: "tl-meta mono" }, e.ip, e.session_id8 ? ` · ${e.session_id8}` : ""),
          expandable && rows.length
            ? h(
                "details",
                // 空间折叠: opening unfolds the detail rows along their creases.
                { class: "tl-detail", ontoggle: (ev: Event) => onToggle(ev.currentTarget as HTMLDetailsElement) },
                h("summary", null, S.audit.details),
                h(
                  "dl",
                  { class: "kv kv-tight" },
                  rows.map(([k, v], i) => {
                    const row = h("div", { class: "kv-row" }, h("dt", null, k), h("dd", null, v));
                    setVars(row, { "--i": Math.min(i, 8) });
                    return row;
                  }),
                ),
              )
            : rows.length
              ? h(
                  "div",
                  { class: "tl-chips" },
                  rows.slice(0, 2).map(([k, v]) => pill(`${k}: ${v}`)),
                )
              : null,
        ),
      );
    }),
  );
}

/** Runs a request bound to the page's signal: aborts are swallowed, other errors go to onError. */
export async function load<T>(
  run: () => Promise<T>,
  onData: (v: T) => void,
  onError: (e: unknown) => void,
): Promise<void> {
  try {
    onData(await run());
  } catch (e) {
    if (!isAbort(e)) onError(e);
  }
}
