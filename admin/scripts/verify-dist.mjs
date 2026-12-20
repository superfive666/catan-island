// Post-build guard for the Harbourmaster SPA (docs/ADMIN-DESIGN.md §10.6): the bundle must run under the admin CSP,
// never parse markup from strings, never name the official game, and stay inside its size budget.
// Usage: node scripts/verify-dist.mjs [dist-dir]
import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import { fileURLToPath } from "node:url";

export const JS_BUDGET = 180 * 1024;
// 60 → 68 KB for the motion pass (docs/ADMIN-DESIGN.md §18 M-2).
export const CSS_BUDGET = 68 * 1024;

const SINKS = ["innerHTML", "outerHTML", "insertAdjacentHTML", "document.write", "eval(", "new Function"];

/** Lists every file under dir (recursively), dotfiles included so they get checked too. */
function walk(dir) {
  const out = [];
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (statSync(p).isDirectory()) out.push(...walk(p));
    else out.push(p);
  }
  return out;
}

function checkHtml(html, fail) {
  if (/<script(?![^>]*\bsrc=)[^>]*>/i.test(html)) fail("index.html: inline <script>");
  if (/<style[\s>]/i.test(html)) fail("index.html: inline <style>");
  if (/\sstyle=/i.test(html)) fail("index.html: style attribute");
  if (/\son[a-z]+=/i.test(html)) fail("index.html: inline event handler");
  if (/\s(?:src|href)="(?:[a-z]+:)?\/\//i.test(html)) fail("index.html: cross-origin load");
  if (!html.includes(`http-equiv="Content-Security-Policy"`)) fail("index.html: CSP meta tag missing");
}

function checkJs(name, js, fail) {
  for (const sink of SINKS) if (js.includes(sink)) fail(`${name}: uses ${sink}`);
  if (/setAttribute\(\s*["'`]style["'`]/.test(js)) fail(`${name}: uses setAttribute("style")`);
  const urls = js.match(/https?:\/\/[^"'`\s)]+/g) ?? [];
  for (const u of urls) if (!u.startsWith("http://www.w3.org/")) fail(`${name}: external URL ${u}`);
}

function checkCss(name, css, fail) {
  if (/url\(\s*["']?(?:[a-z]+:)?\/\//i.test(css)) fail(`${name}: external url()`);
  if (/@import/i.test(css)) fail(`${name}: @import`);
}

/**
 * Checks a built dist directory and returns the problems found (empty = ok).
 * @param {string} dist
 * @returns {string[]}
 */
export function verifyDist(dist) {
  const problems = [];
  const fail = (msg) => problems.push(msg);
  for (const f of ["index.html", "favicon.svg", "robots.txt", "fonts/OFL.txt", "fonts/Cinzel-Bold.ttf"]) {
    if (!existsSync(join(dist, f))) fail(`missing ${f}`);
  }
  if (problems.length) return problems;

  checkHtml(readFileSync(join(dist, "index.html"), "utf8"), fail);
  let jsBytes = 0;
  let cssBytes = 0;
  for (const path of walk(dist)) {
    const name = relative(dist, path);
    const text = readFileSync(path, "latin1");
    if (/catan/i.test(text)) fail(`${name}: contains the official game's name`);
    if (name.endsWith(".js")) {
      jsBytes += text.length;
      checkJs(name, text, fail);
    } else if (name.endsWith(".css")) {
      cssBytes += text.length;
      checkCss(name, text, fail);
    }
  }
  if (jsBytes > JS_BUDGET) fail(`JS budget: ${jsBytes} B > ${JS_BUDGET} B`);
  if (cssBytes > CSS_BUDGET) fail(`CSS budget: ${cssBytes} B > ${CSS_BUDGET} B`);
  return problems;
}

if (process.argv[1] && fileURLToPath(import.meta.url) === process.argv[1]) {
  const dist = process.argv[2] ?? "dist";
  const problems = verifyDist(dist);
  if (problems.length) {
    console.error(`verify-dist: ${problems.length} problem(s)\n  ${problems.join("\n  ")}`);
    process.exit(1);
  }
  console.log(`verify-dist: ok (${walk(dist).length} files)`);
}
