package api

import (
	_ "embed"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"time"

	"github.com/rodvieirasilva/process-compose-webui/internal/mcp"
)

//go:embed llms.txt
var llmsTXT []byte

func (s *Server) routes(fs http.FileSystem) {
	m := s.mux
	// record documents a route without registering it (used for WS bridges,
	// which must not be wrapped: statusWriter hides http.Hijacker).
	record := func(pattern, summary string, opts ...routeOpt) {
		sp := newRouteSpec(pattern, summary)
		for _, o := range opts {
			o(&sp)
		}
		s.routeSpecs = append(s.routeSpecs, sp)
	}
	route := func(pattern, summary string, h http.HandlerFunc, opts ...routeOpt) {
		record(pattern, summary, opts...)
		m.HandleFunc(pattern, s.withRequestID(pattern, h))
	}

	// Ops endpoints (no instance needed)
	route("GET /healthz", "Liveness", s.healthz)
	route("GET /readyz", "Readiness (at least one instance answers /live)", s.readyz, withResponses(map[string]string{"503": "not ready"}))
	route("GET /version", "Build metadata (SemVer, commit, UTC timestamp, release URL)", s.versionHandler)
	route("GET /api/version", "Build metadata (alias of /version)", s.versionHandler)
	route("GET /api/ui", "UI branding and dashboard configuration", s.uiHandler)
	route("GET /metrics", "Cheap JSON counters (requests/errors by route, uptime)", s.metricsHandler)
	route("GET /openapi.yaml", "This spec, generated from the route table", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write(buildOpenAPI(s.routeSpecs))
	})
	route("GET /llms.txt", "Machine-readable project overview", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		_, _ = w.Write(llmsTXT)
	})
	defaultInst := ""
	if d, ok := s.Default(); ok {
		defaultInst = d.Inst.ID
	}
	mcpSrv := mcp.New(s, defaultInst)
	route("POST /mcp", "MCP Streamable HTTP JSON-RPC endpoint", mcpSrv.ServeHTTP)
	route("GET /mcp", "MCP server metadata", mcpSrv.ServeHTTP)

	// Cluster / instances
	route("GET /api/instances", "Configured instances (no tokens)", s.listInstances)
	route("GET /api/cluster", "Aggregated status + processes for all instances (one dead instance never breaks the others)", s.cluster)

	// Per-instance routes
	inst := func(pattern, summary string, build func(*InstanceRuntime) http.HandlerFunc, opts ...routeOpt) {
		route(pattern, summary, s.instanceHandler(build), append([]routeOpt{instanceNotFound()}, opts...)...)
	}
	inst("GET /api/instances/{id}/processes", "List processes of one instance", func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("GET", "/processes") })
	inst("GET /api/instances/{id}/processes/ports", "Ports of every process (BFF fans out and caches)", func(rt *InstanceRuntime) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { s.processesPorts(w, r, rt) }
	})
	inst("GET /api/instances/{id}/process/{name}", "Process detail (merges /process/:name + /process/info/:name)", func(rt *InstanceRuntime) http.HandlerFunc { return rt.processDetail })
	inst("GET /api/instances/{id}/process/{name}/ports", "Ports of one process", func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("GET", "/process/ports/{name}") })
	inst("GET /api/instances/{id}/process/{name}/logs", "Logs of one process", func(rt *InstanceRuntime) http.HandlerFunc { return rt.processLogs }, withQuery("endOffset", "limit"))
	inst("DELETE /api/instances/{id}/process/{name}/logs", "Clear logs of one process", func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("DELETE", "/process/logs/{name}") })
	inst("GET /api/instances/{id}/graph", "Dependency graph", func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("GET", "/graph") })
	inst("GET /api/instances/{id}/project", "Project name + state", func(rt *InstanceRuntime) http.HandlerFunc { return rt.project })
	inst("GET /api/instances/{id}/history", "State-transition history", func(rt *InstanceRuntime) http.HandlerFunc { return rt.getHistory }, withQuery("name", "limit"))
	inst("POST /api/instances/{id}/process/{name}/start", "Start a process", func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("POST", "/process/start/{name}") })
	inst("POST /api/instances/{id}/process/{name}/restart", "Restart a process", func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("POST", "/process/restart/{name}") })
	inst("PATCH /api/instances/{id}/process/{name}/stop", "Stop a process", func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("PATCH", "/process/stop/{name}") })
	inst("PATCH /api/instances/{id}/process/{name}/scale/{scale}", "Scale a process", func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("PATCH", "/process/scale/{name}/{scale}") })
	inst("PATCH /api/instances/{id}/processes/stop", "Stop all processes of one instance", func(rt *InstanceRuntime) http.HandlerFunc { return rt.stopAllProcesses })
	inst("POST /api/instances/{id}/project/stop", "Stop the project of one instance", func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("POST", "/project/stop") })
	inst("POST /api/instances/{id}/namespace/{name}/start", "Start a namespace", func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("POST", "/namespace/start/{name}") })
	inst("POST /api/instances/{id}/namespace/{name}/stop", "Stop a namespace", func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("POST", "/namespace/stop/{name}") })
	inst("POST /api/instances/{id}/namespace/{name}/restart", "Restart a namespace", func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("POST", "/namespace/restart/{name}") })
	record("GET /api/instances/{id}/states/ws", "WebSocket bridge to upstream /process/states/ws", instanceNotFound(), wsRoute())
	m.HandleFunc("/api/instances/{id}/states/ws", s.instanceHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.statesWS(s) }))
	record("GET /api/instances/{id}/logs/ws", "WebSocket bridge to upstream /process/logs/ws", instanceNotFound(), wsRoute())
	m.HandleFunc("/api/instances/{id}/logs/ws", s.instanceHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.logsWS(s) }))

	// Backward-compat single-instance routes (default instance)
	def := func(pattern, summary string, build func(*InstanceRuntime) http.HandlerFunc, opts ...routeOpt) {
		route(pattern, summary, s.defaultHandler(build), append([]routeOpt{noInstances(), asDeprecated()}, opts...)...)
	}
	def("GET /api/live", "Upstream liveness", func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("GET", "/live") })
	def("GET /api/processes", "List processes", func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("GET", "/processes") })
	def("GET /api/processes/ports", "Ports of every process (default instance)", func(rt *InstanceRuntime) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { s.processesPorts(w, r, rt) }
	})
	def("GET /api/process/{name}", "Process detail", func(rt *InstanceRuntime) http.HandlerFunc { return rt.processDetail })
	def("GET /api/process/{name}/ports", "Ports of one process", func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("GET", "/process/ports/{name}") })
	def("GET /api/graph", "Dependency graph", func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("GET", "/graph") })
	def("GET /api/project", "Project name + state", func(rt *InstanceRuntime) http.HandlerFunc { return rt.project })
	def("GET /api/process/{name}/logs", "Logs of one process", func(rt *InstanceRuntime) http.HandlerFunc { return rt.processLogs }, withQuery("endOffset", "limit"))
	def("DELETE /api/process/{name}/logs", "Clear logs of one process", func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("DELETE", "/process/logs/{name}") })
	def("GET /api/history", "State-transition history", func(rt *InstanceRuntime) http.HandlerFunc { return rt.getHistory }, withQuery("name", "limit"))
	def("POST /api/process/{name}/start", "Start a process", func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("POST", "/process/start/{name}") })
	def("POST /api/process/{name}/restart", "Restart a process", func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("POST", "/process/restart/{name}") })
	def("PATCH /api/process/{name}/stop", "Stop a process", func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("PATCH", "/process/stop/{name}") })
	def("PATCH /api/processes/stop", "Stop all processes", func(rt *InstanceRuntime) http.HandlerFunc { return rt.stopAllProcesses })
	def("POST /api/project/stop", "Stop the project", func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("POST", "/project/stop") })
	record("GET /api/states/ws", "WebSocket bridge to default instance states", noInstances(), wsRoute())
	m.HandleFunc("/api/states/ws", s.defaultHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.statesWS(s) }))
	record("GET /api/logs/ws", "WebSocket bridge to default instance logs", noInstances(), wsRoute())
	m.HandleFunc("/api/logs/ws", s.defaultHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.logsWS(s) }))

	m.Handle("/", spaHandler(fs))
}

