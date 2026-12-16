package api

import (
	_ "embed"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

//go:embed openapi.yaml
var openapiYAML []byte

//go:embed llms.txt
var llmsTXT []byte

func (s *Server) routes(fs http.FileSystem) {
	m := s.mux
	wrap := func(route string, h http.HandlerFunc) http.HandlerFunc {
		return s.withRequestID(route, h)
	}
	// Ops endpoints (no instance needed)
	m.HandleFunc("GET /healthz", wrap("GET /healthz", s.healthz))
	m.HandleFunc("GET /readyz", wrap("GET /readyz", s.readyz))
	m.HandleFunc("GET /version", wrap("GET /version", s.versionHandler))
	m.HandleFunc("GET /api/version", wrap("GET /api/version", s.versionHandler))
	m.HandleFunc("GET /metrics", wrap("GET /metrics", s.metricsHandler))
	m.HandleFunc("GET /openapi.yaml", wrap("GET /openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write(openapiYAML)
	}))
	m.HandleFunc("GET /llms.txt", wrap("GET /llms.txt", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		_, _ = w.Write(llmsTXT)
	}))
	// Cluster / instances
	m.HandleFunc("GET /api/instances", wrap("GET /api/instances", s.listInstances))
	m.HandleFunc("GET /api/cluster", wrap("GET /api/cluster", s.cluster))

	// Per-instance routes
	m.HandleFunc("GET /api/instances/{id}/processes", wrap("GET /api/instances/{id}/processes", s.instanceHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("GET", "/processes") })))
	m.HandleFunc("GET /api/instances/{id}/process/{name}", wrap("GET /api/instances/{id}/process/{name}", s.instanceHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.processDetail })))
	m.HandleFunc("GET /api/instances/{id}/process/{name}/ports", wrap("GET /api/instances/{id}/process/{name}/ports", s.instanceHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("GET", "/process/ports/{name}") })))
	m.HandleFunc("GET /api/instances/{id}/process/{name}/logs", wrap("GET /api/instances/{id}/process/{name}/logs", s.instanceHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.processLogs })))
	m.HandleFunc("DELETE /api/instances/{id}/process/{name}/logs", wrap("DELETE /api/instances/{id}/process/{name}/logs", s.instanceHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("DELETE", "/process/logs/{name}") })))
	m.HandleFunc("GET /api/instances/{id}/graph", wrap("GET /api/instances/{id}/graph", s.instanceHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("GET", "/graph") })))
	m.HandleFunc("GET /api/instances/{id}/project", wrap("GET /api/instances/{id}/project", s.instanceHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.project })))
	m.HandleFunc("GET /api/instances/{id}/history", wrap("GET /api/instances/{id}/history", s.instanceHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.getHistory })))
	m.HandleFunc("POST /api/instances/{id}/process/{name}/start", wrap("POST /api/instances/{id}/process/{name}/start", s.instanceHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("POST", "/process/start/{name}") })))
	m.HandleFunc("POST /api/instances/{id}/process/{name}/restart", wrap("POST /api/instances/{id}/process/{name}/restart", s.instanceHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("POST", "/process/restart/{name}") })))
	m.HandleFunc("PATCH /api/instances/{id}/process/{name}/stop", wrap("PATCH /api/instances/{id}/process/{name}/stop", s.instanceHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("PATCH", "/process/stop/{name}") })))
	m.HandleFunc("PATCH /api/instances/{id}/processes/stop", wrap("PATCH /api/instances/{id}/processes/stop", s.instanceHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("PATCH", "/processes/stop") })))
	m.HandleFunc("POST /api/instances/{id}/project/stop", wrap("POST /api/instances/{id}/project/stop", s.instanceHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("POST", "/project/stop") })))
	m.HandleFunc("POST /api/instances/{id}/namespace/{name}/start", wrap("POST /api/instances/{id}/namespace/{name}/start", s.instanceHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("POST", "/namespace/start/{name}") })))
	m.HandleFunc("POST /api/instances/{id}/namespace/{name}/stop", wrap("POST /api/instances/{id}/namespace/{name}/stop", s.instanceHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("POST", "/namespace/stop/{name}") })))
	m.HandleFunc("POST /api/instances/{id}/namespace/{name}/restart", wrap("POST /api/instances/{id}/namespace/{name}/restart", s.instanceHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("POST", "/namespace/restart/{name}") })))
	m.HandleFunc("/api/instances/{id}/states/ws", s.instanceHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.statesWS(s) }))
	m.HandleFunc("/api/instances/{id}/logs/ws", s.instanceHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.logsWS(s) }))

	// Backward-compat single-instance routes (default instance)
	m.HandleFunc("GET /api/live", wrap("GET /api/live", s.defaultHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("GET", "/live") })))
	m.HandleFunc("GET /api/processes", wrap("GET /api/processes", s.defaultHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("GET", "/processes") })))
	m.HandleFunc("GET /api/process/{name}", wrap("GET /api/process/{name}", s.defaultHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.processDetail })))
	m.HandleFunc("GET /api/process/{name}/ports", wrap("GET /api/process/{name}/ports", s.defaultHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("GET", "/process/ports/{name}") })))
	m.HandleFunc("GET /api/graph", wrap("GET /api/graph", s.defaultHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("GET", "/graph") })))
	m.HandleFunc("GET /api/project", wrap("GET /api/project", s.defaultHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.project })))
	m.HandleFunc("GET /api/process/{name}/logs", wrap("GET /api/process/{name}/logs", s.defaultHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.processLogs })))
	m.HandleFunc("DELETE /api/process/{name}/logs", wrap("DELETE /api/process/{name}/logs", s.defaultHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("DELETE", "/process/logs/{name}") })))
	m.HandleFunc("GET /api/history", wrap("GET /api/history", s.defaultHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.getHistory })))
	m.HandleFunc("POST /api/process/{name}/start", wrap("POST /api/process/{name}/start", s.defaultHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("POST", "/process/start/{name}") })))
	m.HandleFunc("POST /api/process/{name}/restart", wrap("POST /api/process/{name}/restart", s.defaultHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("POST", "/process/restart/{name}") })))
	m.HandleFunc("PATCH /api/process/{name}/stop", wrap("PATCH /api/process/{name}/stop", s.defaultHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("PATCH", "/process/stop/{name}") })))
	m.HandleFunc("PATCH /api/processes/stop", wrap("PATCH /api/processes/stop", s.defaultHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("PATCH", "/processes/stop") })))
	m.HandleFunc("POST /api/project/stop", wrap("POST /api/project/stop", s.defaultHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.proxy("POST", "/project/stop") })))
	m.HandleFunc("/api/states/ws", s.defaultHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.statesWS(s) }))
	m.HandleFunc("/api/logs/ws", s.defaultHandler(func(rt *InstanceRuntime) http.HandlerFunc { return rt.logsWS(s) }))

	m.Handle("/", http.FileServer(fs))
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
	writeJSON(w, http.StatusOK, base)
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
