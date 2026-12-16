# Config reference — process-compose-webui

Single source of truth: `config.yaml`. Checked-in example: `config.example.yaml`.
The real `config.yaml` is gitignored. Precedence: **flags > env > config file > defaults**.

## File location

1. `--config FILE` flag, or
2. `PC_WEBUI_CONFIG` env var, or
3. `./config.yaml` in the working directory if it exists, or
4. `$XDG_CONFIG_HOME/process-compose-webui/config.yaml` (default `~/.config/process-compose-webui/config.yaml`).

If no file exists anywhere, built-in defaults apply (single instance `moto`,
`http://127.0.0.1:18080/api/v1`, token from `PC_API_TOKEN`).

## Schema

```yaml
server:
  addr: "127.0.0.1:18081"   # listen address; keep 127.0.0.1, reach via Tailscale
  log_level: "info"          # silent|error|warn|info|debug|trace

ui:                          # branding; all optional
  title: "process-compose-webui"  # header + browser tab title (default)
  footer_note: ""           # extra text appended to the footer
  highlight_process: ""     # process name for the 4th summary card
  highlight_label: ""       # card label (defaults to "<process> uptime")

instances:                   # at least one; ids must be unique
  - id: moto                 # stable id; used in URLs (?instance=moto) and history-<id>.jsonl
    name: moto               # display name (defaults to id)
    label: "Moto G8"         # shown in the instance switcher (defaults to name)
    color: "#3fb97f"         # switcher accent
    api_url: "http://127.0.0.1:18080/api/v1"  # process-compose API base (http or https)
    token_env: PC_API_TOKEN_MOTO  # NAME of the env var holding the token — never the value
    # token: "…"               # or a literal token (private config.yaml only; token_env wins)
    history_path: "history-moto.jsonl"  # defaults to history-<id>.jsonl
    enabled: true            # false = hidden from the UI and not contacted
    tags: ["homelab", "moto"]

defaults:
  refresh_ms: 2000           # polling fallback interval (200–60000)
  log_limit: 100             # default log lines fetched (1–1000)
```

## Tokens

- Preferred: a token **value** goes in an env var, named by `token_env` in config, e.g. `PC_API_TOKEN_MOTO='…'`. Never in a CLI flag.
- `token:` is also supported for a literal value in `config.yaml` (which is gitignored) — e.g. for a machine where exporting env vars is awkward. The env var named by `token_env` wins when it is set. Never commit a config file containing a token.
- A token never reaches the browser: the BFF sends it as `X-PC-Token-Key` server-side.
- Missing token: the instance is listed as unauthenticated and its actions fail with 401; the UI keeps working for the other instances. This is a warning, not a crash.
- Legacy single-instance mode (no config file): `PC_API_URL` + `PC_API_TOKEN` apply to the default instance.

## Env overrides

| Env | Effect |
| --- | --- |
| `PC_WEBUI_ADDR` | Overrides `server.addr` |
| `PC_LOG_LEVEL` | Overrides `server.log_level` |
| `PC_API_URL` | Overrides the first instance's `api_url` |
| `PC_UI_TITLE` | Overrides `ui.title` |
| `PC_UI_FOOTER_NOTE` | Overrides `ui.footer_note` |
| `PC_WEBUI_CONFIG` | Config file path |

## Validation

```sh
process-compose-webui config validate --config config.yaml        # exit 0 ok, 2 invalid
process-compose-webui config validate --config config.yaml --dry-run
```

Validation checks: addr non-empty, log level known, refresh/log limits in range, at least one instance, unique ids, valid http(s) api_url. Missing tokens are reported as warnings (exit still 0).
