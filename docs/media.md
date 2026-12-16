# Media — screenshots & recordings

Screenshots are checked in under `docs/media/` and linked from the README.
`mise run media` only prints this note; there is no automated capture task yet.

## Logo

Source of truth: `docs/media/logo.svg` — flame (process-compose) inside an
app window (this UI), 64×64, dark `#09090b` rounded square, flame gradient
`#fbbf24` → `#f97316`. `frontend/public/favicon.svg` and
`frontend/public/logo.svg` are byte-identical copies of it (verify with
`sha256sum docs/media/logo.svg frontend/public/favicon.svg
frontend/public/logo.svg`); never edit a copy — edit `docs/media/logo.svg`
and re-run the generator below.

The logo is used everywhere:

| File | Where it shows |
| --- | --- |
| `docs/media/logo.svg` | README top (width 112), source of truth |
| `frontend/public/favicon.svg` | Browser tab favicon, app header (`/favicon.svg`, 28px) |
| `frontend/public/logo.svg` | Served by the Go BFF at `/logo.svg` (embedded `dist`) |
| `frontend/public/favicon.ico` | Legacy browsers (32×32 PNG payload) |
| `frontend/public/favicon-32x32.png` | Browser tab favicon (PNG fallback) |
| `frontend/public/favicon-192x192.png` | PWA / install icon |
| `frontend/public/favicon-512x512.png` | PWA / install icon |
| `frontend/public/apple-touch-icon.png` | iOS home-screen icon (180×180) |
| `frontend/public/og.png` | Open Graph / Twitter Card image (1200×630), referenced by `og:image` / `twitter:image` in `frontend/index.html` |
| `docs/media/og.png` | Same OG image as `frontend/public/og.png` (identical bytes), for repo/docs use |
| `assets/icon.png` | Repo icon (512×512) so developer tools/IDEs auto-detect it |

## Regenerating the logo assets

Edit `docs/media/logo.svg` only, then run:

```sh
mise run media
```

The task installs `sharp` in a temp dir (it is **not** a repo dependency) and
runs `docs/media/generate-assets.mjs`, which rewrites the two SVG copies, the
favicon PNG set, `favicon.ico`, `og.png` (frontend + docs) and `assets/icon.png`.

`docs/media/generate-assets.mjs` renders every PNG from `docs/media/logo.svg`
with sharp, builds the 1200×630 OG image (dark `#09090b` background, logo +
title + one-line description), and writes `favicon.ico` as an ICO container
holding the 32×32 PNG. Verify afterwards:

```sh
sha256sum docs/media/logo.svg frontend/public/favicon.svg frontend/public/logo.svg
sha256sum docs/media/og.png frontend/public/og.png
file frontend/public/*.png assets/icon.png docs/media/og.png frontend/public/favicon.ico
```

## Current screenshots

| File | What |
| --- | --- |
| `processes.png` | Processes view, "All instances", dark theme (moto + pc2) |
| `drawer.png` | Right drawer open on a process, Logs tab |
| `graph.png` | Dependency graph view |
| `mobile.png` | Mobile width (390px), Processes view |

## How they were captured

Run the UI against the two mocks (`mise run test-e2e` starts them, or start the
mock stack manually), open `http://127.0.0.1:18081`, and capture with headless
Chromium/Playwright at 1280x820 (desktop) and 390x844 (mobile). Save under
`docs/media/` and update the README table.

## Automation idea (not started)

A Playwright script wired into the mock e2e setup, writing straight to
`docs/media/`, so the screenshots never go stale.
