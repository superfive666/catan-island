// Login (docs/ADMIN-DESIGN.md §11.7, ADMIN-UI-RESEARCH §6.1): the night sea, a 420 px hero glass card, password,
// gold "Sign in". Errors inline (401 wrong password with a shake, 429, 403). Banners come from fixed flags in the
// query (`expired`, `out`), never from free text (R38).
import { ApiError } from "../api/client.ts";
import type { PageModule } from "../app/page.ts";
import { safeNext } from "../app/router.ts";
import { saveLogin } from "../app/session.ts";
import { logo } from "../app/shell.ts";
import { h, reducedMotion } from "../ui/dom.ts";
import { beam } from "../ui/fx/fx.ts";
import { icon } from "../ui/icons.ts";
import { S } from "../ui/strings.ts";
import { button, setBusy } from "../ui/components/basics.ts";

function messageFor(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.status === 401) return S.login.wrong;
    if (err.status === 429) return S.login.tooMany;
    if (err.status === 403) return S.login.forbidden;
    if (err.status === 400) return S.login.invalid;
    return err.message;
  }
  return S.states.errorTitle;
}

export const mountLogin: PageModule = (el, ctx) => {
  ctx.setCrumbs([{ label: S.login.signIn }]);
  const banner =
    ctx.route.query.expired === "1" ? S.login.expired : ctx.route.query.out === "1" ? S.login.signedOut : null;
  const input = h("input", {
    id: "pw",
    class: "input input-lg",
    type: "password",
    autocomplete: "current-password",
    required: true,
    maxlength: 128,
    "aria-describedby": "login-err",
  });
  const err = h("p", { id: "login-err", class: "login-err", role: "alert" });
  const submit = button({ label: S.login.signIn, variant: "primary", type: "submit", cls: "btn-block" });
  const cardEl = h(
    "form",
    { class: "login-card hero", novalidate: true, "aria-labelledby": "login-title" },
    h("div", { class: "login-logo" }, logo(40)),
    h("h1", { id: "login-title", class: "login-title" }, S.login.title),
    h("p", { class: "login-sub" }, S.login.subtitle),
    banner
      ? h("p", { class: `login-banner ${ctx.route.query.expired === "1" ? "warn" : ""}` }, icon("info", 15), banner)
      : null,
    h("label", { class: "login-label", for: "pw" }, S.login.password),
    input,
    err,
    submit,
    h("p", { class: "login-foot" }, icon("shield", 13), S.login.footer),
  );

  async function onSubmit(ev: Event): Promise<void> {
    ev.preventDefault();
    const pw = input.value;
    err.textContent = "";
    if (pw.length === 0 || pw.length > 128) {
      err.textContent = S.login.invalid;
      input.focus();
      return;
    }
    setBusy(submit, true);
    beam(cardEl, true);
    try {
      const sess = await ctx.api.login(pw);
      input.value = "";
      saveLogin(sess);
      ctx.go(safeNext(ctx.route.query.next));
    } catch (e) {
      beam(cardEl, false);
      setBusy(submit, false);
      err.textContent = messageFor(e);
      if (e instanceof ApiError && e.status === 401 && !reducedMotion()) {
        cardEl.classList.remove("shake");
        void cardEl.offsetWidth;
        cardEl.classList.add("shake");
      }
      input.select();
    }
  }

  cardEl.addEventListener("submit", (ev) => void onSubmit(ev));
  el.append(h("div", { class: "login-stage" }, cardEl));
  input.focus();
  return () => cardEl.remove();
};
