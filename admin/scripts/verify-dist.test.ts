// F-19 dist guard and F-20 budgets (docs/ADMIN-DESIGN.md §12.2): a clean seed passes, each bad seed fails.
import { appendFileSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, describe, expect, it } from "vitest";
import { CSS_BUDGET, JS_BUDGET, verifyDist } from "./verify-dist.mjs";

const CSP = `<meta http-equiv="Content-Security-Policy" content="default-src 'self'" />`;
const HTML = `<!doctype html><html><head><meta charset="utf-8" />${CSP}
<script type="module" crossorigin src="/assets/index.js"></script><link rel="stylesheet" href="/assets/index.css">
</head><body><div id="app"></div></body></html>`;

const dirs: string[] = [];

/** A minimal dist that passes every check. */
function seed(): string {
  const dist = mkdtempSync(join(tmpdir(), "hm-dist-"));
  dirs.push(dist);
  mkdirSync(join(dist, "assets"));
  mkdirSync(join(dist, "fonts"));
  writeFileSync(join(dist, "index.html"), HTML);
  writeFileSync(join(dist, "favicon.svg"), `<svg xmlns="http://www.w3.org/2000/svg"></svg>`);
  writeFileSync(join(dist, "robots.txt"), "User-agent: *\nDisallow: /\n");
  writeFileSync(join(dist, "fonts/OFL.txt"), "SIL Open Font License");
  writeFileSync(join(dist, "fonts/Cinzel-Bold.ttf"), "font");
  writeFileSync(join(dist, "assets/index.js"), `const n=document.createElementNS("http://www.w3.org/2000/svg","g");`);
  writeFileSync(join(dist, "assets/index.css"), `body{color:#fff}`);
  return dist;
}

afterEach(() => {
  for (const d of dirs.splice(0)) rmSync(d, { recursive: true, force: true });
});

describe("F-19 verify-dist", () => {
  it("passes a clean dist", () => {
    expect(verifyDist(seed())).toEqual([]);
  });

  it.each([
    ["an inline script", "index.html", HTML.replace("</body>", "<script>alert(1)</script></body>"), "inline <script>"],
    ["an inline style attribute", "index.html", HTML.replace(`id="app"`, `id="app" style="x"`), "style attribute"],
    ["a missing CSP", "index.html", HTML.replace(CSP, ""), "CSP meta"],
    ["innerHTML", "assets/index.js", `el.innerHTML = x;`, "innerHTML"],
    ["setAttribute style", "assets/index.js", `el.setAttribute("style", x);`, `setAttribute("style")`],
    ["an external URL", "assets/index.js", `fetch("https://cdn.example.com/x.js")`, "external URL"],
    ["an external CSS url", "assets/index.css", `a{background:url(https://x.test/a.png)}`, "external url()"],
    ["the game's name", "assets/index.js", `const t = "${["Cat", "an"].join("")} board";`, "official game's name"],
  ])("fails on %s", (_label, file, content, want) => {
    const dist = seed();
    writeFileSync(join(dist, file), content);
    expect(verifyDist(dist).join("\n")).toContain(want);
  });

  it("fails on a missing license file", () => {
    const dist = seed();
    rmSync(join(dist, "fonts/OFL.txt"));
    expect(verifyDist(dist)).toEqual(["missing fonts/OFL.txt"]);
  });
});

describe("F-20 budgets", () => {
  it("JS over 180 KB fails", () => {
    const dist = seed();
    appendFileSync(join(dist, "assets/index.js"), `/*${"x".repeat(JS_BUDGET)}*/`);
    expect(verifyDist(dist).join("\n")).toContain("JS budget");
  });

  it("CSS over 60 KB fails", () => {
    const dist = seed();
    appendFileSync(join(dist, "assets/index.css"), `/*${"x".repeat(CSS_BUDGET)}*/`);
    expect(verifyDist(dist).join("\n")).toContain("CSS budget");
  });

  it("budgets are the design's numbers", () => {
    expect(JS_BUDGET).toBe(180 * 1024);
    expect(CSS_BUDGET).toBe(60 * 1024);
  });
});
