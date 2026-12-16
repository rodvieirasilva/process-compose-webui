package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"testing"

	"github.com/rodvieirasilva/process-compose-webui/internal/config"
	"github.com/rodvieirasilva/process-compose-webui/internal/logging"
)

// mockUpstream is a minimal process-compose fake.
func mockUpstream(t *testing.T, name string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/live", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok"})
	})
	mux.HandleFunc("/api/v1/processes", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"name": "adguard", "state": "Running", "pid": 100, "uptime": 60, "restarts": 0},
			{"name": "bot", "state": "Failed", "pid": 0, "uptime": 0, "restarts": 2},
		})
	})
	mux.HandleFunc("/api/v1/process/adguard", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"name": "adguard", "state": "Running", "command": "/opt/AdGuardHome/AdGuardHome"})
	})
	mux.HandleFunc("/api/v1/process/info/adguard", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"cpu": 1.5})
	})
	mux.HandleFunc("/api/v1/project/name", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"name": name})
	})
	mux.HandleFunc("/api/v1/project/state", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"state": "Running"})
	})
	mux.HandleFunc("/api/v1/process/logs/adguard/0/100", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{"log": "hello"}})
	})
	mux.HandleFunc("/api/v1/graph", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"nodes": []string{"adguard"}})
	})
	mux.HandleFunc("/api/v1/process/start/adguard", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok"})
	})
	mux.HandleFunc("/api/v1/process/stop/adguard", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok"})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok"})
	})
	return httptest.NewServer(mux)
}

func testServer(t *testing.T, instances []config.Instance) *Server {
	t.Helper()
	cfg := config.Config{Server: config.Server{Addr: "127.0.0.1:0", LogLevel: "silent"}, Instances: instances, Defaults: config.Defaults{RefreshMS: 2000, LogLimit: 100}}
	// Tokens are resolved by config.Load; here set them directly.
	for i := range cfg.Instances {
		cfg.Instances[i].Token = "test-token-1234567890abcdef"
		cfg.Instances[i].HasToken = true
		if cfg.Instances[i].HistoryPath == "" {
			cfg.Instances[i].HistoryPath = filepath.Join(t.TempDir(), "history-"+cfg.Instances[i].ID+".jsonl")
		}
	}
	srv, err := New(cfg, logging.New(logging.Silent), http.FileSystem(http.Dir(t.TempDir())))
	if err != nil {
		t.Fatal(err)
	}
	return srv
}

