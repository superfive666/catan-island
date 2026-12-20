/** Raw byte budget for all built JS (docs/ADMIN-DESIGN.md §10.6). */
export const JS_BUDGET: number;
/** Raw byte budget for all built CSS. */
export const CSS_BUDGET: number;
/** Checks a built dist directory and returns the problems found (empty = ok). */
export function verifyDist(dist: string): string[];
