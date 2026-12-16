package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// process-compose only exposes ports per process (/process/ports/{name}), so
// the BFF fans out once per instance and caches the result: the browser makes
// one request instead of N (no N+1 waterfall in the UI).
const (
	portsCacheTTL      = 30 * time.Second
	portsFanoutWorkers = 6
)

type portsCacheEntry struct {
	ports map[string][]int
	at    time.Time
}

func (s *Server) cachedPorts(id string) (map[string][]int, bool) {
	s.portsMu.Lock()
	defer s.portsMu.Unlock()
	e, ok := s.portsCache[id]
	if !ok || time.Since(e.at) > portsCacheTTL {
		return nil, false
	}
	return e.ports, true
}

func (s *Server) storePorts(id string, ports map[string][]int) {
	s.portsMu.Lock()
	defer s.portsMu.Unlock()
	s.portsCache[id] = portsCacheEntry{ports: ports, at: time.Now()}
}

// processesPorts returns {processName: [ports]} for one instance.
func (s *Server) processesPorts(w http.ResponseWriter, r *http.Request, rt *InstanceRuntime) {
	if cached, ok := s.cachedPorts(rt.Inst.ID); ok {
		writeJSON(w, http.StatusOK, cached)
		return
	}
	procs, err := rt.fetchProcesses(r)
	if err != nil {
		writeProblem(w, http.StatusBadGateway, "upstream_error", "process-compose error", err.Error())
		return
	}
	out := make(map[string][]int, len(procs))
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, portsFanoutWorkers)
	for _, p := range procs {
		name, _ := p["name"].(string)
		if name == "" {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(name string) {
			defer wg.Done()
			defer func() { <-sem }()
			ports, err := rt.fetchPorts(r.Context(), name)
			if err != nil {
				return // a process without ports is not an error
			}
			mu.Lock()
			out[name] = ports
			mu.Unlock()
		}(name)
	}
	wg.Wait()
	s.storePorts(rt.Inst.ID, out)
	writeJSON(w, http.StatusOK, out)
}

func (rt *InstanceRuntime) fetchPorts(ctx context.Context, name string) ([]int, error) {
	u := strings.TrimSuffix(rt.Inst.APIURL, "/") + "/process/ports/" + url.PathEscape(name)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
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
	// process-compose v1.x: {"name":…,"tcp_ports":[…],"udp_ports":[…]};
	// older shapes use {"ports":[…]} or a bare array.
	var shape struct {
		Ports    []int `json:"ports"`
		TCPPorts []int `json:"tcp_ports"`
		UDPPorts []int `json:"udp_ports"`
	}
	if err := json.Unmarshal(body, &shape); err == nil {
		all := append(append(append([]int{}, shape.TCPPorts...), shape.UDPPorts...), shape.Ports...)
		seen := make(map[int]bool, len(all))
		out := make([]int, 0, len(all))
		for _, p := range all {
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
		return out, nil
	}
	var arr []int
	if err := json.Unmarshal(body, &arr); err != nil {
		return nil, err
	}
	return arr, nil
}
