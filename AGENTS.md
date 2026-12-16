# AGENTS.md — process-compose-webui

Rules for agents working in this repo (ai-utils engineering-guides style).

## Non-negotiables

- **No secrets ever.** Tokens live in env vars named by `token_env` in config. Never write a token value into config, code, docs, tests (except the fake `test-token-1234567890abcdef` used by the mock), or commit messages. Run `mise run secrets` (gitleaks) before committing.
- **Public repo, no personal material.** No chat history, names, emails, phone numbers, or device identifiers in code/docs.
- **Logo source of truth:** `docs/media/logo.svg`. `frontend/public/favicon.svg` and `frontend/public/logo.svg` are byte-identical copies; never edit a copy — edit the source and re-run `docs/media/generate-assets.mjs` (see `docs/media.md`). All favicon/OG/icon PNGs are generated from it with sharp (one-off, not a repo dependency).
- **Validate before committing:** `mise run test` (lint + gitleaks) at minimum; `mise run check` before pushing.
- **Keep docs in sync.** If you change config schema, endpoints, ports, or CLI flags, update README.md, docs/config.md, the route table in internal/api/routes.go (the OpenAPI spec is generated from it), api.http, and llms.txt in the same change.
- **Minimal dependencies.** Go: gorilla/websocket + yaml.v3 only. Frontend: Svelte 5 + TanStack Query + bits-ui + lucide + mode-watcher. Justify any new dep in the PR.
- **Pin tools in mise.toml.** No `latest` except gitleaks (ai-utils style).

## Layout

- `cmd/process-compose-webui` — CLI: flags, `config validate` subcommand, graceful SIGTERM shutdown.
- `internal/config` — config as code (YAML + env + flags, precedence flags > env > file > defaults).
- `internal/api` — BFF: per-instance proxy, `/api/cluster`, WS bridges, history subscription, `/healthz` `/readyz` `/version` `/metrics`.
- `internal/history` — JSONL history store, 200 entries/process.
- `internal/logging` — structured JSON logs, secrets scrubbed.
- `internal/version` — ldflags build metadata.
- `frontend/src` — Svelte 5 app; `lib/api.ts` is the only place that calls the API; `lib/i18n.ts` holds en-US copy.
- `test/mock-pc` — fake process-compose API (2 instances via MOCK_PORT/MOCK_PREFIX/MOCK_NAME); `test/run-mock-test.sh` drives the API E2E.
- `frontend/e2e` — Playwright browser E2E against the running mock stack (system Chrome/Chromium, run via `mise run test-e2e`).

## Conventions

- Small files (~200–300 lines). Split when a file grows past ~350 lines.
- Structured errors: RFC 9457 Problem Details (`application/problem+json`) with a stable `code`.
- Structured JSON logs with `request_id`; never log tokens.
- Versioned API: `/api/instances/{id}/…`; legacy `/api/…` routes default to the first instance and are deprecated, not removed.
- Ports: AdGuard web 8080, process-compose API 18080, process-compose-webui 18081, DNS 5353 (redirected from 53).
- Commit messages: conventional-ish, e.g. `feat: multi-instance cluster with config-as-code (v0.1.0)`.

## Checklist deviations (accepted, with reason)

- `internal/api` coverage 76.5% (goal ≥80%): uncovered lines are upstream-error paths in the proxy/WS bridge — issue #1.
- `/metrics` is JSON counters, not Prometheus format — no Prometheus in the Moto stack — issue #2.
- Project name / alerts bell show the default instance when "All instances" is selected — issue #3.
- No screenshots yet — docs/media.md.
