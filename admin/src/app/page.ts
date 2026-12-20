// The contract between the shell and a page module (docs/ADMIN-DESIGN.md §10.2):
// `mount(el, ctx)` renders into el and returns a cleanup that removes every listener and timer it created.
import type { Api } from "../api/endpoints.ts";
import type { Child } from "../ui/dom.ts";
import type { Route } from "./router.ts";

export interface Crumb {
  label: string;
  href?: string;
}

export interface PageContext {
  route: Route;
  api: Api;
  /** Aborted when the operator navigates away: pass it to every request. */
  signal: AbortSignal;
  setCrumbs(crumbs: Crumb[]): void;
  /** Contextual controls in the topbar (e.g. the analytics range picker). */
  setToolbar(node: Child): void;
  /** Shows "Live · updated Ns ago" in the topbar for polled pages. */
  markLive(at: Date): void;
  /** Navigates to a hash (adds history). */
  go(hash: string): void;
  /** Rewrites the current path's query without remounting (filters, pagination). */
  setQuery(query: Record<string, string | number | null | undefined>): void;
}

export type PageModule = (el: HTMLElement, ctx: PageContext) => () => void;
