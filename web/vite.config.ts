import { defineConfig, type Plugin } from "vite";

/** Same policy the Go server sends; repeated as a meta tag so any static host enforces it too. */
const CSP = "default-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'self'; form-action 'self'";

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

export default defineConfig({
  plugins: [cspMeta()],
  build: { cssMinify: true },
  server: {
    // `pnpm dev` proxies API + APK to a locally running server (`make dev`).
    proxy: { "/api": "http://localhost:8080", "/download": "http://localhost:8080" },
  },
});
