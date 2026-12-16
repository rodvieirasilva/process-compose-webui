// Package api is the process-compose-webui BFF: it proxies the process-compose REST
// API for N independent instances (adding each instance's X-PC-Token-Key
// header server-side, so the frontend never sees a token), bridges their
// WebSockets, serves the embedded Svelte frontend, and keeps the
// process-state history that process-compose itself does not provide.
package api

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/rodvieirasilva/process-compose-webui/internal/config"
	"github.com/rodvieirasilva/process-compose-webui/internal/history"
	"github.com/rodvieirasilva/process-compose-webui/internal/logging"
	"github.com/rodvieirasilva/process-compose-webui/internal/version"
)

// InstanceRuntime holds per-instance state.
type InstanceRuntime struct {
	Inst      config.Instance
	Hist      *history.Store
	client    *http.Client
	mu        sync.Mutex
	lastState map[string]string
}

// Server holds the BFF state for all instances.
type Server struct {
	cfg        config.Config
	log        *logging.Logger
	instances  map[string]*InstanceRuntime
	order      []string
	mux        *http.ServeMux
	upgrader   websocket.Upgrader
	metrics    *Metrics
	routeSpecs []routeSpec
	startedAt  time.Time
	portsMu    sync.Mutex
	portsCache map[string]portsCacheEntry
}

// Metrics are cheap in-memory counters (see /metrics).
type Metrics struct {
	mu           sync.Mutex
	Requests     map[string]int64 `json:"requests_by_route"`
	Errors       map[string]int64 `json:"errors_by_route"`
	UpstreamErrs int64            `json:"upstream_errors"`
}

// New builds the server. frontendFS is the embedded dist/ filesystem.
// History stores are created per instance (history-<id>.jsonl).
func New(cfg config.Config, log *logging.Logger, frontendFS http.FileSystem) (*Server, error) {
	s := &Server{
		cfg:        cfg,
		log:        log,
		instances:  map[string]*InstanceRuntime{},
		portsCache: map[string]portsCacheEntry{},
		mux:        http.NewServeMux(),
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
		metrics:   &Metrics{Requests: map[string]int64{}, Errors: map[string]int64{}},
		startedAt: time.Now(),
	}
	for _, inst := range cfg.Enabled() {
		hist, err := history.New(inst.HistoryPath)
		if err != nil {
			return nil, err
		}
		s.instances[inst.ID] = &InstanceRuntime{
			Inst:      inst,
			Hist:      hist,
			client:    &http.Client{Timeout: 30 * time.Second},
			lastState: map[string]string{},
		}
		s.order = append(s.order, inst.ID)
	}
	s.routes(frontendFS)
	return s, nil
}

// Instances returns the configured instances in order.
func (s *Server) Instances() []config.Instance {
	var out []config.Instance
	for _, id := range s.order {
		out = append(out, s.instances[id].Inst)
	}
	return out
}

// Default returns the first enabled instance (backward compat for the
// un-namespaced /api/* routes).
func (s *Server) Default() (*InstanceRuntime, bool) {
	if len(s.order) == 0 {
		return nil, false
	}
	rt, ok := s.instances[s.order[0]]
	return rt, ok
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func newRequestID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// withRequestID wraps a handler with request-id, access logging and metrics.
func (s *Server) withRequestID(route string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-Id")
		if id == "" {
			id = newRequestID()
		}
		w.Header().Set("X-Request-Id", id)
		start := time.Now()
		rw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		h(rw, r)
		dur := time.Since(start)
		s.metrics.mu.Lock()
		s.metrics.Requests[route]++
		if rw.status >= 400 {
			s.metrics.Errors[route]++
		}
		s.metrics.mu.Unlock()
		s.log.Info("request", map[string]any{
			"request_id": id, "method": r.Method, "route": route,
			"status": rw.status, "duration_ms": dur.Milliseconds(),
		})
	}
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

// Version returns build metadata.
func (s *Server) Version() version.Info { return version.Current() }

// Config returns the loaded config (tokens redacted by config package: Token is not serialized).
func (s *Server) Config() config.Config { return s.cfg }