func get(t *testing.T, srv *Server, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

func TestClusterAggregatesTwoInstances(t *testing.T) {
	up1 := mockUpstream(t, "moto")
	defer up1.Close()
	up2 := mockUpstream(t, "pc2")
	defer up2.Close()
	srv := testServer(t, []config.Instance{
		{ID: "moto", Name: "moto", Label: "Moto", APIURL: up1.URL + "/api/v1", Enabled: true},
		{ID: "pc2", Name: "pc2", Label: "PC2", APIURL: up2.URL + "/api/v1", Enabled: true},
	})
	rec := get(t, srv, "/api/cluster")
	if rec.Code != http.StatusOK {
		t.Fatalf("cluster status %d: %s", rec.Code, rec.Body.String())
	}
	var cl Cluster
	if err := json.Unmarshal(rec.Body.Bytes(), &cl); err != nil {
		t.Fatal(err)
	}
	if cl.Total != 4 || cl.Running != 2 || cl.Failed != 2 || len(cl.Instances) != 2 {
		t.Fatalf("unexpected cluster: %+v", cl)
	}
}

func TestClusterOneDeadInstanceDoesNotBreakOthers(t *testing.T) {
	up1 := mockUpstream(t, "moto")
	defer up1.Close()
	srv := testServer(t, []config.Instance{
		{ID: "moto", Name: "moto", Label: "Moto", APIURL: up1.URL + "/api/v1", Enabled: true},
		{ID: "dead", Name: "dead", Label: "Dead", APIURL: "http://127.0.0.1:1/api/v1", Enabled: true},
	})
	rec := get(t, srv, "/api/cluster")
	if rec.Code != http.StatusOK {
		t.Fatalf("cluster status %d", rec.Code)
	}
	var cl Cluster
	_ = json.Unmarshal(rec.Body.Bytes(), &cl)
	if cl.Total != 2 || !cl.Instances[0].Reachable || cl.Instances[1].Reachable {
		t.Fatalf("unexpected cluster with dead instance: %+v", cl)
	}
	if cl.Instances[1].Error == "" {
		t.Fatal("dead instance should carry an error")
	}
}

func TestClusterHungInstanceTimesOut(t *testing.T) {
	old := clusterInstanceTimeout
	clusterInstanceTimeout = 150 * time.Millisecond
	t.Cleanup(func() { clusterInstanceTimeout = old })

	hung := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done() // accept the request, never answer
	}))
	defer hung.Close()
	up1 := mockUpstream(t, "moto")
	defer up1.Close()

	srv := testServer(t, []config.Instance{
		{ID: "moto", Name: "moto", Label: "Moto", APIURL: up1.URL + "/api/v1", Enabled: true},
		{ID: "hung", Name: "hung", Label: "Hung", APIURL: hung.URL + "/api/v1", Enabled: true},
	})
	start := time.Now()
	rec := get(t, srv, "/api/cluster")
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("cluster blocked for %s on a hung instance", elapsed)
	}
	var cl Cluster
	_ = json.Unmarshal(rec.Body.Bytes(), &cl)
	if cl.Total != 2 || !cl.Instances[0].Reachable {
		t.Fatalf("healthy instance lost: %+v", cl)
	}
	if cl.Instances[1].Reachable || !strings.Contains(cl.Instances[1].Error, "timed out") {
		t.Fatalf("hung instance should time out: %+v", cl.Instances[1])
	}
}

func TestProcessesPortsAggregatesAndCaches(t *testing.T) {
	var calls int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v1/processes":
			_ = json.NewEncoder(w).Encode([]map[string]any{{"name": "adguard"}, {"name": "bot"}})
		case strings.HasPrefix(r.URL.Path, "/api/v1/process/ports/"):
			atomic.AddInt32(&calls, 1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"name": "adguard", "tcp_ports": []int{5353, 8080}, "udp_ports": []int{5353, 53},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer up.Close()
	srv := testServer(t, []config.Instance{
		{ID: "moto", Name: "moto", Label: "Moto", APIURL: up.URL + "/api/v1", Enabled: true},
	})

	for i := 0; i < 2; i++ {
		rec := get(t, srv, "/api/instances/moto/processes/ports")
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
		}
		var ports map[string][]int
		if err := json.Unmarshal(rec.Body.Bytes(), &ports); err != nil {
			t.Fatal(err)
		}
		if len(ports) != 2 || len(ports["adguard"]) != 3 || ports["adguard"][0] != 5353 || ports["adguard"][2] != 53 {
			t.Fatalf("unexpected ports: %+v", ports)
		}
	}
	// Second request is served from the BFF cache: still 2 upstream calls total.
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Fatalf("expected 2 upstream port calls (one per process, cached afterwards), got %d", got)
	}
}

