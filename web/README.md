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
- CSP `default-src 'self'`: no inline scripts or styles, no markup from strings (`textContent` only), nothing loaded
  from external hosts (the only cross-origin URLs are plain `https` links in the credits). `verify-dist.mjs` enforces
  this on every build, and also that the page copy never uses the official game's name (player-facing naming is our
  own: CatIsland).
- The release line shows version and size, and the APK's SHA-256 under it, from `/api/v1/app/latest`.
- Gallery and hero: `src/gallery/android-v2-*.jpg` are 1200 px JPEG copies of `docs/screenshots/android-v2-*.jpg`
  (real emulator captures), referenced from `index.html` so Vite fingerprints them. Regenerate after new captures with
  `sips -s format jpeg -s formatOptions 82 --resampleWidth 1200 <jpg> --out src/gallery/<name>.jpg`.
- Credits: the screenshots show the grain and ore card photos (CC BY 4.0 / CC BY 2.0) and the Cinzel font (OFL), so
  the page credits them; keep that section in step with `research/assets/05-art/CREDITS.md`.
- Not in v0.1.0: PNG app icons and a social card (only `favicon.svg`), and a recorded Lighthouse run
  (docs/WORKPACKAGES.md, v0.1.0 release status).
