# Changelog

All notable changes to process-compose-webui. Format follows Keep a Changelog; versioning follows SemVer.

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
