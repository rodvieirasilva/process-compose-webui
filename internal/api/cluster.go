package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// clusterInstanceTimeout bounds one instance's contribution to /api/cluster:
// a hung upstream (TCP accepted, no response) must not block the whole view.
// Overridden in tests.
var clusterInstanceTimeout = 5 * time.Second

// ClusterInstance is one instance's summary in /api/cluster.
type ClusterInstance struct {
	ID        string           `json:"id"`
	Name      string           `json:"name"`
	Label     string           `json:"label"`
	Color     string           `json:"color"`
	Reachable bool             `json:"reachable"`
	Error     string           `json:"error,omitempty"`
	Running   int              `json:"running"`
	Stopped   int              `json:"stopped"`
	Failed    int              `json:"failed"`
	Processes []map[string]any `json:"processes"`
}

// Cluster is the aggregated response of GET /api/cluster.
type Cluster struct {
	Instances []ClusterInstance `json:"instances"`
	Running   int               `json:"running"`
	Stopped   int               `json:"stopped"`
	Failed    int               `json:"failed"`
	Total     int               `json:"total"`
}

// cluster aggregates all instances in one call so the frontend does not
// do N+1 waterfalls. One dead or hung instance never breaks the others.
func (s *Server) cluster(w http.ResponseWriter, r *http.Request) {
	out := Cluster{Instances: make([]ClusterInstance, len(s.order))}
	var wg sync.WaitGroup
	for i, id := range s.order {
		wg.Add(1)
		go func(i int, id string) {
			defer wg.Done()
			rt := s.instances[id]
			ci := ClusterInstance{
				ID: id, Name: rt.Inst.Name, Label: rt.Inst.Label, Color: rt.Inst.Color,
				Processes: []map[string]any{},
			}
			ctx, cancel := context.WithTimeout(r.Context(), clusterInstanceTimeout)
			defer cancel()
			procs, err := rt.fetchProcesses(r.WithContext(ctx))
			if err != nil {
				if errors.Is(err, context.DeadlineExceeded) {
					ci.Error = "timed out after " + clusterInstanceTimeout.String()
				} else {
					ci.Error = err.Error()
				}
				out.Instances[i] = ci
				return
			}
			ci.Reachable = true
			for _, p := range procs {
				ci.Processes = append(ci.Processes, p)
				state, _ := p["state"].(string)
				switch strings.ToLower(state) {
				case "running":
					ci.Running++
				case "failed", "error":
					ci.Failed++
				default:
					ci.Stopped++
				}
			}
			out.Instances[i] = ci
		}(i, id)
	}
	wg.Wait()
	for _, ci := range out.Instances {
		out.Running += ci.Running
		out.Stopped += ci.Stopped
		out.Failed += ci.Failed
		out.Total += len(ci.Processes)
	}
	writeJSON(w, http.StatusOK, out)
}

func (rt *InstanceRuntime) fetchProcesses(r *http.Request) ([]map[string]any, error) {
	if !rt.Inst.HasAuth() {
		return nil, errUnauthenticated(rt)
	}
	u := strings.TrimSuffix(rt.Inst.APIURL, "/") + "/processes"
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	if rt.Inst.HasToken {
		req.Header.Set("X-PC-Token-Key", rt.Inst.Token)
	}
	resp, err := rt.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errUpstreamStatus(resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var arr []map[string]any
	if err := json.Unmarshal(body, &arr); err == nil {
		return normalizeProcesses(arr), nil
	}
	// process-compose v1.x wraps the array in {"data": [...]}.
	var wrapped struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &wrapped); err == nil && wrapped.Data != nil {
		return normalizeProcesses(wrapped.Data), nil
	}
	// Some versions return a map keyed by name.
	var m map[string]map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		return nil, err
	}
	for name, p := range m {
		if _, ok := p["name"]; !ok {
			p["name"] = name
		}
		arr = append(arr, p)
	}
	return normalizeProcesses(arr), nil
}

func normalizeProcesses(arr []map[string]any) []map[string]any {
	for _, p := range arr {
		if p["state"] == nil && p["status"] != nil {
			p["state"] = p["status"]
		}
		if ns, ok := p["namespace"].([]any); ok && len(ns) > 0 {
			p["namespace"] = ns[0]
		}
		if p["uptime"] == nil {
			if age, ok := p["age"].(float64); ok && age > 0 {
				p["uptime"] = int64(age / 1e9)
			}
		}
	}
	return arr
}

func errUnauthenticated(rt *InstanceRuntime) error {
	return &upstreamError{msg: "unauthenticated: set " + rt.Inst.TokenEnv}
}

func errUpstreamStatus(code int) error {
	return &upstreamError{msg: "upstream status " + http.StatusText(code)}
}

type upstreamError struct{ msg string }

func (e *upstreamError) Error() string { return e.msg }

// stopAllProcesses stops every process of one instance. process-compose
// expects a JSON array of process names on PATCH /processes/stop ([] means
// none), so the BFF resolves the list itself and sends it.
func (rt *InstanceRuntime) stopAllProcesses(w http.ResponseWriter, r *http.Request) {
	procs, err := rt.fetchProcesses(r)
	if err != nil {
		writeProblem(w, http.StatusBadGateway, "upstream_error", "process-compose error", err.Error())
		return
	}
	names := make([]string, 0, len(procs))
	for _, p := range procs {
		if name, _ := p["name"].(string); name != "" {
			names = append(names, name)
		}
	}
	body, _ := json.Marshal(names)
	u := strings.TrimSuffix(rt.Inst.APIURL, "/") + "/processes/stop"
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPatch, u, bytes.NewReader(body))
	if err != nil {
		writeProblem(w, http.StatusBadGateway, "upstream_error", "Bad upstream request", err.Error())
		return
	}
	req.Header.Set("Content-Type", "application/json")
	if rt.Inst.HasToken {
		req.Header.Set("X-PC-Token-Key", rt.Inst.Token)
	}
	resp, err := rt.client.Do(req)
	if err != nil {
		writeProblem(w, http.StatusBadGateway, "upstream_unreachable", "process-compose unreachable", err.Error())
		return
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		writeProblem(w, http.StatusBadGateway, "upstream_error", "process-compose error", string(respBody))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "stopped", "processes": names})
}
