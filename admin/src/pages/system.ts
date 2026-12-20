// System (docs/ADMIN-DESIGN.md §7.6, §11.7): build, process, realtime & rooms, database (table counts with inline
// bars), sampler, and the redacted effective config. Polls every 30 s.
import type { AdminSystem } from "../api/types.ts";
import type { PageModule } from "../app/page.ts";
import { poll } from "../app/poll.ts";
import { type Child, h, replace } from "../ui/dom.ts";
import { bytes, compact, dateTime, duration, int, ms, relative } from "../ui/format.ts";
import { icon } from "../ui/icons.ts";
import { staggerCards } from "../ui/motion.ts";
import { S } from "../ui/strings.ts";
import { kvList, pill } from "../ui/components/basics.ts";
import { card } from "../ui/components/card.ts";
import { errorState, skeleton } from "../ui/components/states.ts";
import { rateBar } from "../ui/components/table.ts";
import { load } from "./shared.ts";

export const SYSTEM_POLL_MS = 30_000;

/** Renders one config value: booleans as badges, lists as chips, objects as nested kv, the rest as mono text. */
export function configValue(v: unknown): Child {
  if (typeof v === "boolean") return pill(v ? "on" : "off", v ? "ok" : "mist");
  if (v === null || v === undefined) return h("span", { class: "muted" }, "—");
  if (Array.isArray(v))
    return v.length
      ? h(
          "span",
          { class: "chips" },
          v.map((x) => pill(String(x), "mist", true)),
        )
      : h("span", { class: "muted" }, "none");
  if (typeof v === "object")
    return kvList(
      Object.entries(v as Record<string, unknown>).map(([k, x]) => [k.replace(/_/g, " "), configValue(x)]),
      "kv-tight",
    );
  return h("span", { class: "mono" }, String(v));
}

function head(ico: Parameters<typeof icon>[0], title: string): Child {
  return h("span", { class: "sys-head" }, icon(ico, 16), title);
}

function render(root: HTMLElement, s: AdminSystem, first: boolean): void {
  const b = s.build;
  const p = s.process;
  const db = s.database;
  const maxRows = Math.max(1, ...Object.values(db.tables));
  const cards = [
    card(
      { span: [4, 2], cls: "sys" },
      head("anchor", S.system.build),
      kvList([
        ["Go", h("span", { class: "mono" }, b.go_version)],
        [
          "Revision",
          h("span", { class: "mono" }, b.vcs_revision ?? "—", b.vcs_modified ? pill("modified", "warn") : null),
        ],
        ["Built", dateTime(b.vcs_time)],
        ["Environment", pill(s.config.env, s.config.env === "production" ? "gold" : "warn")],
      ]),
    ).el,
    card(
      { span: [4, 2], cls: "sys" },
      head("pulse", S.system.process),
      kvList([
        ["Uptime", `${duration(p.uptime_seconds)} (since ${dateTime(p.started_at)})`],
        ["Goroutines", int(p.goroutines)],
        ["Heap / sys", `${bytes(p.heap_alloc_bytes)} / ${bytes(p.sys_bytes)}`],
        ["GC cycles · CPUs", `${int(p.gc_cycles)} · ${int(p.num_cpu)}`],
      ]),
    ).el,
    card(
      { span: [4, 2], cls: "sys" },
      head("plug", S.system.realtime),
      kvList([
        ["Connections", h("b", { class: "num big" }, int(s.realtime.connections))],
        ["Rooms open", int(s.rooms.open)],
        ["Rooms playing", int(s.rooms.playing)],
      ]),
    ).el,
    card(
      { span: [6, 3], cls: "sys" },
      head("database", S.system.database),
      kvList([
        ["Driver", pill(db.driver, "info")],
        ["Ping", ms(db.ping_ms)],
        ["Size", bytes(db.size_bytes)],
        [
          "Migrations",
          h(
            "span",
            { class: "chips" },
            db.migrations.map((m) => pill(m, "mist", true)),
          ),
        ],
      ]),
      h(
        "div",
        { class: "table-counts" },
        Object.entries(db.tables).map(([t, n]) =>
          h("div", { class: "tc-row" }, h("span", { class: "mono tc-name" }, t), rateBar(n / maxRows, compact(n))),
        ),
      ),
    ).el,
    card(
      { span: [6, 3], cls: "sys" },
      head("clock", S.system.sampler),
      kvList([
        ["Interval", duration(s.sampler.interval_seconds)],
        ["Retention", `${int(s.sampler.retention_days)} days`],
        [
          "Last sample",
          s.sampler.last_sample_at
            ? `${relative(s.sampler.last_sample_at)} (${dateTime(s.sampler.last_sample_at)})`
            : "none yet",
        ],
      ]),
      h(
        "p",
        { class: "muted small" },
        "Online players and open/playing rooms are sampled every 5 minutes, whether or not the admin is enabled.",
      ),
    ).el,
    card(
      { span: [12], cls: "sys config", title: S.system.config, subtitle: S.system.configNote },
      h(
        "table",
        { class: "data-table config-table" },
        h("caption", { class: "sr-only" }, S.system.config),
        h("thead", null, h("tr", null, h("th", { scope: "col" }, "Key"), h("th", { scope: "col" }, "Value"))),
        h(
          "tbody",
          null,
          Object.entries(s.config).map(([k, v]) =>
            h("tr", null, h("th", { scope: "row", class: "mono" }, k), h("td", null, configValue(v))),
          ),
        ),
      ),
      h("p", { class: "footnote" }, icon("shield", 13), S.system.configNote),
    ).el,
  ];
  replace(root, cards);
  if (first) staggerCards(root);
}

export const mountSystem: PageModule = (el, ctx) => {
  ctx.setCrumbs([{ label: S.system.title }]);
  const root = h(
    "div",
    { class: "bento system" },
    [4, 4, 4].map((c) => card({ span: [c, 2] }, skeleton("lines", 4)).el),
    card({ span: [12, 3] }, skeleton("table", 8)).el,
  );
  el.append(root);
  let first = true;
  async function refresh(): Promise<void> {
    await load(
      () => ctx.api.system({ signal: ctx.signal }),
      (s) => {
        render(root, s, first);
        first = false;
        ctx.markLive(new Date());
      },
      (e) =>
        replace(
          root,
          card(
            { span: [12] },
            errorState(e, () => p.now()),
          ).el,
        ),
    );
  }
  const p = poll(refresh, SYSTEM_POLL_MS);
  void refresh();
  return () => p.stop();
};