func TestInstancesListHidesTokens(t *testing.T) {
	up1 := mockUpstream(t, "moto")
	defer up1.Close()
	srv := testServer(t, []config.Instance{
		{ID: "moto", Name: "moto", Label: "Moto", APIURL: up1.URL + "/api/v1", Enabled: true},
	})
	rec := get(t, srv, "/api/instances")
	if strings.Contains(rec.Body.String(), "test-token") {
		t.Fatal("token leaked in /api/instances")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestVersionHealthReady(t *testing.T) {
	up1 := mockUpstream(t, "moto")
	defer up1.Close()
	srv := testServer(t, []config.Instance{
		{ID: "moto", Name: "moto", Label: "Moto", APIURL: up1.URL + "/api/v1", Enabled: true},
	})
	for _, p := range []string{"/healthz", "/readyz", "/version", "/api/version", "/metrics", "/openapi.yaml", "/llms.txt"} {
		rec := get(t, srv, p)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status %d: %s", p, rec.Code, rec.Body.String())
		}
	}
	rec := get(t, srv, "/version")
	var v map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &v)
	if _, ok := v["version"]; !ok {
		t.Fatalf("version missing version field: %s", rec.Body.String())
	}

	// The spec is generated from the route table; spot-check that real routes
	// (including one with path params) made it in.
	spec := get(t, srv, "/openapi.yaml").Body.String()
	for _, p := range []string{"/api/cluster", "/api/instances/{id}/processes", "/api/process/{name}/logs"} {
		if !strings.Contains(spec, p) {
			t.Fatalf("openapi.yaml missing %s:\n%s", p, spec)
		}
	}
}

func TestUnknownInstanceIs404Problem(t *testing.T) {
	srv := testServer(t, []config.Instance{
		{ID: "moto", Name: "moto", Label: "Moto", APIURL: "http://127.0.0.1:1/api/v1", Enabled: true},
	})
	rec := get(t, srv, "/api/instances/nope/processes")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
	var prob Problem
	_ = json.Unmarshal(rec.Body.Bytes(), &prob)
	if prob.Code != "instance_not_found" {
		t.Fatalf("expected instance_not_found, got %+v", prob)
	}
}

func TestBackwardCompatDefaultInstance(t *testing.T) {
	up1 := mockUpstream(t, "moto")
	defer up1.Close()
	srv := testServer(t, []config.Instance{
		{ID: "moto", Name: "moto", Label: "Moto", APIURL: up1.URL + "/api/v1", Enabled: true},
	})
	rec := get(t, srv, "/api/processes")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "adguard") {
		t.Fatalf("legacy /api/processes failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = get(t, srv, "/api/process/adguard")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "AdGuardHome") {
		t.Fatalf("legacy detail failed: %d %s", rec.Code, rec.Body.String())
	}
}

func TestRecordEventDedupesAndStores(t *testing.T) {
	up1 := mockUpstream(t, "moto")
	defer up1.Close()
	srv := testServer(t, []config.Instance{
		{ID: "moto", Name: "moto", Label: "Moto", APIURL: up1.URL + "/api/v1", Enabled: true},
	})
	rt := srv.instances["moto"]
	rt.recordEvent([]byte(`{"name":"adguard","state":"Running","pid":100}`))
	rt.recordEvent([]byte(`{"name":"adguard","state":"Running","pid":100}`)) // duplicate, ignored
	rt.recordEvent([]byte(`{"name":"adguard","state":"Failed","pid":0}`))
	rt.recordEvent([]byte(`not json`))
	entries, err := rt.Hist.List("adguard", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}
	if entries[0].InstanceID != "moto" || entries[0].To != "Failed" {
		t.Fatalf("unexpected newest entry: %+v", entries[0])
	}
	rec := get(t, srv, "/api/instances/moto/history?name=adguard")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Failed") {
		t.Fatalf("history endpoint failed: %d %s", rec.Code, rec.Body.String())
	}
}

func TestUnauthenticatedInstance(t *testing.T) {
	cfg := config.Config{Server: config.Server{Addr: "127.0.0.1:0"}, Instances: []config.Instance{
		{ID: "moto", Name: "moto", Label: "Moto", APIURL: "http://127.0.0.1:1/api/v1", Enabled: true, HistoryPath: filepath.Join(t.TempDir(), "h.jsonl")},
	}, Defaults: config.Defaults{RefreshMS: 2000, LogLimit: 100}}
	srv, err := New(cfg, logging.New(logging.Silent), http.FileSystem(http.Dir(t.TempDir())))
	if err != nil {
		t.Fatal(err)
	}
	rec := get(t, srv, "/api/instances/moto/processes")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d %s", rec.Code, rec.Body.String())
	}
	rec = get(t, srv, "/readyz")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("readyz with no reachable instance should be 503, got %d", rec.Code)
	}
}

