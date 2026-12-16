---
name: process-compose-webui
description: Control and monitor multi-instance process-compose clusters through the process-compose-webui aggregator (MCP, HTTP API, or CLI).
---

# process-compose-webui

`process-compose-webui` aggregates N independent `process-compose` instances behind one dashboard, REST API, and MCP server — so individual hosts do not need to run their own MCP servers.

## Quick start (MCP)

### Streamable HTTP

Connect any MCP-compatible client to:

- `POST http://<host>:18081/mcp` (or `http://processes.home.arpa/mcp` when behind Caddy)

### Stdio

```sh
process-compose-webui mcp --config /path/to/config.yaml
```

## Available MCP tools

| Tool | Read-only | Description |
| :--- | :---: | :--- |
| `cluster_status` | yes | Aggregated status + processes across all configured instances |
| `process_list` | yes | List processes for an `instance` (or `"all"`) |
| `process_get` | yes | Detailed info for `process` on `instance` |
| `process_ports` | yes | Open ports for `process` |
| `process_logs` | yes | Recent logs (`end_offset`, `limit`) |
| `process_logs_search` | yes | Case-insensitive term search over recent logs (`query`) |
| `process_history` | yes | Recorded state transitions & crash tails |
| `project_state` | yes | Project name & state |
| `project_is_ready` | yes | Check if at least one instance is reachable |
| `project_dependency_graph` | yes | Dependency graph |
| `process_start` | no | Start a stopped process |
| `process_stop` | no | Stop a running process |
| `process_restart` | no | Restart a process |
| `process_scale` | no | Scale a process (`scale`) |
| `process_logs_truncate` | no | Clear logs for a process |

All per-instance tools accept an optional `instance` argument (defaulting to the first configured instance).

## REST API & Discovery

- OpenAPI spec: `GET /openapi.yaml`
- Machine-readable overview: `GET /llms.txt`
- Cluster summary: `GET /api/cluster`
- Per-instance routes: `/api/instances/{id}/processes`, `/api/instances/{id}/process/{name}/{start|stop|restart}`
- Health & metadata: `GET /healthz`, `GET /readyz`, `GET /version`, `GET /api/ui`
