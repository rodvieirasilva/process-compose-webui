# Changelog

All notable changes to process-compose-webui. Format follows Keep a Changelog; versioning follows SemVer.

## [0.2.0] — 2026-12-16

### Added

- Configurable UI branding: `ui.title` (default `process-compose-webui`), `ui.footer_note`, `ui.highlight_process` / `ui.highlight_label`, served at `GET /api/ui`; env `PC_UI_TITLE`, `PC_UI_FOOTER_NOTE`.
- MCP server: Streamable HTTP `POST /mcp` and stdio (`process-compose-webui mcp`); browser WebMCP tools and `SKILL.md`.
- `GET /api/instances/{id}/processes/ports` (and legacy `/api/processes/ports`): per-process ports fanned out server-side and cached, so the UI avoids N+1.
- Literal `token:` accepted in the private `config.yaml` (`token_env` wins when its env var is set).
- Browser E2E with Playwright (unexpected console errors fail the test) plus a headless DOM smoke check in the mock E2E.
- SPA history fallback: deep links such as `/graph` survive a reload.
- Windows: `deploy/windows/install-process-compose-service.ps1` installs process-compose as an auto-starting WinSW service.

### Changed

- Shareable URL state: instance, search, filter, drawer process/tab, log filter, stream, follow/wrap, alerts.
- Drawer and row actions always target the row's own instance.
- Health column uses process-compose `is_ready` / `has_ready_probe`; ports load from the aggregate endpoint.
- Dependency graph flattens process-compose's nested `depends_on` payload.
- Makefile removed: builds and tests run through mise tasks only.
- Logo is the flame-in-window mark, generated everywhere from `docs/media/logo.svg` (`mise run media`).
- `/api/cluster` queries instances in parallel with a 5s timeout.
- Docs: README screenshots and rationale, config reference, media notes.

### Fixed

- Blank screen: the app's queries were created outside the `QueryClientProvider` context.

## [0.1.0] — 2026-12-16

### Added

- Multi-instance / cluster: the UI aggregates N independent process-compose instances, each with its own API URL + token. Instance switcher (All instances + each instance), aggregate overview cards, per-instance drawer/graph/history, per-instance errors inline, `?instance=` in the URL.
- Config as code: `config.yaml` (see `config.example.yaml`) + env overrides + CLI flags, precedence flags > env > config file > defaults. Token values never in config — only `token_env` names.
- Ops endpoints: `GET /healthz`, `GET /readyz`, `GET /version` + `GET /api/version` (SemVer, commit, UTC build timestamp, release URL), `GET /metrics` (JSON counters), `GET /openapi.yaml`, `GET /llms.txt`.
- CLI: `--help`/`-h`, `--version`/`-V` (+ `--json`), `--config`, `--addr`, `--log-level`, `config validate [--dry-run]` (exit 0/2).
- `GET /api/cluster` aggregate endpoint (per-instance status + totals) so the frontend does no N+1 waterfalls.
- Per-instance routes under `/api/instances/{id}/…` (processes, process detail/logs/history, start/restart/stop, graph, project, states/logs WS). Legacy `/api/…` routes kept, defaulting to the first instance.
- History per instance: `history-<id>.jsonl`, 200 entries/process.
- Structured JSON logs with levels + request IDs and secret scrubbing; RFC 9457 Problem Details errors.
- mise-first repo: pinned go/node/goreleaser/gitleaks/shellcheck, tasks dev/build/build-all/lint/format/test/test-e2e/secrets/check/release.
- CI (`ci.yml`, `secrets.yml`) + GoReleaser (`release.yml`, `.goreleaser.yml`): linux amd64/arm64 + darwin amd64/arm64, checksums, SBOM.
- Docs: README, AGENTS.md, RELEASE.md, docs/config.md, docs/media.md, api.http, llms.txt, OpenAPI spec.
- i18n-ready frontend: en-US strings in `src/lib/i18n.ts`; error boundary around main views; version label in footer linking to the release tag.
- End-to-end test with two mock process-compose instances (moto + pc2), including the one-instance-down case and config validation.
