package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func fakeAPI() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/cluster", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"total":2,"running":2,"stopped":0,"failed":0}`))
	})
	mux.HandleFunc("GET /api/instances/moto/processes", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"name":"adguard","state":"Running"}]`))
	})
	mux.HandleFunc("GET /api/instances/moto/process/adguard", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"name":"adguard","state":"Running"}`))
	})
	mux.HandleFunc("GET /api/instances/moto/process/adguard/ports", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"tcp":[53]}`))
	})
	mux.HandleFunc("GET /api/instances/moto/process/adguard/logs", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"logs":["boot ok","listening on 53","error: timeout"]}`))
	})
	mux.HandleFunc("DELETE /api/instances/moto/process/adguard/logs", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"truncated":true}`))
	})
	mux.HandleFunc("POST /api/instances/moto/process/adguard/start", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":"started"}`))
	})
	mux.HandleFunc("PATCH /api/instances/moto/process/adguard/stop", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":"stopped"}`))
	})
	mux.HandleFunc("POST /api/instances/moto/process/adguard/restart", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":"restarted"}`))
	})
	mux.HandleFunc("PATCH /api/instances/moto/process/adguard/scale/2", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"scale":2}`))
	})
	mux.HandleFunc("GET /api/instances/moto/history", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"name":"adguard","to":"Running"}]`))
	})
	mux.HandleFunc("GET /api/instances/moto/project", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"name":"homelab"}`))
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":"ready"}`))
	})
	mux.HandleFunc("GET /api/instances/moto/graph", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"nodes":["adguard"]}`))
	})
	return mux
}

func TestMCPHTTPAndTools(t *testing.T) {
	srv := New(fakeAPI(), "moto")

	// GET metadata
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/mcp", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "process-compose-webui") {
		t.Fatalf("unexpected GET /mcp: %d %s", rec.Code, rec.Body.String())
	}

	// tools/list
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "process_logs_search") {
		t.Fatalf("unexpected tools/list: %d %s", rec.Code, rec.Body.String())
	}

	// tools/call across all tools
	cases := []struct {
		name    string
		args    map[string]any
		want    string
		wantErr bool
	}{
		{"cluster_status", map[string]any{}, `"total":2`, false},
		{"process_list", map[string]any{}, `adguard`, false},
		{"process_list", map[string]any{"instance": "all"}, `"total":2`, false},
		{"process_get", map[string]any{"process": "adguard"}, `Running`, false},
		{"process_start", map[string]any{"process": "adguard"}, `started`, false},
		{"process_stop", map[string]any{"process": "adguard"}, `stopped`, false},
		{"process_restart", map[string]any{"process": "adguard"}, `restarted`, false},
		{"process_scale", map[string]any{"process": "adguard", "scale": float64(2)}, `"scale":2`, false},
		{"process_ports", map[string]any{"process": "adguard"}, `53`, false},
		{"process_logs", map[string]any{"process": "adguard"}, `listening on 53`, false},
		{"process_logs_search", map[string]any{"process": "adguard", "query": "timeout"}, `3: error: timeout`, false},
		{"process_logs_search", map[string]any{"process": "adguard", "query": "nope"}, `no matching log lines`, false},
		{"process_logs_truncate", map[string]any{"process": "adguard"}, `truncated`, false},
		{"process_history", map[string]any{"process": "adguard"}, `adguard`, false},
		{"project_state", map[string]any{}, `homelab`, false},
		{"project_is_ready", map[string]any{}, `ready`, false},
		{"project_dependency_graph", map[string]any{}, `nodes`, false},
		{"process_get", map[string]any{}, `missing required argument`, true},
		{"unknown_tool", map[string]any{}, `unknown tool`, true},
	}
	for _, tc := range cases {
		payload, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0", "id": 2, "method": "tools/call",
			"params": map[string]any{"name": tc.name, "arguments": tc.args},
		})
		rec = httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(payload)))
		var resp struct {
			Result struct {
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
				IsError bool `json:"isError"`
			} `json:"result"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if resp.Result.IsError != tc.wantErr {
			t.Fatalf("%s: isError=%v want=%v text=%v", tc.name, resp.Result.IsError, tc.wantErr, resp.Result.Content)
		}
		if len(resp.Result.Content) == 0 || !strings.Contains(resp.Result.Content[0].Text, tc.want) {
			t.Fatalf("%s: got %+v, want %q", tc.name, resp.Result.Content, tc.want)
		}
	}
}

func TestMCPStdio(t *testing.T) {
	srv := New(fakeAPI(), "moto")
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize"}` + "\n" +
		`{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n" +
		`{"jsonrpc":"2.0","id":2,"method":"ping"}` + "\n" +
		`{"jsonrpc":"2.0","id":3,"method":"unknown/method"}` + "\n")
	var out bytes.Buffer
	if err := srv.ServeStdio(context.Background(), in, &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 responses (notification ignored), got %d: %s", len(lines), out.String())
	}
	if !strings.Contains(lines[0], protocolVersion) || !strings.Contains(lines[2], "method not found") {
		t.Fatalf("unexpected stdio output: %s", out.String())
	}
}
