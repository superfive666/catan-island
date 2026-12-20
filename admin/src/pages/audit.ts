// Audit log (docs/ADMIN-DESIGN.md §7.5, §11.7): action / target type selects and a target id input over a
// vertical timeline, newest first, paginated. Append-only on the server; read-only here.
import type { AdminAuditList, AuditAction } from "../api/types.ts";
import type { PageModule } from "../app/page.ts";
import { h, replace } from "../ui/dom.ts";
import { int } from "../ui/format.ts";
import { S } from "../ui/strings.ts";
import { card } from "../ui/components/card.ts";
import { searchInput, select } from "../ui/components/inputs.ts";
import { emptyState, errorState, skeleton } from "../ui/components/states.ts";
import { pagination } from "../ui/components/table.ts";
import { auditTimeline, load } from "./shared.ts";
import { PAGE_SIZE } from "./users.ts";

const ACTIONS = Object.keys(S.auditActions) as AuditAction[];
const TARGETS = ["user", "room", "session", "system"];
const TARGET_ID_RE = /^[0-9a-z_]{0,32}$/;

export const mountAudit: PageModule = (el, ctx) => {
  ctx.setCrumbs([{ label: S.audit.title }]);
  const q = ctx.route.query;
  const page0 = Number(q.page);
  const st = {
    action: (ACTIONS as string[]).includes(q.action ?? "") ? (q.action as string) : "",
    target_type: TARGETS.includes(q.target_type ?? "") ? (q.target_type as string) : "",
    target_id: TARGET_ID_RE.test(q.target_id ?? "") ? (q.target_id ?? "") : "",
    page: Number.isInteger(page0) && page0 >= 1 && page0 <= 401 ? page0 : 1,
  };
  let timer: ReturnType<typeof setTimeout> | null = null;
  let ctrl: AbortController | null = null;
  const count = h("span", { class: "result-count num" });
  const actionSel = select({
    label: S.audit.allActions,
    value: st.action,
    options: [
      { value: "", label: S.audit.allActions },
      ...ACTIONS.map((a) => ({ value: a, label: S.auditActions[a] })),
    ],
    onChange: (v) => {
      st.action = v;
      st.page = 1;
      void refresh();
    },
  });
  const targetSel = select({
    label: S.audit.allTargets,
    value: st.target_type,
    options: [
      { value: "", label: S.audit.allTargets },
      ...TARGETS.map((t) => ({ value: t, label: t[0]?.toUpperCase() + t.slice(1) })),
    ],
    onChange: (v) => {
      st.target_type = v;
      st.page = 1;
      void refresh();
    },
  });
  const idInput = searchInput({
    placeholder: S.audit.targetId,
    label: S.audit.targetId,
    value: st.target_id,
    onInput: (v) => {
      if (timer) clearTimeout(timer);
      timer = setTimeout(() => {
        const clean = v.trim().toLowerCase().replace(/^#/, "");
        idInput.el.classList.toggle("invalid", !TARGET_ID_RE.test(clean));
        if (!TARGET_ID_RE.test(clean)) return;
        st.target_id = clean;
        st.page = 1;
        void refresh();
      }, 250);
    },
  });
  idInput.input.maxLength = 33;
  const list = card({ span: [12], cls: "audit-card" }, skeleton("lines", 8));
  el.append(
    h(
      "div",
      { class: "bento" },
      card({ span: [12], cls: "toolbar-card" }, h("div", { class: "filters" }, actionSel, targetSel, idInput.el, count))
        .el,
      list.el,
    ),
  );

  function render(res: AdminAuditList): void {
    count.textContent = `${int(res.total)} entries`;
    list.set(
      res.entries.length ? auditTimeline(res.entries) : emptyState(S.audit.empty),
      pagination({ total: res.total, limit: PAGE_SIZE, offset: (st.page - 1) * PAGE_SIZE }, (offset) => {
        st.page = Math.floor(offset / PAGE_SIZE) + 1;
        void refresh();
      }),
    );
  }

  async function refresh(): Promise<void> {
    ctx.setQuery({
      action: st.action || null,
      target_type: st.target_type || null,
      target_id: st.target_id || null,
      page: st.page === 1 ? null : st.page,
    });
    ctrl?.abort();
    ctrl = new AbortController();
    const signal = AbortSignal.any ? AbortSignal.any([ctx.signal, ctrl.signal]) : ctx.signal;
    await load(
      () =>
        ctx.api.audit(
          {
            action: st.action || undefined,
            target_type: st.target_type || undefined,
            target_id: st.target_id || undefined,
            limit: PAGE_SIZE,
            offset: (st.page - 1) * PAGE_SIZE,
          },
          { signal },
        ),
      render,
      (e) => list.set(errorState(e, () => void refresh())),
    );
  }

  void refresh();
  return () => {
    if (timer) clearTimeout(timer);
    ctrl?.abort();
    replace(el);
  };
};
