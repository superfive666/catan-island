import { fileURLToPath } from "node:url";
import type { Plugin } from "vite";
import { defineConfig } from "vitest/config";
import { mockApi } from "./scripts/mock-api.ts";

const FIXTURES = fileURLToPath(new URL("./src/fixtures", import.meta.url));

/**
 * The admin listener's CSP header (docs/ADMIN-DESIGN.md §4.3) minus `frame-ancestors`, which only works as a header.
 * Repeated as a meta tag so the bundle is held to it on any host.
 */
const CSP = [
  "default-src 'self'",
  "img-src 'self' data:",
  "font-src 'self'",
  "style-src 'self'",
  "script-src 'self'",
  "connect-src 'self'",
  "object-src 'none'",
  "base-uri 'none'",
  "form-action 'none'",
].join("; ");

/** Adds the CSP meta tag to production builds (the dev server needs Vite's inline client). */
function cspMeta(): Plugin {
  return {
    name: "csp-meta",
    transformIndexHtml: {
      order: "pre",
      handler(html, ctx) {
        if (ctx.server) return html;
        return html.replace(
          /(<meta charset[^>]*>)/,
          `$1\n    <meta http-equiv="Content-Security-Policy" content="${CSP}" />`,
        );
      },
    },
  };
}

/**
 * `vite --mode mock` (or `--mode mock-empty`) serves the §8.3 fixtures from a dev-only middleware instead of
 * proxying to the admin listener. The middleware only hooks the dev server, so production builds never contain it.
 */
export default defineConfig(({ mode }) => {
  const mock = mode === "mock" ? "full" : mode === "mock-empty" ? "empty" : null;
  return {
    base: "/",
    plugins: [cspMeta(), ...(mock ? [mockApi(FIXTURES, mock)] : [])],
    // Inline assets would become data: URIs in JS/CSS; keep the font and icons as files.
    build: { cssMinify: true, assetsInlineLimit: 0 },
    server: {
      // `pnpm dev` proxies the admin API to a locally running admin listener (`make dev`, :8081).
      proxy: mock ? undefined : { "/api/admin": "http://127.0.0.1:8081" },
    },
    test: {
      environment: "happy-dom",
      include: ["src/**/*.test.ts", "scripts/**/*.test.ts"],
    },
  };
});
