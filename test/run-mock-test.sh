#!/bin/bash
# End-to-end test of the process-compose-webui BFF against TWO mock process-compose
# instances (moto on 18099, pc2 on 18100), plus config validate and the
# one-instance-down case. Run from the repo root. Exits non-zero on failure.
set -u
# Clean up any stale mock from a previous interrupted run.
pkill -x mockpc 2>/dev/null || true
sleep 1
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
# shellcheck disable=SC2034
TOKEN='test-token-1234567890abcdef'
mkdir -p /tmp/pc-test
HIST_MOTO=/tmp/pc-test/history-moto.jsonl
HIST_PC2=/tmp/pc-test/history-pc2.jsonl
rm -f "$HIST_MOTO" "$HIST_PC2"
CFG=/tmp/pc-test/config.yaml
cat > "$CFG" <<'YAML'
server: {addr: "127.0.0.1:18081", log_level: "info"}
instances:
  - {id: moto, name: moto, label: "Moto G8", api_url: "http://127.0.0.1:18099/api/v1", token_env: PC_API_TOKEN_MOTO, history_path: "/tmp/pc-test/history-moto.jsonl", enabled: true}
  - {id: pc2, name: pc2, label: "PC 2", api_url: "http://127.0.0.1:18100/api/v1", token_env: PC_API_TOKEN_PC2, history_path: "/tmp/pc-test/history-pc2.jsonl", enabled: true}
defaults: {refresh_ms: 2000, log_limit: 100}
YAML

cd "$ROOT/test/mock-pc" || exit 1
go build -o /tmp/pc-test/mock-pc . || exit 1
MOCK_PREFIX="" MOCK_NAME="homelab" MOCK_PORT=18099 /tmp/pc-test/mock-pc > /tmp/pc-test/mock1.log 2>&1 &
MOCK1=$!
MOCK_PREFIX="pc2-" MOCK_NAME="pc2-homelab" MOCK_PORT=18100 /tmp/pc-test/mock-pc > /tmp/pc-test/mock2.log 2>&1 &
MOCK2=$!
sleep 1
cd "$ROOT" || exit 1

# shellcheck disable=SC2034
fail=0
# shellcheck disable=SC2317
cleanup() { kill "${UI_PID:-}" "${MOCK1:-}" "${MOCK2:-}" 2>/dev/null; }
trap cleanup EXIT
check() { # check <label> <command...>
  local label="$1"; shift
  if "$@" > /tmp/pc-test/last.out 2>&1; then echo "PASS: $label"; else echo "FAIL: $label"; cat /tmp/pc-test/last.out; fail=1; fi
}
check_contains() { # check_contains <label> <url> <needle>
  local label="$1" url="$2" needle="$3"
  if curl -sS "$url" | grep -qF "$needle"; then echo "PASS: $label"; else echo "FAIL: $label (missing '$needle' in $url)"; curl -s "$url" | head -c 500; echo; fail=1; fi
}

# --- config validate ---
check "config validate ok" ./process-compose-webui-linux-amd64 config validate --config "$CFG"
PC_API_TOKEN_MOTO="$TOKEN" PC_API_TOKEN_PC2="$TOKEN" ./process-compose-webui-linux-amd64 config validate --config "$CFG" --dry-run > /tmp/pc-test/validate.out 2>&1
if grep -q "config ok: 2 instance(s)" /tmp/pc-test/validate.out; then echo "PASS: config validate --dry-run"; else echo "FAIL: config validate --dry-run"; cat /tmp/pc-test/validate.out; fail=1; fi
printf 'instances: [{id: moto, api_url: "not-a-url"}]\n' > /tmp/pc-test/bad.yaml
if ./process-compose-webui-linux-amd64 config validate --config /tmp/pc-test/bad.yaml > /dev/null 2>&1; then echo "FAIL: bad config should exit 2"; fail=1; else echo "PASS: bad config exits 2"; fi

# --- start UI with 2 instances ---
PC_API_TOKEN_MOTO="$TOKEN" PC_API_TOKEN_PC2="$TOKEN" \
  ./process-compose-webui-linux-amd64 --config "$CFG" > /tmp/pc-test/ui.log 2>&1 &
UI_PID=$!
sleep 2

