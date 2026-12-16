package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Problem is an RFC 9457 Problem Details error body.
type Problem struct {
	Type     string `json:"type"`
	Title    string `json:"title"`
	Status   int    `json:"status"`
	Detail   string `json:"detail,omitempty"`
	Instance string `json:"instance,omitempty"`
	Code     string `json:"code"`
}

func writeProblem(w http.ResponseWriter, status int, code, title, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Problem{
		Type: "about:blank", Title: title, Status: status,
		Detail: detail, Code: code,
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// upstreamURL joins an instance API base with a path template.
func upstreamURL(base, tmpl string, r *http.Request) string {
	p := tmpl
	if name := r.PathValue("name"); name != "" {
		p = strings.ReplaceAll(p, "{name}", url.PathEscape(name))
	}
	if id := r.PathValue("id"); id != "" {
		p = strings.ReplaceAll(p, "{id}", url.PathEscape(id))
	}
	if scale := r.PathValue("scale"); scale != "" {
		p = strings.ReplaceAll(p, "{scale}", url.PathEscape(scale))
	}
	u := strings.TrimSuffix(base, "/") + p
	if r.URL.RawQuery != "" {
		u += "?" + r.URL.RawQuery
	}
	return u
}

func (rt *InstanceRuntime) proxy(method, tmpl string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !rt.Inst.HasAuth() {
			writeProblem(w, http.StatusUnauthorized, "unauthenticated",
				"Instance has no token", "Set "+rt.Inst.TokenEnv+" and restart.")
			return
		}
		var body io.Reader
		if r.Body != nil {
			body = r.Body
		}
		up, err := http.NewRequestWithContext(r.Context(), method, upstreamURL(rt.Inst.APIURL, tmpl, r), body)
		if err != nil {
			writeProblem(w, http.StatusBadGateway, "upstream_error", "Bad upstream request", err.Error())
			return
		}
		if rt.Inst.HasToken {
			up.Header.Set("X-PC-Token-Key", rt.Inst.Token)
		}
		if ct := r.Header.Get("Content-Type"); ct != "" {
			up.Header.Set("Content-Type", ct)
		}
		resp, err := rt.client.Do(up)
		if err != nil {
			writeProblem(w, http.StatusBadGateway, "upstream_unreachable",
				"process-compose unreachable", err.Error())
			return
		}
		defer resp.Body.Close()
		for k, vv := range resp.Header {
			if strings.EqualFold(k, "Content-Length") {
				continue
			}
			for _, v := range vv {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}
}

func (rt *InstanceRuntime) fetchJSON(ctx context.Context, path string) (map[string]any, error) {
	u := strings.TrimSuffix(rt.Inst.APIURL, "/") + path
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
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("upstream %s: %d %s", path, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}
