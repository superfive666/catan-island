// F-01 router, F-02 guard and safe `next` (docs/ADMIN-DESIGN.md §12.2).
import { describe, expect, it } from "vitest";
import { buildHash, guard, loginHash, matchRoute, safeNext } from "./router.ts";

describe("F-01 router", () => {
  it.each([
    ["#/", "dashboard", {}],
    ["", "dashboard", {}],
    ["#/login", "login", {}],
    ["#/analytics/activity", "analytics", { tab: "activity" }],
    ["#/analytics/dice", "analytics", { tab: "dice" }],
    ["#/analytics/bots", "analytics", { tab: "bots" }],
    ["#/analytics", "analytics", { tab: "activity" }],
    ["#/users", "users", {}],
    ["#/users/42", "user", { id: "42" }],
    ["#/rooms", "rooms", {}],
    ["#/games", "games", {}],
    ["#/games/1042", "game", { id: "1042" }],
    ["#/audit", "audit", {}],
    ["#/system", "system", {}],
  ])("%s → %s", (hash, name, params) => {
    const r = matchRoute(hash);
    expect(r.name).toBe(name);
    expect(r.params).toEqual(params);
  });

  it("parses the query", () => {
    const r = matchRoute("#/users?q=ann&status=banned&page=2");
    expect(r.query).toEqual({ q: "ann", status: "banned", page: "2" });
    expect(r.hash).toBe("#/users?q=ann&status=banned&page=2");
  });

  it.each(["#/nope", "#/users/0", "#/users/abc", "#/users/-1", "#/analytics/secret", "#/games/1/x", "#/users/1e3"])(
    "%s → notFound",
    (hash) => expect(matchRoute(hash).name).toBe("notFound"),
  );

  it("buildHash drops empty values", () => {
    expect(buildHash("/users", { q: "", status: "banned", page: null })).toBe("#/users?status=banned");
  });
});

describe("F-02 guard", () => {
  it("sends a tokenless visit to login with next", () => {
    expect(guard(matchRoute("#/users"), false)).toBe("#/login?next=%23%2Fusers");
  });

  it("returns to next after login", () => {
    expect(guard(matchRoute("#/login?next=%23%2Fusers"), true)).toBe("#/users");
  });

  it("stays on login without a token and on a page with one", () => {
    expect(guard(matchRoute("#/login"), false)).toBeNull();
    expect(guard(matchRoute("#/users/42"), true)).toBeNull();
  });

  it.each(["//evil.com", "https://x", "#//evil.com", "javascript:alert(1)", "#/login", "#/a b", "", null])(
    "safeNext(%s) → #/",
    (next) => expect(safeNext(next)).toBe("#/"),
  );

  it("keeps a plain in-app next", () => {
    expect(safeNext("#/users/42?tab=x")).toBe("#/users/42?tab=x");
  });

  it("marks an expired session", () => {
    expect(loginHash("#/rooms", true)).toBe("#/login?next=%23%2Frooms&expired=1");
  });
});
