// Package mcp implements a Model Context Protocol (MCP) server for
// process-compose-webui, exposing cluster and per-instance control tools over
// both Streamable HTTP (/mcp) and stdio (process-compose-webui mcp).
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"

	"github.com/rodvieirasilva/process-compose-webui/internal/version"
)

const protocolVersion = "2025-03-26"

// Server dispatches MCP JSON-RPC requests against the BFF HTTP handler.
type Server struct {
	api         http.Handler
	defaultInst string
}

// New creates an MCP Server backed by the BFF handler.
func New(apiHandler http.Handler, defaultInstance string) *Server {
	if defaultInstance == "" {
		defaultInstance = "default"
	}
	return &Server{api: apiHandler, defaultInst: defaultInstance}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// ServeHTTP handles Streamable HTTP MCP requests on /mcp.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"name":     "process-compose-webui",
			"protocol": protocolVersion,
			"tools":    len(toolSpecs()),
		})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req rpcRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeRPC(w, rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "parse error"}})
		return
	}
	resp, ok := s.handle(r.Context(), req)
	if !ok {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	writeRPC(w, resp)
}

// ServeStdio reads newline-delimited JSON-RPC frames from in and writes replies to out.
func (s *Server) ServeStdio(ctx context.Context, in io.Reader, out io.Writer) error {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	enc := json.NewEncoder(out)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			_ = enc.Encode(rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "parse error"}})
			continue
		}
		if resp, ok := s.handle(ctx, req); ok {
			if err := enc.Encode(resp); err != nil {
				return err
			}
		}
	}
	return sc.Err()
}

func writeRPC(w http.ResponseWriter, resp rpcResponse) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) handle(ctx context.Context, req rpcRequest) (rpcResponse, bool) {
	if strings.HasPrefix(req.Method, "notifications/") && len(req.ID) == 0 {
		return rpcResponse{}, false
	}
	resp := rpcResponse{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		v := version.Current()
		resp.Result = map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "process-compose-webui", "version": v.Version},
		}
	case "ping":
		resp.Result = map[string]any{}
	case "tools/list":
		resp.Result = map[string]any{"tools": toolSpecs()}
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			resp.Error = &rpcError{Code: -32602, Message: "invalid params"}
			return resp, true
		}
		text, isErr := s.callTool(ctx, p.Name, p.Arguments)
		resp.Result = map[string]any{
			"content": []map[string]any{{"type": "text", "text": text}},
			"isError": isErr,
		}
	default:
		resp.Error = &rpcError{Code: -32601, Message: "method not found: " + req.Method}
	}
	return resp, true
}

func (s *Server) callTool(ctx context.Context, name string, args map[string]any) (string, bool) {
	inst := strArg(args, "instance", s.defaultInst)
	base := "/api/instances/" + url.PathEscape(inst)
	proc := url.PathEscape(strArg(args, "process", ""))

	switch name {
	case "cluster_status":
		return s.dispatch(ctx, http.MethodGet, "/api/cluster")
	case "process_list":
		if inst == "all" {
			return s.dispatch(ctx, http.MethodGet, "/api/cluster")
		}
		return s.dispatch(ctx, http.MethodGet, base+"/processes")
	case "process_get":
		if proc == "" {
			return "missing required argument: process", true
		}
		return s.dispatch(ctx, http.MethodGet, base+"/process/"+proc)
	case "process_start":
		if proc == "" {
			return "missing required argument: process", true
		}
		return s.dispatch(ctx, http.MethodPost, base+"/process/"+proc+"/start")
	case "process_stop":
		if proc == "" {
			return "missing required argument: process", true
		}
		return s.dispatch(ctx, http.MethodPatch, base+"/process/"+proc+"/stop")
	case "process_restart":
		if proc == "" {
			return "missing required argument: process", true
		}
		return s.dispatch(ctx, http.MethodPost, base+"/process/"+proc+"/restart")
	case "process_scale":
		if proc == "" {
			return "missing required argument: process", true
		}
		scale := intArg(args, "scale", 1)
		return s.dispatch(ctx, http.MethodPatch, fmt.Sprintf("%s/process/%s/scale/%d", base, proc, scale))
	case "process_ports":
		if proc == "" {
			return "missing required argument: process", true
		}
		return s.dispatch(ctx, http.MethodGet, base+"/process/"+proc+"/ports")
	case "process_logs":
		if proc == "" {
			return "missing required argument: process", true
		}
		endOffset := intArg(args, "end_offset", 0)
		limit := intArg(args, "limit", 100)
		return s.dispatch(ctx, http.MethodGet, fmt.Sprintf("%s/process/%s/logs?endOffset=%d&limit=%d", base, proc, endOffset, limit))
	case "process_logs_truncate":
		if proc == "" {
			return "missing required argument: process", true
		}
		return s.dispatch(ctx, http.MethodDelete, base+"/process/"+proc+"/logs")
	case "process_logs_search":
		if proc == "" {
			return "missing required argument: process", true
		}
		q := strings.ToLower(strings.TrimSpace(strArg(args, "query", "")))
		if q == "" {
			return "missing required argument: query", true
		}
		limit := intArg(args, "limit", 500)
		body, isErr := s.dispatch(ctx, http.MethodGet, fmt.Sprintf("%s/process/%s/logs?endOffset=0&limit=%d", base, proc, limit))
		if isErr {
			return body, true
		}
		return filterLogs(body, q), false
	case "process_history":
		limit := intArg(args, "limit", 50)
		q := fmt.Sprintf("%s/history?limit=%d", base, limit)
		if proc != "" {
			q += "&name=" + proc
		}
		return s.dispatch(ctx, http.MethodGet, q)
	case "project_state":
		return s.dispatch(ctx, http.MethodGet, base+"/project")
	case "project_is_ready":
		return s.dispatch(ctx, http.MethodGet, "/readyz")
	case "project_dependency_graph":
		return s.dispatch(ctx, http.MethodGet, base+"/graph")
	default:
		return "unknown tool: " + name, true
	}
}

