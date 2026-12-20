# Harbourmaster UI research: what makes a dashboard feel "cool", and how CatIsland wears it

This document explains *why* the Night Harbour design system in [`ADMIN-DESIGN.md`](ADMIN-DESIGN.md) §11 looks the
way it does. It turns that reasoning into recipes concrete enough that the frontend track makes **no taste
decisions of its own**. Where this file and ADMIN-DESIGN §11 disagree, §11 wins: it holds the tokens.

## 1. The owner's reference link

- Link: `http://xhslink.com/o/29Bhh4kIf56` (rednote video post, "cool UI/UX design styles").
- **Attempt 1:** the short link answered HTTP 302 to
  `https://www.xiaohongshu.com/discovery/item/6b235299000000001201cd15?…` (share/token query).
- **Attempt 2:** the discovery URL answered HTTP 302 to `https://www.rednote.com/discovery/item/…`. That is the
  logged-in web app; the item sits behind its login wall, and the content is a video that a text fetcher cannot
  read anyway.
- **Result:** we saw no title, caption, tags or frames from the post. Per the brief, we did not stall. The design
  language below comes from public references instead. We do **not** claim it matches the video. If the owner wants
  specific moves from the video reflected, those are cheap token-level changes later (colours, radii, motion), and
  the component structure does not depend on them.

## 2. References analysed

Fetched and read tonight:

| Source | What we took |
|---|---|
| Linear, "How we redesigned the Linear UI (part II)", linear.app/now | Themes generated in **LCH**, not HSL, so equal lightness *looks* equal across hues. A theme is driven by **three inputs** (base, accent, contrast) instead of ~100 hand-set variables. Keep chrome **neutral** and spend colour only where it means something. Display face for headings, text face for body. |
| Vercel Geist, "Colors", vercel.com/geist/colors | A **10-step scale with fixed roles**: 100–300 backgrounds (default/hover/active), 400–600 borders (default/hover/active), 700–800 high-contrast fills, 900 secondary text, 1000 primary text. Solid borders by default, alpha borders only where an edge must blend. **Draw each border once** (no stacked alpha borders at intersections). **Translucent shadows** only, because opaque ones leave a grey halo. |
| Nielsen Norman Group, "Glassmorphism: definition and best practices" | Glass depth = fill opacity + background blur (e.g. 30 % fill with 25 px blur keeps edges legible, while 100 px dissolves them). **Low-opacity or gradient strokes** suggest a pane's thickness. Glass needs a *rich background* (gradients) behind it. **Check text contrast against the actual backdrop.** Offer **reduce-transparency**. Use it sparingly. |

Working knowledge (not fetched tonight; widely documented public patterns, listed so the provenance is honest):

