# Media — screenshots & recordings

Screenshots are checked in under `docs/media/` and linked from the README.
`mise run media` only prints this note; there is no automated capture task yet.

## Current set

| File | What |
| --- | --- |
| `logo.svg` | Flame (process-compose) inside an app window (this UI) |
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
