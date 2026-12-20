// Small building blocks (docs/ADMIN-DESIGN.md §11.5): button, badge/pill, live pulse, avatar, seat chip, kv list.
import { type Child, h } from "../dom.ts";
import { truncate } from "../format.ts";
import { type IconName, icon } from "../icons.ts";
import { S, type StatusWord } from "../strings.ts";

export type ButtonVariant = "primary" | "secondary" | "ghost" | "danger";

export interface ButtonOptions {
  label: string;
  icon?: IconName;
  variant?: ButtonVariant;
  size?: "sm" | "md";
  type?: "button" | "submit";
  disabled?: boolean;
  /** Hide the label visually (icon buttons); it stays the accessible name. */
  iconOnly?: boolean;
  title?: string;
  cls?: string;
  onClick?: (ev: MouseEvent) => void;
}

/** A native button in one of the four variants. */
export function button(o: ButtonOptions): HTMLButtonElement {
  const b = h(
    "button",
    {
      type: o.type ?? "button",
      class:
        `btn btn-${o.variant ?? "secondary"}${o.size === "sm" ? " btn-sm" : ""}${o.iconOnly ? " btn-icon" : ""} ${o.cls ?? ""}`.trim(),
      disabled: o.disabled,
      title: o.title ?? (o.iconOnly ? o.label : null),
      "aria-label": o.iconOnly ? o.label : null,
      onclick: o.onClick,
    },
    h("span", { class: "btn-ico", "aria-hidden": "true" }, o.icon ? icon(o.icon, 16) : null),
    h("span", { class: o.iconOnly ? "sr-only" : "btn-label" }, o.label),
  );
  if (!o.icon) b.classList.add("no-ico");
  return b;
}

/** Busy state: a spinner replaces the icon, the label stays, the button is disabled. */
export function setBusy(b: HTMLButtonElement, busy: boolean): void {
  b.classList.toggle("busy", busy);
  b.disabled = busy;
  b.setAttribute("aria-busy", busy ? "true" : "false");
}

const TONE: Record<StatusWord, string> = {
  active: "ok",
  banned: "danger",
  playing: "lagoon",
  open: "info",
  finished: "gold",
  abandoned: "warn",
  quarantined: "danger",
  google: "info",
  dev: "mist",
  ok: "ok",
  watch: "warn",
  suspicious: "danger",
  insufficient_data: "mist",
  degraded: "warn",
  won: "gold",
  lost: "mist",
  left: "warn",
  denied: "warn",
  error: "danger",
};

/** The badge tone (colour family) for a status word. */
export function toneOf(word: StatusWord): string {
  return TONE[word];
}

/** Status badge with the §11.5 colour mapping; "playing" gets a pulse dot. */
export function badge(word: StatusWord, opts: { pill?: boolean; large?: boolean } = {}): HTMLElement {
  const tone = TONE[word] ?? "mist";
  return h(
    "span",
    { class: `badge b-${tone}${opts.pill ? " pill" : ""}${opts.large ? " badge-lg" : ""}`, "data-status": word },
    word === "playing" ? livePulse() : null,
    S.status[word] ?? word,
  );
}

/** A neutral or toned pill with free text (lists in the config table, chips). */
export function pill(text: string, tone = "mist", mono = false): HTMLElement {
  return h("span", { class: `badge pill b-${tone}${mono ? " mono" : ""}` }, text);
}

/** 8 px lagoon dot with the breathing ring. */
export function livePulse(label?: string): HTMLElement {
  return h(
    "span",
    { class: "pulse-wrap" },
    h("span", { class: "pulse", "aria-hidden": "true" }),
    label ? h("span", { class: "pulse-label" }, label) : null,
  );
}

/** First grapheme of a name (Intl.Segmenter when available, else the first code point). */
export function initial(name: string): string {
  const text = name.trim();
  if (!text) return "?";
  const Seg = (Intl as { Segmenter?: typeof Intl.Segmenter }).Segmenter;
  if (Seg) {
    const first = new Seg(undefined, { granularity: "grapheme" }).segment(text)[Symbol.iterator]().next().value;
    if (first) return first.segment.toUpperCase();
  }
  return (Array.from(text)[0] ?? "?").toUpperCase();
}

/** Hexagon avatar with the nickname's initial; colour picked by id % 6. */
export function avatar(id: number, name: string, size: 32 | 56 = 32): HTMLElement {
  return h("span", { class: `avatar av-${Math.abs(id) % 6} av-${size}`, "aria-hidden": "true" }, initial(name));
}

export interface SeatLike {
  seat: number;
  kind: "human" | "bot";
  nickname: string | null;
  bot_name: string | null;
  online?: boolean | null;
  left_game: boolean;
  user_id?: number | null;
}

/** Seat chip: seat colour dot, name (12 chars), bot icon, online dot or offline ring, "left" strike. */
export function seatChip(seat: SeatLike, opts: { current?: boolean; link?: boolean } = {}): HTMLElement {
  const name = seat.kind === "bot" ? (seat.bot_name ?? `Bot ${seat.seat}`) : (seat.nickname ?? `Seat ${seat.seat}`);
  const presence =
    seat.kind === "human" && seat.online !== undefined && seat.online !== null
      ? h("span", {
          class: `presence ${seat.online ? "on" : "off"}`,
          title: seat.online ? S.users.online : S.users.offline,
        })
      : null;
  const content: Child[] = [
    h("span", { class: `seat-dot seat-${seat.seat % 4}`, "aria-hidden": "true" }),
    seat.kind === "bot" ? icon("bot", 13, "seat-bot") : null,
    h("span", { class: "seat-name", title: name }, truncate(name, 12)),
    presence,
    seat.left_game ? h("span", { class: "seat-left" }, "left") : null,
  ];
  const cls = `seat-chip${seat.left_game ? " is-left" : ""}${opts.current ? " is-current" : ""}`;
  if (opts.link && seat.kind === "human" && seat.user_id) {
    return h("a", { class: cls, href: `#/users/${seat.user_id}` }, content);
  }
  return h("span", { class: cls }, content);
}

/** A definition list of label → value rows. */
export function kvList(rows: Array<[string, Child]>, cls = ""): HTMLElement {
  return h(
    "dl",
    { class: `kv ${cls}`.trim() },
    rows.map(([k, v]) => h("div", { class: "kv-row" }, h("dt", null, k), h("dd", null, v))),
  );
}

/** Small-caps section label. */
export function caps(text: string): HTMLElement {
  return h("span", { class: "caps" }, text);
}
