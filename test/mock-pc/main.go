// Command mock-pc is a tiny fake process-compose API used to test the
// process-compose-webui BFF without a real Moto. It implements only the endpoints the
// BFF uses. Run: go run . (listens on 127.0.0.1:18099, token "test-token-1234567890abcdef")
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const token = "test-token-1234567890abcdef"

var (
	mu      sync.Mutex
	actions []string
	// MOCK_PORT (default 18099), MOCK_PREFIX (default ""), MOCK_NAME (default "homelab")
	port   = envOr("MOCK_PORT", "18099")
	prefix = envOr("MOCK_PREFIX", "")
	proj   = envOr("MOCK_NAME", "homelab")
	states = map[string]string{}
)

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func init() {
	for _, n := range []string{"adguard", "telegram-bot", "process-compose-webui"} {
		states[prefix+n] = map[string]string{"adguard": "Running", "telegram-bot": "Stopped", "process-compose-webui": "Running"}[n]
	}
}

var upgrader = websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}

func auth(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get("X-PC-Token-Key") != token {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func main() {
	mux := http.NewServeMux()

	mux.HandleFunc("/api/v1/live", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		writeJSON(w, map[string]any{"status": "ok"})
	})

	mux.HandleFunc("/api/v1/processes", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		var out []map[string]any
		for name, st := range states {
			out = append(out, map[string]any{
				"name": name, "namespace": "default", "state": st,
				"pid": 1000 + len(name), "uptime": 3600, "restarts": 0,
				"is_ready": "Ready", "has_ready_probe": true,
			})
		}
		writeJSON(w, out)
	})

	mux.HandleFunc("/api/v1/process/", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		rest := strings.TrimPrefix(r.URL.Path, "/api/v1/process/")
		parts := strings.Split(rest, "/")
		// /process/logs/:name/:endOffset/:limit
		if parts[0] == "logs" {
			name := parts[1]
			writeJSON(w, []string{
				"2026-12-16T12:00:00Z [info] AdGuard Home started",
				"\x1b[32m[info]\x1b[0m listening on 127.0.0.1:5353",
				`{"level":"info","msg":"query processed","client":"192.168.1.10"}`,
				"2026-12-16T12:00:01Z [info] " + name + " ready",
			})
			return
		}
		// /process/info/:name
		if parts[0] == "info" {
			writeJSON(w, map[string]any{"cpu": 2.5, "mem": 42})
			return
		}
		// /process/ports/:name
		if parts[0] == "ports" {
			writeJSON(w, map[string]any{"ports": []int{5353, 8080}})
			return
		}
		// /process/start|restart|stop/:name handled below (POST/PATCH)
		// /process/:name
		name := parts[0]
		mu.Lock()
		st := states[name]
		mu.Unlock()
		writeJSON(w, map[string]any{
			"name": name, "namespace": "default", "state": st,
			"pid": 1000 + len(name), "uptime": 3600, "restarts": 0,
			"command":     "/opt/AdGuardHome/AdGuardHome --no-check-update",
			"working_dir": "/opt/AdGuardHome",
			"environment": []string{"PC_API_TOKEN=test-token-1234567890abcdef", "LOG_LEVEL=info"},
			"depends_on":  map[string]any{},
			"restart":     "always",
		})
	})

	mux.HandleFunc("/api/v1/process/start/", func(w http.ResponseWriter, r *http.Request) {
		record(w, r, "start")
	})
	mux.HandleFunc("/api/v1/process/restart/", func(w http.ResponseWriter, r *http.Request) {
		record(w, r, "restart")
	})
	mux.HandleFunc("/api/v1/process/stop/", func(w http.ResponseWriter, r *http.Request) {
		record(w, r, "stop")
	})
	mux.HandleFunc("/api/v1/processes/stop", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		mu.Lock()
		actions = append(actions, "stop-all")
		for k := range states {
			states[k] = "Stopped"
		}
		mu.Unlock()
		writeJSON(w, map[string]any{"status": "ok"})
	})
	for _, act := range []string{"start", "stop", "restart"} {
		mux.HandleFunc("/api/v1/namespace/"+act+"/", func(w http.ResponseWriter, r *http.Request) {
			if !auth(w, r) {
				return
			}
			writeJSON(w, map[string]any{"status": "ok"})
		})
	}
	mux.HandleFunc("/api/v1/process/states/ws", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-PC-Token-Key") != token {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		// Emit one transition, then keep the connection open.
		_ = conn.WriteJSON(map[string]any{"name": "adguard", "state": "Running", "pid": 1007})
		time.Sleep(200 * time.Millisecond)
		_ = conn.WriteJSON(map[string]any{"name": "telegram-bot", "state": "Failed", "pid": 0, "stderr_tail": "panic: token missing"})
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	})
	mux.HandleFunc("/api/v1/process/logs/ws", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-PC-Token-Key") != token {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.WriteMessage(websocket.TextMessage, []byte("live log line from "+r.URL.Query().Get("name")))
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	})
	mux.HandleFunc("/api/v1/graph", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		writeJSON(w, map[string]any{
			"nodes": []map[string]any{{"name": "adguard"}, {"name": "telegram-bot"}, {"name": "process-compose-webui"}},
			"edges": []map[string]any{{"from": "adguard", "to": "telegram-bot"}, {"from": "adguard", "to": "process-compose-webui"}},
		})
	})
	mux.HandleFunc("/api/v1/project/name", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		writeJSON(w, map[string]any{"name": proj})
	})
	mux.HandleFunc("/api/v1/project/state", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		writeJSON(w, map[string]any{"state": "Running"})
	})
	mux.HandleFunc("/api/v1/project/stop", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		mu.Lock()
		actions = append(actions, "project-stop")
		mu.Unlock()
		writeJSON(w, map[string]any{"status": "ok"})
	})
	// Test hook: list recorded actions.
	mux.HandleFunc("/__actions", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		writeJSON(w, actions)
	})

	fmt.Println("mock process-compose on 127.0.0.1:" + port)
	log.Fatal(http.ListenAndServe("127.0.0.1:"+port, mux))
}

func record(w http.ResponseWriter, r *http.Request, action string) {
	if !auth(w, r) {
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/api/v1/process/"+action+"/")
	mu.Lock()
	actions = append(actions, action+":"+name)
	if action == "start" || action == "restart" {
		states[name] = "Running"
	} else if action == "stop" {
		states[name] = "Stopped"
	}
	mu.Unlock()
	writeJSON(w, map[string]any{"status": "ok"})
}
