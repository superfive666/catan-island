# Web landing

Static Vite + vanilla TypeScript page for CatIsland that hands out the Android APK. Served by the Go server from
`CATAN_WEB_DIR` (the root `make build` copies `dist/` to `../dist/web`).

| Command      | What it does                                                                  |
| ------------ | ----------------------------------------------------------------------------- |
| `make check` | typecheck + prettier, unit tests, production build, `scripts/verify-dist.mjs` |
| `pnpm dev`   | dev server; proxies `/api` and `/download` to `make dev` on :8080             |

- `VITE_APK_URL` (build time): download link; a root-relative path or `https://` URL, anything else falls back to
  `/download/catan-island.apk`.
- Version and size come from `GET /api/v1/app/latest`; on 404 or any failure the button still links to the APK.
- CSP `default-src 'self'`: no inline scripts or styles, no markup from strings (`textContent` only), no external
  hosts. `verify-dist.mjs` enforces this on every build, and also that the page copy never uses the official game's
  name (player-facing naming is our own: CatIsland).
- The release line shows version and size, and the APK's SHA-256 under it, from `/api/v1/app/latest`.
- Gallery: `src/gallery/android-*.jpg` are 1200 px JPEG copies of `docs/screenshots/android-*.png` (real emulator
  captures), referenced from `index.html` so Vite fingerprints them. Regenerate after new captures with
  `sips -s format jpeg -s formatOptions 82 --resampleWidth 1200 <png> --out src/gallery/<name>.jpg`.
- Not in v0.1.0: PNG app icons and a social card (only `favicon.svg`), and a recorded Lighthouse run
  (docs/WORKPACKAGES.md, v0.1.0 release status).
