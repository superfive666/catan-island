// Post-build guard: the bundle must run under CSP default-src 'self' and never parse markup from strings.
// Usage: node scripts/verify-dist.mjs [dist-dir]
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

const dist = process.argv[2] ?? "dist";
const problems = [];
const fail = (msg) => problems.push(msg);

for (const f of ["index.html", "favicon.svg", "robots.txt"]) if (!existsSync(join(dist, f))) fail(`missing ${f}`);

const html = readFileSync(join(dist, "index.html"), "utf8");
if (/<script(?![^>]*\bsrc=)[^>]*>/i.test(html)) fail("index.html: inline <script>");
if (/<style[\s>]/i.test(html)) fail("index.html: inline <style>");
if (/\sstyle=/i.test(html)) fail("index.html: style attribute");
if (/\son[a-z]+=/i.test(html)) fail("index.html: inline event handler");
if (/\ssrc="(?:https?:)?\/\//i.test(html)) fail("index.html: cross-origin src");
// Outbound https links (the licence credits) are navigation, not loads; any other cross-origin href is a load.
for (const [, tag, url] of html.matchAll(/<([a-z]+)\b[^>]*\shref="((?:[a-z]+:)?\/\/[^"]*)"/gi)) {
  if (tag.toLowerCase() !== "a" || !url.startsWith("https://")) fail(`index.html: cross-origin <${tag}> href ${url}`);
}
if (!html.includes(`http-equiv="Content-Security-Policy"`)) fail("index.html: CSP meta tag missing");
if (/catan/i.test(html.replace(/catan-island\.apk/g, ""))) fail("index.html: official game name in player-facing copy");

const assets = readdirSync(join(dist, "assets"));
for (const name of assets.filter((n) => n.endsWith(".js"))) {
  const js = readFileSync(join(dist, "assets", name), "utf8");
  for (const sink of ["innerHTML", "outerHTML", "insertAdjacentHTML", "document.write", "eval(", "new Function"]) {
    if (js.includes(sink)) fail(`${name}: uses ${sink}`);
  }
  const urls = js.match(/https?:\/\/[^"'`\s)]+/g) ?? [];
  for (const u of urls) if (!u.startsWith("http://www.w3.org/")) fail(`${name}: external URL ${u}`);
}
for (const name of assets.filter((n) => n.endsWith(".css"))) {
  const css = readFileSync(join(dist, "assets", name), "utf8");
  if (/url\(\s*["']?(?:https?:)?\/\//i.test(css)) fail(`${name}: external url()`);
  if (/@import/i.test(css)) fail(`${name}: @import`);
}

if (problems.length) {
  console.error(`verify-dist: ${problems.length} problem(s)\n  ${problems.join("\n  ")}`);
  process.exit(1);
}
console.log(`verify-dist: ok (${assets.length} assets)`);
