# Media — screenshots & recordings

No automated screenshot tooling is wired up yet (`mise run media` prints this note).
Screenshots are a manual step before 0.2.0.

## What to capture

1. Processes view, "All instances", dark theme (moto + pc2 both up).
2. Right drawer open on a process, Logs tab.
3. Dependency graph view.
4. Mobile width (390px), Processes view.

## How

Run the UI against the two mocks (`mise run test-e2e` leaves the UI up while it runs — or start it manually), open `http://127.0.0.1:18081`, screenshot with the OS tool, save under `docs/screenshots/` and link from README.md.

## Automation idea (not started)

Playwright against the mock e2e setup, screenshots to `docs/screenshots/`, checked in. Tracked for 0.2.0.