| Pattern source | What we took |
|---|---|
| Stripe Dashboard | Numbers first: big tabular figures, small caps labels, a delta chip with colour *and* an arrow (never colour alone), restrained charts with one highlight colour, generous whitespace. |
| Vercel / Linear dark UIs, Raycast | Near-black blue-tinted bases (never pure #000). Hairline 1 px borders at 6–10 % white. Inner top highlight (`inset 0 1px 0 rgba(255,255,255,.05)`) to fake a light source. ⌘K command palette as a power-user signature. |
| Bento grids (Apple keynote slides, 2023–2025 Dribbble/Awwwards dashboard trend) | One hero tile, then tiles of 2–3 sizes on a 12-column grid. Every tile answers exactly one question. Rhythm comes from size contrast, not decoration. |
| "Spotlight" / cursor-follow borders (Linear and Vercel marketing cards) | A radial highlight that tracks the pointer across cards: cheap (one CSS variable) and the single most "alive"-feeling micro-interaction. |
| Gradient-border hero cards (many SaaS dashboards) | A 1 px border painted with a gradient via `padding-box`/`border-box` backgrounds, which signals "this is the headline number". |

## 3. The distilled language: 12 techniques, each with the exact recipe

Token names refer to ADMIN-DESIGN §11.

1. **Tinted darkness, never black.** Base `--abyss #05101A` → `#08192A` gradient. Surfaces step up in lightness
   (`--deep` → `--tide` → `--reef` → `--shoal`), roughly Geist's 100/200/300 roles. Text never sits on a surface
   darker than `--tide` without the glass fill.
2. **Ambient light sources.** Two large, low-alpha radial glows: sun (gold, top-right, 16 %) and sea (lagoon,
   bottom-left, 14 %), plus `background-attachment: fixed`. Glass picks them up, which gives the "depth" without
   any image.
3. **Glass, budgeted.** Cards: `--glass` (55 % fill) + `blur(16px) saturate(140%)`. Overlays: `--glass-strong`
   (78 %) + 24 px blur. **One blurred layer per pixel**: no glass inside glass, no blur on table rows or charts.
   Fallback to solid `--tide` under `prefers-reduced-transparency` and when `backdrop-filter` is unsupported.
4. **Hairlines + an inner highlight.** Borders `1px solid var(--line)` (8 % parchment-white). Each card gets
   `inset 0 1px 0 rgba(255,255,255,0.05)` as the lit top edge. Following Geist, a divider is drawn once (the table
   rows' bottom border, never row borders plus a container border).
5. **Translucent, layered shadows.** `--shadow-1/2/3`: a tight contact shadow plus a large negative-spread ambient
   shadow, all black alpha, never grey.
6. **One gradient border for the headline.** Only the hero tile (Online now), the login card and the active
   analytics tab underline get gold gradients. Everything else stays neutral (Linear's "chrome stays neutral").
7. **Spotlight on hover.** The grid container listens to `pointermove` (rAF-throttled) and sets `--mx/--my` on
   itself. Each card's `::before` paints
   `radial-gradient(400px circle at var(--mx) var(--my), rgba(243,215,139,0.08), transparent 40%)`, positioned
   relative to the card (the card sets its own offset vars from `getBoundingClientRect`, computed once per
   resize). Fades in over 140 ms on grid enter.
8. **Numbers are the hero.** KPI `--t-2xl/3xl`, weight 700, −0.02em tracking, `tabular-nums`, count-up over
   900 ms `--e-out`. Labels are 11 px caps in `--mist` with 0.08em tracking. Deltas: arrow + value + % with
   `--ok`/`--danger`, where "good" is defined per metric.
9. **Bento with intent.** 12 columns, 16 px gaps, rows of `minmax(88px, auto)`, one hero tile per page, at most
   three tile sizes per page. Layouts are fixed per page in ADMIN-DESIGN §11.7: do not improvise.
10. **Motion that explains.** Cards rise 8 px and fade in (360 ms, `--e-out`, 40 ms stagger, max 10). Bars grow
    from their baseline. Lines draw along their path (600 ms). Live data pulses (lagoon ring, 1.6 s). Nothing
    loops except the live pulse and the loading shimmer. Everything turns off under `prefers-reduced-motion`.
11. **Keyboard-first power layer.** ⌘K palette (pages, users by id or name, rooms by number), visible
    `:focus-visible` gold rings, Esc everywhere, Enter on focused table rows.
12. **States are designed, not defaulted.** Skeletons in the shape of the final content; empty states with a hex
    island glyph and a sentence in the product's voice; error states with the request id; `truncated` banners
    stating exactly what is shown.

## 4. CatIsland's existing art direction (inventory)

From `web/src/style.css`, `docs/screenshots/android-v2-*.jpg` and `landing-desktop.png`:

| Motif | Where it appears | Values |
|---|---|---|
| Sunlit sea | app backdrop, landing hero gradient | `--sea #0E5A78 → --sea-deep #083D52`, turquoise water, a sun flare top-right |
| Parchment | landing background, results rows | `--sand #F6ECD2`, ink `#1D2A30` |
| Gold | buttons (bevelled), titles, medal, CTA | `--gold #E8C46A`, hover `#F3D78B` |
| Wood / leather | home menu panel, secondary buttons | warm browns ≈ `#7A4A2A` → `#3B2314`, gold rims |
| Cinzel capitals | titles, button labels ("CREATE ROOM", "BOT 2 WINS") | Cinzel Regular/Bold (OFL), shipped in the app |
| Hex tiles | island board, home vignette | textured terrain hexes with gold/wood rims |
| Resource identity | cards and chips | brick red, lumber dark green, wool light green, grain gold, ore slate |

## 5. The fusion: "Night Harbour"

The game is the island at noon. The operator's console is **the same harbour after sunset**: lanterns (gold)
lit along a dark sea, the parchment ledger on the harbourmaster's desk, timber in the frame. Each modern technique
gets a CatIsland source:

| Modern technique | CatIsland translation |
|---|---|
| Dark tinted base | The deep sea at night: `--abyss`/`--deep` are the landing's `--sea-deep` pushed toward black, keeping the blue-green hue |
| Ambient glows | The setting sun (gold, top-right, where the app's sun flare sits) and bioluminescent shallows (lagoon, bottom-left) |
| Accent colour | Lantern **gold** = the app's button gold. Secondary **lagoon** = the turquoise water |
| Text colour | **Parchment** `#F6ECD2` = the landing's sand, as ink-on-dark |
| Glass cards | Harbour-window panes: frosted glass over the night sea |
| Gradient border (hero) | The gold rim of the app's menu panel and buttons, reduced to a 1 px gradient |
| Pattern texture | A 3.5 % **hex grid**, the island's lattice, instead of a generic dot grid |
| Display type | **Cinzel**: the app's own title face, used sparingly (brand, page titles) |
| Secondary warmth | **Wood** only in thin dividers and the sidebar brand block, a nod to the menu panel without heavy textures |
| Semantic colours | Pasture green = ok, wheat amber = warn, brick red = danger: resource-derived |
| Avatars | Hexagon-clipped initials, like island tiles |
| Empty states | A small hex island outline: "All quiet in the harbour" |

What we deliberately do **not** carry over: photographic textures (wood grain, leather, terrain photos), bevelled
3D buttons, and the light parchment surfaces. They fight dense data, slow the page, and break the dark-first brief.
The admin quotes the game; it does not reproduce its skeuomorphism.

## 6. Signature moments (build these exactly; they carry the "impressive")

1. **Login.** A full-bleed night sea with a larger sun-glow (`radial-gradient(900px 500px at 70% -5%,
   rgba(243,215,139,0.22), transparent 60%)`), the hex grid, a 420 px hero glass card with a gold gradient border,
   a 28 px gold hex logo, **CatIsland** in Cinzel 28 parchment, **HARBOURMASTER** in 11 px caps lagoon with 0.2em
   tracking, and a full-width primary gold button. The card rises 12 px and fades in over 480 ms `--e-out`. Wrong
   password → the card shakes horizontally 3 × 6 px over 300 ms (off under reduced motion) and the error appears
   below the field.
2. **"Online now" hero tile.** A gradient border, an inner sun glow, a 44 px count-up number, a pulsing lagoon dot
   with "LIVE", and a 24 h concurrency sparkline under it (lagoon line, 20 % area gradient to transparent). It
   refreshes every 15 s with a 220 ms cross-fade of the number (count from old to new).
3. **Dice fairness chart.** Gold bars (`--gold` at 85 %, top radius 4) rising from the baseline with a 30 ms
   stagger, the **expected** distribution as a `--foam` dotted polyline with hollow 6 px circle markers, the 7 bar
   with a soft gold glow (`filter: drop-shadow(0 0 8px rgba(232,196,106,0.45))`). Next to it, the verdict card: a
   large badge (OK/WATCH/SUSPICIOUS), two semicircle gauges (χ² vs .05 and .01 marks drawn as ticks), and one
   sentence ("1,702 rolls look like fair dice: χ² 7.1, well under 18.3").
4. **Live tables.** Cards with a mini hex "table" glyph in the centre and four seat chips around it in seat
   colours. Online dots breathe. The idle timer ticks every second client-side. A playing table has a lagoon top
   edge (2 px gradient line). `highlight` from the palette flashes `--glow-gold` once over 900 ms.
5. **Ban modal.** Danger-tinted glass header with an anchor icon, the **effects preview list** (each line with an
   icon: sessions, socket, room), the reason textarea with a live counter, and a danger Confirm. After success the
   user header gains a danger banner sliding down 220 ms, and a toast summarises the effects.

## 7. Chart styling rules

- Background: none (the card's glass). Grid: horizontal lines only, `--line`, dashed `2 4`. No vertical grid.
- Axes: no axis lines. Tick labels 11 px `--mist` tabular. At most 6 y ticks (1-2-5 steps), at most 8 x labels.
- Marks: bars radius 4 at the top only, 60 % band width, grouped bars have a 4 px gap. Lines 2 px, round joins.
  Areas use a vertical gradient from 28 % to 0 % of the series colour. Donuts are 14 px thick, 2 px gaps between
  segments, a centre label (value `--t-xl` + caption).
- Colour: use the semantic mapping first (actors, statuses, resources). Use the categorical order (§11.1) only for
  unordered series. Highlight one thing per chart at most (the 7 in dice, today in daily series, as a 100 %
  opacity bar vs 70 % for the rest).
- Tooltip: `--glass-strong` + 24 px blur, radius 10, padding 10×12, a 8 px series dot, label `--parchment-2`, value
  `--parchment` tabular. It follows the pointer with a 12 px offset and flips at the edges.
- Every chart: a title, a one-line semantic subtitle (what is counted, which time base), a legend when there is
  more than one series, and a "Table" toggle.

## 8. Guardrails

- **Performance:** at most 1 backdrop blur per pixel. `will-change` only during an animation. The spotlight is
  rAF-throttled. Charts are SVG with ≤ 1 000 nodes each (downsample on the server already caps series at ≤ 500
  points). JS ≤ 180 KB, CSS ≤ 60 KB raw (enforced). No web fonts beyond Cinzel Bold.
- **Accessibility:** contrast as in §11.8, colour never the only signal (arrows, labels, patterns in badges),
  focus rings everywhere, reduced motion and reduced transparency honoured, charts with table fallbacks.
- **CSP:** no inline styles or scripts, no `style` attributes (CSSOM only), data-URI images only for the hex grid
  and grain.
- **Naming:** "CatIsland" and "Harbourmaster" only. No official game names or art anywhere, the dist included
  (verify-dist fails on "catan").

## 9. Implementer checklist (Track B)

- [ ] `tokens.css` holds exactly the §11.1–§11.4 tokens. No other hex values appear in CSS outside it (the
      resource, seat and categorical colours are tokens too).
- [ ] Page background: sun glow, sea glow, hex grid, base gradient, `fixed`.
- [ ] Glass card, hero card (gradient border), stat tile, chart card, table, badges, buttons, inputs, segmented,
      tabs, range picker, modal, toast, avatar, seat chip, live pulse, skeleton, empty state and error state built
      per §11.5.
- [ ] Spotlight hover on dashboard and analytics grids.
- [ ] Count-up, card stagger, chart draw-in, live pulse, shimmer, route cross-fade, login shake. All off under
      reduced motion.
- [ ] Reduced-transparency and no-`backdrop-filter` fallbacks verified by toggling the media query in devtools.
- [ ] The five signature moments of §6 match the spec.
- [ ] ⌘K palette.
- [ ] Every page layout matches ADMIN-DESIGN §11.7 at 1440 px and degrades as specified at 1100 px and 900 px.
