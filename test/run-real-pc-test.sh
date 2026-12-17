#!/bin/bash
# End-to-end test of the BFF against a REAL process-compose (not the mock):
# start/stop/restart a process, stop-all, project stop, ports and logs.
# Run from the repo root after `mise run build-amd64`.
set -u
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT" || exit 1

PC_BIN="$ROOT/.build/pc-real/process-compose"
PC_VERSION="v1.124.0"
if [[ ! -x "$PC_BIN" ]]; then
	echo "downloading process-compose $PC_VERSION (linux amd64)"
	mkdir -p "$(dirname "$PC_BIN")"
	curl -fsSL "https://github.com/F1bonacc1/process-compose/releases/download/$PC_VERSION/process-compose_linux_amd64.tar.gz" |
		tar xz -C "$(dirname "$PC_BIN")" || exit 1
fi
[[ -x ./process-compose-webui-linux-amd64 ]] || {
	echo "missing ./process-compose-webui-linux-amd64 - run: mise run build-amd64"
	exit 1
}

WORK=/tmp/pc-test-real
rm -rf "$WORK"
mkdir -p "$WORK"

cat >"$WORK/project.yaml" <<'YAML'
version: "0.5"
log_location: /tmp/pc-test-real/process-compose.log
log_level: info
processes:
  ticker:
    command: sleep 300
  clock:
    command: sleep 300
    depends_on:
      ticker:
        condition: process_started
YAML

cat >"$WORK/config.yaml" <<'YAML'
server: {addr: "127.0.0.1:18082", log_level: "info"}
instances:
  - {id: real, name: real, label: "Real process-compose", api_url: "http://127.0.0.1:18098", no_auth: true, history_path: "/tmp/pc-test-real/history-real.jsonl", enabled: true}
defaults: {refresh_ms: 1000, log_limit: 100}
YAML

fail=0
PC_PID=""
UI_PID=""
# shellcheck disable=SC2317
cleanup() {
	kill "${UI_PID:-}" "${PC_PID:-}" 2>/dev/null
	wait 2>/dev/null
}
trap cleanup EXIT

"$PC_BIN" up -f "$WORK/project.yaml" -p 18098 -t=false --keep-project >"$WORK/pc.out" 2>&1 &
PC_PID=$!
./process-compose-webui-linux-amd64 --config "$WORK/config.yaml" >"$WORK/ui.log" 2>&1 &
UI_PID=$!
sleep 3

BASE=http://127.0.0.1:18082/api/instances/real
check() { # check <label> <command...>
	local label="$1"
	shift
	if "$@" >"$WORK/last.out" 2>&1; then echo "PASS: $label"; else echo "FAIL: $label"; cat "$WORK/last.out"; fail=1; fi
}
check_contains() { # check_contains <label> <url> <needle>
	local label="$1" url="$2" needle="$3"
	if curl -sS --max-time 5 "$url" | grep -qF "$needle"; then echo "PASS: $label"; else echo "FAIL: $label (missing '$needle' in $url)"; fail=1; fi
}
wait_contains() { # wait_contains <label> <url> <needle> [tries]
	local label="$1" url="$2" needle="$3" tries="${4:-20}" i
	for ((i = 1; i <= tries; i++)); do
		if curl -sS --max-time 5 "$url" 2>/dev/null | grep -qF "$needle"; then
			echo "PASS: $label (after ${i} tries)"
			return 0
		fi
		sleep 0.5
	done
	echo "FAIL: $label (missing '$needle' in $url after $tries tries)"
	fail=1
}

check_contains "real instance listed" "http://127.0.0.1:18082/api/instances" '"id":"real"'
check_contains "real processes visible" "$BASE/processes" "ticker"
check_contains "real process detail" "$BASE/process/ticker" "Running"
check "real ports endpoint" curl -fsS --max-time 10 "$BASE/processes/ports"
check "real logs endpoint" curl -fsS --max-time 10 "$BASE/process/ticker/logs?endOffset=0&limit=100"

check "restart ticker" curl -fsS --max-time 10 -X POST "$BASE/process/ticker/restart"
wait_contains "ticker running after restart" "$BASE/process/ticker" '"is_running":true'
check "stop ticker" curl -fsS --max-time 10 -X PATCH "$BASE/process/ticker/stop"
wait_contains "ticker stopped" "$BASE/process/ticker" '"is_running":false'
check "start ticker" curl -fsS --max-time 10 -X POST "$BASE/process/ticker/start"
wait_contains "ticker running after start" "$BASE/process/ticker" '"is_running":true'

check "stop all processes" curl -fsS --max-time 10 -X PATCH "$BASE/processes/stop"
wait_contains "ticker stopped by stop-all" "$BASE/process/ticker" '"is_running":false'
wait_contains "clock stopped by stop-all" "$BASE/process/clock" '"is_running":false'

check "start clock" curl -fsS --max-time 10 -X POST "$BASE/process/clock/start"
wait_contains "clock running" "$BASE/process/clock" '"is_running":true'

# Project stop shuts the whole process-compose project down (the API goes away),
# so only assert the request itself.
check "project stop" curl -fsS --max-time 10 -X POST "$BASE/project/stop"

wait_contains "history recorded real transitions" "http://127.0.0.1:18082/api/instances/real/history" "ticker" 10

exit $fail