check_contains "version endpoint" "http://127.0.0.1:18081/version" "v0.1.0"
check_contains "healthz" "http://127.0.0.1:18081/healthz" '"status":"ok"'
check_contains "instances list (2)" "http://127.0.0.1:18081/api/instances" '"id":"pc2"'
check_contains "instances list hides token" "http://127.0.0.1:18081/api/instances" '"has_token":true'
if curl -fsS http://127.0.0.1:18081/api/instances | grep -qF "$TOKEN"; then echo "FAIL: token leaked in /api/instances"; fail=1; else echo "PASS: token absent from /api/instances"; fi
check_contains "cluster aggregates (6 total)" "http://127.0.0.1:18081/api/cluster" '"total":6'
check_contains "cluster has moto" "http://127.0.0.1:18081/api/cluster" '"id":"moto"'
check_contains "cluster has pc2" "http://127.0.0.1:18081/api/cluster" '"id":"pc2"'
check_contains "per-instance processes (moto)" "http://127.0.0.1:18081/api/instances/moto/processes" "adguard"
check_contains "per-instance processes (pc2)" "http://127.0.0.1:18081/api/instances/pc2/processes" "pc2-adguard"
check_contains "legacy default route still works" "http://127.0.0.1:18081/api/processes" "adguard"
check_contains "process detail merges info (cpu)" "http://127.0.0.1:18081/api/instances/moto/process/adguard" '"cpu":2.5'
check_contains "graph" "http://127.0.0.1:18081/api/instances/moto/graph" "telegram-bot"
check_contains "project" "http://127.0.0.1:18081/api/instances/moto/project" "homelab"
check_contains "logs" "http://127.0.0.1:18081/api/instances/moto/process/adguard/logs?endOffset=0&limit=100" "AdGuard Home started"
check_contains "frontend served" "http://127.0.0.1:18081/" "process-compose-webui"
check_contains "spa deep link (reload-safe)" "http://127.0.0.1:18081/graph" "process-compose-webui"
check_contains "unknown instance is 404 problem" "http://127.0.0.1:18081/api/instances/nope/processes" "instance_not_found"
check_contains "api version alias" "http://127.0.0.1:18081/api/version" '"version"'
check_contains "metrics counters" "http://127.0.0.1:18081/metrics" "requests_by_route"
check_contains "openapi generated from routes" "http://127.0.0.1:18081/openapi.yaml" '/api/instances/{id}/processes'
check_contains "llms.txt served" "http://127.0.0.1:18081/llms.txt" "process-compose-webui"
check_contains "process ports" "http://127.0.0.1:18081/api/instances/moto/process/adguard/ports" "5353"
check_contains "legacy live" "http://127.0.0.1:18081/api/live" "ok"
check_contains "legacy process detail" "http://127.0.0.1:18081/api/process/adguard" "adguard"
check_contains "legacy graph" "http://127.0.0.1:18081/api/graph" "telegram-bot"
check_contains "legacy project" "http://127.0.0.1:18081/api/project" "homelab"
check_contains "legacy history" "http://127.0.0.1:18081/api/history" "telegram-bot"

# The SPA must actually render: svelte-check and vite build are static and cannot
# catch runtime errors (e.g. a missing QueryClient context = blank screen).
CHROME_BIN="$(command -v chromium || command -v chromium-browser || command -v google-chrome || true)"
if [ -n "$CHROME_BIN" ]; then
  if timeout 30 "$CHROME_BIN" --headless=new --no-sandbox --disable-gpu \
      --virtual-time-budget=5000 --dump-dom "http://127.0.0.1:18081/?instance=all" \
      > /tmp/pc-test/dom.html 2>/dev/null &&
    grep -qF "process-compose-webui" /tmp/pc-test/dom.html &&
    grep -qF "adguard" /tmp/pc-test/dom.html &&
    ! grep -qF "QueryClient was not found" /tmp/pc-test/dom.html; then
    echo "PASS: app renders in a browser"
  else
    echo "FAIL: app renders in a browser (blank screen or runtime error)"
    head -c 500 /tmp/pc-test/dom.html
    echo
    fail=1
  fi
else
  echo "SKIP: app renders in a browser (no chromium/google-chrome installed)"
fi

check "start proxy (pc2)" curl -fsS -X POST http://127.0.0.1:18081/api/instances/pc2/process/pc2-telegram-bot/start
check "restart proxy (moto)" curl -fsS -X POST http://127.0.0.1:18081/api/instances/moto/process/adguard/restart
check "stop proxy (moto)" curl -fsS -X PATCH http://127.0.0.1:18081/api/instances/moto/process/adguard/stop
check_contains "actions recorded by mock" "http://127.0.0.1:18100/__actions" "start:pc2-telegram-bot"

# History: mock WS emits adguard Running + telegram-bot Failed on connect.
sleep 2
check_contains "history recorded (moto)" "http://127.0.0.1:18081/api/instances/moto/history" "telegram-bot"
check_contains "history has crash tail" "http://127.0.0.1:18081/api/instances/moto/history?name=telegram-bot" "token missing"

