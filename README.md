<p align="center">
  <img src="docs/media/logo.svg" width="112" alt="process-compose-webui logo" />
</p>

<p align="center">
  <img src="assets/icon.png" width="96" alt="process-compose-webui logo" />
</p>

# process-compose-webui

Web UI for [process-compose](https://github.com/F1bonacc1/process-compose) — a Go BFF + Svelte 5 + TanStack Query dashboard that aggregates **multiple independent process-compose instances** (a homelab "cluster"), configured as code.

> process-compose itself does **not** cluster. "Cluster" here means this UI aggregates N independent process-compose APIs (e.g. a Moto G8 on 18080, a PC, another machine), each with its own API URL + token, in one view.

## Why a web UI instead of the process-compose TUI?

process-compose already ships a good TUI - for **one terminal, one host, one moment**. My homelab is the opposite: process-compose runs on a phone, a Ryzen NAS and a Dragonboard, and I usually check it from my phone. Over SSH in Termux the TUI is cramped, every host needs its own session, and there is no shared view, no history and no click-to-restart.

This UI is an aggregator in front of the same APIs:

- **One view for N hosts** - cluster cards and the process table merge every instance; one unreachable host never hides the others.
- **Browser-first** - works on the phone and on the desktop, no terminal or SSH needed.
- **History the TUI doesn't keep** - state transitions are recorded per instance, so a crash that already recovered is still visible.
- **Real actions** - start/restart/stop per process, and the view (instance, search, filter, drawer tab, log filter) lives in the URL so it is shareable.
- **Logs and details in a drawer** - WebSocket logs, JSON pretty-print, per-instance tabs.
- **Honest health** - a process can be `Running` and still be stuck. Readiness/liveness probes, per-instance errors and the `is_ready` column surface that instead of a green row that means nothing.

It is not a replacement for process-compose: the TUI still owns the config. This UI answers "what is happening right now, across everything".

![version](https://img.shields.io/github/v/release/rodvieirasilva/process-compose-webui)
![license](https://img.shields.io/github/license/rodvieirasilva/process-compose-webui)

## Features

- **Multi-instance cluster** — instance switcher (All instances + each instance, with label/color), aggregate overview cards, per-instance drawer/graph/history, per-instance connection errors shown inline (one dead instance never breaks the others), instance id in the URL (`?instance=moto`) so views are shareable.
- **Config as code** — `config.yaml` (see `config.example.yaml`) + env overrides + CLI flags, precedence flags > env > config file > defaults. Tokens come from the env var named by `token_env` (preferred) or a literal `token:` in the private, gitignored `config.yaml`, or `no_auth: true` for unauthenticated LAN instances. UI title, footer note, and highlight card are configurable under `ui:`.
- **MCP Aggregator & WebMCP** — built-in MCP server over Streamable HTTP (`POST /mcp`) and `stdio` (`process-compose-webui mcp`) exposing all 13 `process-compose` control tools + `cluster_status` + `process_history`, so individual hosts do not need to run `mcp_server`. Also ships [SKILL.md](SKILL.md) and browser WebMCP (`navigator.modelContext`).
- **Live updates** — WebSocket bridges to each instance's `/process/states/ws` and `/process/logs/ws`; polling fallback every 2s if the WS is down.
- **History** — process-compose has no history endpoint, so the BFF records state transitions per instance to `history-<id>.jsonl` (200/process) and serves them at `/api/instances/{id}/history`.
- **Oxmgr-style layout, Arcane-style look** — process table grouped by namespace, right drawer with Logs / Details / History tabs, alerts bell, dark-first glass UI, mobile-first. See [Design & visual inspiration](#design--visual-inspiration).
- **Ops endpoints** — `GET /healthz`, `GET /readyz`, `GET /version` (SemVer + commit + UTC build timestamp + release URL), `GET /metrics`, `GET /openapi.yaml`, `GET /llms.txt`.
- **Security** — binds `127.0.0.1:18081` by default; reach it over Tailscale. The token lives server-side only (sent as `X-PC-Token-Key`), never in the browser, never in logs, never in config.

## Design & visual inspiration

**Logo** — a flame inside an app window. The flame is [process-compose](https://github.com/F1bonacc1/process-compose) itself; the window is this UI wrapping it. Dark rounded square (`#09090b`), flame gradient amber to orange (`#fbbf24` → `#f97316`), with the window's title bar and a green dot for the running process. Source of truth: [`docs/media/logo.svg`](docs/media/logo.svg) — see [docs/media.md](docs/media.md) for every place it is used (favicon set, OG image, header, repo icon).

**UI** — layout and functionality follow [Oxmgr](https://github.com/Vladimir-Urik/OxMgr) (process table grouped by namespace, right drawer with Logs / Details / History tabs, alerts bell, live updates, process history), and the visual system follows [Arcane](https://github.com/getarcaneapp/arcane) (dark-first glass UI, Svelte + TanStack Query, single page, no left sidebar). [Dagu](https://github.com/dagu-org/dagu) was studied and deliberately not copied — it is a workflow/DAG scheduler for jobs that finish, the wrong model for long-running services.

## Quick start (mise)

```sh
mise install
mise run dev          # or: mise run build && ./process-compose-webui-linux-arm64
```

Then open `http://127.0.0.1:18081` (or your Tailscale IP).

### Multi-instance config

```yaml
# config.yaml — copy config.example.yaml
server: {addr: "127.0.0.1:18081", log_level: "info"}
instances:
  - id: moto
    label: "Moto G8"
    api_url: "http://127.0.0.1:18080/api/v1"
    token_env: PC_API_TOKEN_MOTO
  - id: pc2
    label: "PC 2"
    api_url: "http://192.168.1.50:18080/api/v1"
    token_env: PC_API_TOKEN_PC2
defaults: {refresh_ms: 2000, log_limit: 100}
```

```sh
export PC_API_TOKEN_MOTO='…' PC_API_TOKEN_PC2='…'
process-compose-webui config validate --config config.yaml   # exit 0 ok, 2 invalid
process-compose-webui --config config.yaml
```

Full reference: [docs/config.md](docs/config.md). CLI: `process-compose-webui --help`, `process-compose-webui --version [--json]`.

## Ports

| Port | Service |
| --- | --- |
| 5353 | AdGuard Home DNS (redirected from 53 by iptables on the phone) |
| 8080 | AdGuard Home web UI |
| 18080 | process-compose API (`X-PC-Token-Key`, localhost only) |
| 18081 | process-compose-webui (this repo) |

## Architecture

```
browser ──► process-compose-webui (Go BFF, 127.0.0.1:18081, embeds Svelte dist)
              ├─► process-compose #1 (moto, 18080, token from env)
              ├─► process-compose #2 (pc2, token from env)
              └─► history-<id>.jsonl (state transitions, 200/process)
```

- Backend: `internal/config` (YAML + env + flags), `internal/api` (proxy/cluster/WS/history subscription), `internal/history` (JSONL store), `internal/logging` (structured JSON logs, secrets scrubbed), `internal/version` (ldflags metadata).
- Frontend: `frontend/src` — Svelte 5 + TanStack Query, `lib/api.ts` (instance-namespaced query keys), `lib/i18n.ts` (en-US strings module), components under `lib/components`.

## API

The OpenAPI spec is generated from the route table in `internal/api/routes.go` and served at `GET /openapi.yaml` on a running instance. Try the endpoints from [api.http](api.http). Legacy single-instance routes (`/api/processes`, `/api/process/{name}`, …) still work and default to the first configured instance.

## Screenshots

![process-compose-webui demo](docs/media/demo.gif)

| Processes (all instances) | Process drawer |
| --- | --- |
| ![Processes view](docs/media/processes.png) | ![Process drawer with logs](docs/media/drawer.png) |

| Dependency graph | Mobile |
| --- | --- |
| ![Dependency graph](docs/media/graph.png) | ![Mobile view](docs/media/mobile.png) |

Captured against two mock process-compose instances (`moto` + `pc2`); see [docs/media.md](docs/media.md).
The logo (`docs/media/logo.svg`) is also the social preview image (`docs/media/og.png`, 1200×630) and the app header/favicon — see [docs/media.md](docs/media.md#logo).

## Development

```sh
mise run check     # lint + format:check + tests + e2e + gitleaks
mise run test      # go test ./internal/... with coverage
mise run test-e2e  # two mock process-compose instances (moto + pc2)
mise run secrets   # gitleaks
mise run release   # goreleaser dry-run (no publish)
```

Releases: see [RELEASE.md](RELEASE.md). Changelog: [CHANGELOG.md](CHANGELOG.md).

Windows: `deploy/windows/install-process-compose-service.ps1` installs process-compose as an auto-starting service (WinSW wrapper, no console window, restart on exit). Run it elevated with `-ProcessComposeExe` and `-ConfigFile`.

## Checklist deviations (ai-utils engineering-guides)

- **API coverage 78.1%** (goal ≥80%): `internal/config` 82.8%, `internal/history` 80.2%, `internal/logging` 84.4%, `internal/version` 100%, total 79.3%. The uncovered `internal/api` lines are upstream-error paths in the proxy/WS bridge; tracked as issue #1.
- **`/metrics`**: cheap JSON counters, not Prometheus format (accepted: no Prometheus in the Moto stack; a Prometheus exporter is issue #2).
- **Project name / alerts bell** show the default instance when "All instances" is selected (accepted: per-instance data is shown in the table/drawer; full per-instance project switching is issue #3).
- **Screenshots**: checked in under `docs/media/` and linked from the README, but not automated yet (see docs/media.md).
- **E2E depth**: Playwright runs real browser journeys against the mock stack (Chromium via system Chrome only); Firefox/WebKit, automated a11y (axe) and visual-regression layers are not set up yet.
- **Bundle budget**: frontend JS 230.57 kB raw / 74.86 kB gzip, under the 250 kB raw budget.
