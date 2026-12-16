package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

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
// do N+1 waterfalls. One dead instance never breaks the others.
func (s *Server) cluster(w http.ResponseWriter, r *http.Request) {
	out := Cluster{Instances: []ClusterInstance{}}
	for _, id := range s.order {
		rt := s.instances[id]
		ci := ClusterInstance{
			ID: id, Name: rt.Inst.Name, Label: rt.Inst.Label, Color: rt.Inst.Color,
			Processes: []map[string]any{},
		}
		procs, err := rt.fetchProcesses(r)
		if err != nil {
			ci.Error = err.Error()
			out.Instances = append(out.Instances, ci)
			continue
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
		out.Running += ci.Running
		out.Stopped += ci.Stopped
		out.Failed += ci.Failed
		out.Total += len(procs)
		out.Instances = append(out.Instances, ci)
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