# WS bridge per instance.
if node -e '
const ws = new WebSocket("ws://127.0.0.1:18081/api/instances/moto/states/ws");
ws.onmessage = (e) => { console.log("WS frame:", e.data); process.exit(0); };
ws.onerror = (e) => { console.error("WS error", e.message); process.exit(1); };
setTimeout(() => { console.error("WS timeout"); process.exit(1); }, 5000);
' > /tmp/pc-test/ws.out 2>&1; then echo "PASS: per-instance states WS bridge"; cat /tmp/pc-test/ws.out; else echo "FAIL: per-instance states WS bridge"; cat /tmp/pc-test/ws.out; fail=1; fi

# Logs WS bridge per instance.
if node -e '
const ws = new WebSocket("ws://127.0.0.1:18081/api/instances/moto/logs/ws?name=adguard");
ws.onmessage = (e) => { console.log("WS frame:", e.data); process.exit(0); };
ws.onerror = (e) => { console.error("WS error", e.message); process.exit(1); };
setTimeout(() => { console.error("WS timeout"); process.exit(1); }, 5000);
' > /tmp/pc-test/logs-ws.out 2>&1; then echo "PASS: per-instance logs WS bridge"; cat /tmp/pc-test/logs-ws.out; else echo "FAIL: per-instance logs WS bridge"; cat /tmp/pc-test/logs-ws.out; fail=1; fi

# Browser E2E (Playwright): real user journeys, failing on console errors.
if [ -n "${CHROME_BIN:-}" ]; then
  if (cd frontend && CHROME_BIN="$CHROME_BIN" E2E_BASE_URL="http://127.0.0.1:18081" npx playwright test); then
    echo "PASS: browser e2e (playwright)"
  else
    echo "FAIL: browser e2e (playwright)"
    fail=1
  fi
else
  echo "SKIP: browser e2e (playwright) (no chromium/google-chrome installed)"
fi

# --- one instance down must not break the other ---
kill $MOCK2; sleep 1
check_contains "cluster survives pc2 down" "http://127.0.0.1:18081/api/cluster" '"total":3'
check_contains "cluster marks pc2 unreachable" "http://127.0.0.1:18081/api/cluster" '"reachable":false'
check_contains "moto still serves" "http://127.0.0.1:18081/api/instances/moto/processes" "adguard"

# History persistence across a UI restart.
kill $UI_PID; sleep 1
PC_API_TOKEN_MOTO="$TOKEN" PC_API_TOKEN_PC2="$TOKEN" \
  ./process-compose-webui-linux-amd64 --config "$CFG" > /tmp/pc-test/ui2.log 2>&1 &
UI_PID=$!
sleep 2
check_contains "history persists after restart" "http://127.0.0.1:18081/api/instances/moto/history?name=telegram-bot" "token missing"

# Mutating routes: namespaces, legacy aliases, stop-all, project stop.
check "namespace start proxy (moto)" curl -fsS -X POST http://127.0.0.1:18081/api/instances/moto/namespace/default/start
check "namespace restart proxy (moto)" curl -fsS -X POST http://127.0.0.1:18081/api/instances/moto/namespace/default/restart
check "namespace stop proxy (moto)" curl -fsS -X POST http://127.0.0.1:18081/api/instances/moto/namespace/default/stop
check "legacy start" curl -fsS -X POST http://127.0.0.1:18081/api/process/adguard/start
check "legacy restart" curl -fsS -X POST http://127.0.0.1:18081/api/process/adguard/restart
check "legacy stop" curl -fsS -X PATCH http://127.0.0.1:18081/api/process/adguard/stop
check "stop all proxy (moto)" curl -fsS -X PATCH http://127.0.0.1:18081/api/instances/moto/processes/stop
check "project stop proxy (moto)" curl -fsS -X POST http://127.0.0.1:18081/api/instances/moto/project/stop
check "legacy stop all" curl -fsS -X PATCH http://127.0.0.1:18081/api/processes/stop
check "legacy project stop" curl -fsS -X POST http://127.0.0.1:18081/api/project/stop

# Token must not appear in any frontend bundle or be sent to the browser.
if grep -rqF "$TOKEN" frontend/dist/; then echo "FAIL: token found in frontend/dist"; grep -rlF "$TOKEN" frontend/dist/; fail=1; else echo "PASS: token absent from frontend/dist"; fi
if grep -rqF "X-PC-Token-Key" frontend/dist/; then echo "FAIL: token header name in frontend bundle"; fail=1; else echo "PASS: token header absent from frontend bundle"; fi

kill $UI_PID $MOCK1 2>/dev/null
exit $fail