// spaHandler serves the embedded frontend and falls back to index.html for
// client routes (/graph, …), so deep links and shared URLs survive a reload.
func spaHandler(fs http.FileSystem) http.Handler {
	files := http.FileServer(fs)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			files.ServeHTTP(w, r)
			return
		}
		if f, err := fs.Open(path.Clean(r.URL.Path)); err == nil {
			_ = f.Close()
			files.ServeHTTP(w, r)
			return
		}
		index, err := fs.Open("index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer index.Close()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.Copy(w, index)
	})
}

func (s *Server) instanceHandler(build func(*InstanceRuntime) http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rt, ok := s.instances[r.PathValue("id")]
		if !ok {
			writeProblem(w, http.StatusNotFound, "instance_not_found", "Unknown instance", "instance "+r.PathValue("id")+" is not configured")
			return
		}
		build(rt)(w, r)
	}
}

func (s *Server) defaultHandler(build func(*InstanceRuntime) http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rt, ok := s.Default()
		if !ok {
			writeProblem(w, http.StatusServiceUnavailable, "no_instances", "No instances configured", "configure at least one instance")
			return
		}
		build(rt)(w, r)
	}
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func (s *Server) readyz(w http.ResponseWriter, r *http.Request) {
	// Ready if at least one enabled instance answers /live, or none configured.
	ready := len(s.order) == 0
	for _, id := range s.order {
		rt := s.instances[id]
		if !rt.Inst.HasAuth() {
			continue
		}
		if _, err := rt.fetchJSON(r.Context(), "/live"); err == nil {
			ready = true
			break
		}
	}
	if !ready {
		writeProblem(w, http.StatusServiceUnavailable, "not_ready", "No instance reachable", "no configured process-compose instance answered /live")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ready", "instances": len(s.order)})
}

func (s *Server) versionHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.Version())
}

