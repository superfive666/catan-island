// Unknown route: a designed empty state with the way home.
import type { PageModule } from "../app/page.ts";
import { h } from "../ui/dom.ts";
import { S } from "../ui/strings.ts";
import { card } from "../ui/components/card.ts";
import { emptyState } from "../ui/components/states.ts";

export const mountNotFound: PageModule = (el, ctx) => {
  ctx.setCrumbs([{ label: S.notFound.title }]);
  el.append(
    h(
      "div",
      { class: "bento" },
      card(
        { span: [12, 4], cls: "nf" },
        emptyState(
          S.notFound.title,
          S.notFound.body,
          h("a", { class: "btn btn-primary", href: "#/" }, S.notFound.home),
        ),
      ).el,
    ),
  );
  return () => el.replaceChildren();
};