func TestValidateEdgeCases(t *testing.T) {
	cfg := config.Default()
	cfg.Defaults.RefreshMS = 1
	cfg.Server.LogLevel = "bogus"
	problems := cfg.Validate()
	if len(problems) < 2 {
		t.Fatalf("expected >=2 problems, got %v", problems)
	}
}

func TestWSBridgeAndHistorySubscription(t *testing.T) {
	// Upstream WS server (gorilla) that sends one state event then stays open.
	upMux := http.NewServeMux()
	upMux.HandleFunc("/api/v1/process/states/ws", func(w http.ResponseWriter, r *http.Request) {
		up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
		c, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		_ = c.WriteMessage(websocket.TextMessage, []byte(`{"name":"adguard","state":"Running","pid":42}`))
		// keep open briefly
		time.Sleep(200 * time.Millisecond)
	})
	upMux.HandleFunc("/api/v1/process/logs/ws", func(w http.ResponseWriter, r *http.Request) {
		up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
		c, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		_ = c.WriteMessage(websocket.TextMessage, []byte("log line 1"))
		time.Sleep(200 * time.Millisecond)
	})
	up := httptest.NewServer(upMux)
	defer up.Close()
	srv := testServer(t, []config.Instance{
		{ID: "moto", Name: "moto", Label: "Moto", APIURL: up.URL + "/api/v1", Enabled: true},
	})
	// History subscription via the real WS path.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv.instances["moto"].SubscribeHistory(ctx, logging.New(logging.Silent))
	deadline := time.Now().Add(2 * time.Second)
	for {
		entries, _ := srv.instances["moto"].Hist.List("adguard", 10)
		if len(entries) > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("history subscription did not record the WS event")
		}
		time.Sleep(50 * time.Millisecond)
	}
	// Bridge: connect to the BFF WS and read the forwarded event.
	ts := httptest.NewServer(srv)
	defer ts.Close()
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/api/instances/moto/states/ws"
	dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	c, _, err := dialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial BFF ws: %v", err)
	}
	defer c.Close()
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, msg, err := c.ReadMessage()
	if err != nil {
		t.Fatalf("read bridged ws: %v", err)
	}
	if !strings.Contains(string(msg), "adguard") {
		t.Fatalf("unexpected bridged message: %s", msg)
	}
}

func TestProjectLogsGraphAndActions(t *testing.T) {
	up1 := mockUpstream(t, "moto")
	defer up1.Close()
	srv := testServer(t, []config.Instance{
		{ID: "moto", Name: "moto", Label: "Moto", APIURL: up1.URL + "/api/v1", Enabled: true},
	})
	for _, p := range []string{"/api/instances/moto/project", "/api/instances/moto/graph", "/api/instances/moto/process/adguard/logs?endOffset=0&limit=100", "/api/project", "/api/graph"} {
		rec := get(t, srv, p)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status %d: %s", p, rec.Code, rec.Body.String())
		}
	}
	for _, method := range []string{http.MethodPost, http.MethodPatch} {
		path := "/api/instances/moto/process/adguard/start"
		if method == http.MethodPatch {
			path = "/api/instances/moto/process/adguard/stop"
		}
		req := httptest.NewRequest(method, path, nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s status %d: %s", method, path, rec.Code, rec.Body.String())
		}
	}
}

func TestMetricsCountsRequests(t *testing.T) {
	up1 := mockUpstream(t, "moto")
	defer up1.Close()
	srv := testServer(t, []config.Instance{
		{ID: "moto", Name: "moto", Label: "Moto", APIURL: up1.URL + "/api/v1", Enabled: true},
	})
	_ = get(t, srv, "/healthz")
	rec := get(t, srv, "/metrics")
	if !strings.Contains(rec.Body.String(), "GET /healthz") {
		t.Fatalf("metrics should count healthz: %s", rec.Body.String())
	}
}