func (s *Server) uiHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.cfg.UI)
}

func (s *Server) metricsHandler(w http.ResponseWriter, r *http.Request) {
	s.metrics.mu.Lock()
	defer s.metrics.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"requests_by_route": s.metrics.Requests,
		"errors_by_route":   s.metrics.Errors,
		"upstream_errors":   s.metrics.UpstreamErrs,
		"uptime_seconds":    int64(time.Since(s.startedAt).Seconds()),
	})
}

// processDetail merges /process/:name and /process/info/:name.
func (rt *InstanceRuntime) processDetail(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	base, err := rt.fetchJSON(r.Context(), "/process/"+url.PathEscape(name))
	if err != nil {
		writeProblem(w, http.StatusBadGateway, "upstream_error", "process-compose error", err.Error())
		return
	}
	if info, err := rt.fetchJSON(r.Context(), "/process/info/"+url.PathEscape(name)); err == nil {
		for k, v := range info {
			if _, exists := base[k]; !exists {
				base[k] = v
			}
		}
	}
	// Same normalization as the list: process-compose says `status` and an
	// array namespace; the UI speaks `state`.
	writeJSON(w, http.StatusOK, normalizeProcesses([]map[string]any{base})[0])
}

func (rt *InstanceRuntime) project(w http.ResponseWriter, r *http.Request) {
	name, err1 := rt.fetchJSON(r.Context(), "/project/name")
	state, err2 := rt.fetchJSON(r.Context(), "/project/state")
	if err1 != nil && err2 != nil {
		writeProblem(w, http.StatusBadGateway, "upstream_error", "process-compose error", err1.Error())
		return
	}
	out := map[string]any{}
	for k, v := range name {
		out[k] = v
	}
	for k, v := range state {
		out[k] = v
	}
	writeJSON(w, http.StatusOK, out)
}

func (rt *InstanceRuntime) processLogs(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	endOffset := r.URL.Query().Get("endOffset")
	if endOffset == "" {
		endOffset = "0"
	}
	limit := r.URL.Query().Get("limit")
	if limit == "" {
		limit = "100"
	}
	path := "/process/logs/" + url.PathEscape(name) + "/" + url.PathEscape(endOffset) + "/" + url.PathEscape(limit)
	rt.proxy("GET", path)(w, r)
}

func (rt *InstanceRuntime) getHistory(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	limit := 100
	if v := r.URL.Query().Get("limit"); v != "" {
		_, _ = fmt.Sscanf(v, "%d", &limit)
	}
	entries, err := rt.Hist.List(name, limit)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "history_error", "History read failed", err.Error())
		return
	}
	// History entries are stored per-instance; filter is by name only.
	writeJSON(w, http.StatusOK, entries)
}

func (s *Server) listInstances(w http.ResponseWriter, r *http.Request) {
	type pub struct {
		ID       string   `json:"id"`
		Name     string   `json:"name"`
		Label    string   `json:"label"`
		Color    string   `json:"color"`
		APIURL   string   `json:"api_url"`
		Enabled  bool     `json:"enabled"`
		Tags     []string `json:"tags"`
		HasToken bool     `json:"has_token"`
	}
	var out []pub
	for _, inst := range s.Instances() {
		out = append(out, pub{ID: inst.ID, Name: inst.Name, Label: inst.Label, Color: inst.Color, APIURL: inst.APIURL, Enabled: inst.Enabled, Tags: inst.Tags, HasToken: inst.HasToken})
	}
	if out == nil {
		out = []pub{}
	}
	writeJSON(w, http.StatusOK, out)
}