func (s *Server) dispatch(ctx context.Context, method, path string) (string, bool) {
	req, err := http.NewRequestWithContext(ctx, method, path, nil)
	if err != nil {
		return err.Error(), true
	}
	rec := httptest.NewRecorder()
	s.api.ServeHTTP(rec, req)
	body := strings.TrimSpace(rec.Body.String())
	if rec.Code >= 400 {
		return fmt.Sprintf("HTTP %d: %s", rec.Code, body), true
	}
	return body, false
}

func filterLogs(rawJSON, query string) string {
	var parsed struct {
		Logs []string `json:"logs"`
	}
	var lines []string
	if err := json.Unmarshal([]byte(rawJSON), &parsed); err == nil && parsed.Logs != nil {
		lines = parsed.Logs
	} else {
		_ = json.Unmarshal([]byte(rawJSON), &lines)
	}
	terms := strings.Fields(query)
	var matches []string
	for i, line := range lines {
		low := strings.ToLower(line)
		ok := true
		for _, t := range terms {
			if !strings.Contains(low, t) {
				ok = false
				break
			}
		}
		if ok {
			matches = append(matches, fmt.Sprintf("%d: %s", i+1, line))
		}
	}
	if len(matches) == 0 {
		return "no matching log lines"
	}
	return strings.Join(matches, "\n")
}

func strArg(args map[string]any, k, def string) string {
	if args == nil {
		return def
	}
	if v, ok := args[k].(string); ok && v != "" {
		return v
	}
	return def
}

func intArg(args map[string]any, k string, def int) int {
	if args == nil {
		return def
	}
	if v, ok := args[k].(float64); ok {
		return int(v)
	}
	return def
}

func toolSpecs() []map[string]any {
	instProp := map[string]any{"type": "string", "description": "Instance ID (defaults to first configured instance)"}
	procProp := map[string]any{"type": "string", "description": "Process name"}
	ro := map[string]any{"readOnlyHint": true, "destructiveHint": false}
	mut := map[string]any{"readOnlyHint": false, "destructiveHint": false}
	dest := map[string]any{"readOnlyHint": false, "destructiveHint": true}

	t := func(name, desc string, props map[string]any, req []string, ann map[string]any) map[string]any {
		return map[string]any{
			"name":        name,
			"description": desc,
			"inputSchema": map[string]any{"type": "object", "properties": props, "required": req},
			"annotations": ann,
		}
	}
	return []map[string]any{
		t("cluster_status", "Aggregated process status across all configured instances", map[string]any{}, nil, ro),
		t("process_list", "List processes for an instance (or 'all' for cluster)", map[string]any{"instance": instProp}, nil, ro),
		t("process_get", "Get detailed info for a process", map[string]any{"instance": instProp, "process": procProp}, []string{"process"}, ro),
		t("process_start", "Start a stopped process", map[string]any{"instance": instProp, "process": procProp}, []string{"process"}, mut),
		t("process_stop", "Stop a running process", map[string]any{"instance": instProp, "process": procProp}, []string{"process"}, dest),
		t("process_restart", "Restart a process", map[string]any{"instance": instProp, "process": procProp}, []string{"process"}, dest),
		t("process_scale", "Scale a process replica count", map[string]any{"instance": instProp, "process": procProp, "scale": map[string]any{"type": "integer", "minimum": 1}}, []string{"process", "scale"}, mut),
		t("process_ports", "List open ports for a process", map[string]any{"instance": instProp, "process": procProp}, []string{"process"}, ro),
		t("process_logs", "Fetch recent log lines for a process", map[string]any{"instance": instProp, "process": procProp, "end_offset": map[string]any{"type": "integer"}, "limit": map[string]any{"type": "integer"}}, []string{"process"}, ro),
		t("process_logs_search", "Search process logs by query terms", map[string]any{"instance": instProp, "process": procProp, "query": map[string]any{"type": "string"}, "limit": map[string]any{"type": "integer"}}, []string{"process", "query"}, ro),
		t("process_logs_truncate", "Clear logs for a process", map[string]any{"instance": instProp, "process": procProp}, []string{"process"}, dest),
		t("process_history", "Fetch recorded state transitions and crash tails", map[string]any{"instance": instProp, "process": procProp, "limit": map[string]any{"type": "integer"}}, nil, ro),
		t("project_state", "Get project name and state for an instance", map[string]any{"instance": instProp}, nil, ro),
		t("project_is_ready", "Check if at least one instance is reachable", map[string]any{}, nil, ro),
		t("project_dependency_graph", "Get process dependency graph for an instance", map[string]any{"instance": instProp}, nil, ro),
	}
}
