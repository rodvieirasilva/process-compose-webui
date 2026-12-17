package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"time"

	"github.com/gorilla/websocket"
	"github.com/rodvieirasilva/process-compose-webui/internal/history"
)

func (rt *InstanceRuntime) wsUpstreamURL(path string, query url.Values) (string, error) {
	base := trimSuffix(rt.Inst.APIURL)
	u, err := url.Parse(base + path)
	if err != nil {
		return "", err
	}
	switch u.Scheme {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	}
	if len(query) > 0 {
		q := u.Query()
		for k, vv := range query {
			for _, v := range vv {
				q.Add(k, v)
			}
		}
		u.RawQuery = q.Encode()
	}
	return u.String(), nil
}

func trimSuffix(s string) string {
	for len(s) > 0 && s[len(s)-1] == '/' {
		s = s[:len(s)-1]
	}
	return s
}

func (rt *InstanceRuntime) bridgeWS(s *Server, w http.ResponseWriter, r *http.Request, upstreamPath string) {
	down, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer down.Close()
	upURL, err := rt.wsUpstreamURL(upstreamPath, r.URL.Query())
	if err != nil {
		return
	}
	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	hdr := http.Header{}
	if rt.Inst.HasToken {
		hdr.Set("X-PC-Token-Key", rt.Inst.Token)
	}
	up, _, err := dialer.DialContext(r.Context(), upURL, hdr)
	if err != nil {
		_ = down.WriteMessage(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseTryAgainLater, "process-compose unreachable"))
		return
	}
	defer up.Close()
	errCh := make(chan struct{}, 2)
	go func() {
		defer func() { errCh <- struct{}{} }()
		for {
			mt, msg, err := up.ReadMessage()
			if err != nil {
				return
			}
			_ = down.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := down.WriteMessage(mt, msg); err != nil {
				return
			}
		}
	}()
	go func() {
		defer func() { errCh <- struct{}{} }()
		for {
			mt, msg, err := down.ReadMessage()
			if err != nil {
				return
			}
			_ = up.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := up.WriteMessage(mt, msg); err != nil {
				return
			}
		}
	}()
	<-errCh
}

func (rt *InstanceRuntime) statesWS(s *Server) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { rt.bridgeWS(s, w, r, "/process/states/ws") }
}

func (rt *InstanceRuntime) logsWS(s *Server) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { rt.bridgeWS(s, w, r, "/process/logs/ws") }
}

// SubscribeHistory connects to one instance's states WS and records
// every state transition, reconnecting with backoff forever.
func (rt *InstanceRuntime) SubscribeHistory(ctx context.Context, log interface {
	Info(string, map[string]any)
	Warn(string, map[string]any)
}) {
	go func() {
		backoff := time.Second
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}
			if err := rt.subscribeOnce(ctx); err != nil {
				log.Warn("history states ws error", map[string]any{"instance": rt.Inst.ID, "error": err.Error(), "retry_in": backoff.String()})
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			if backoff < 30*time.Second {
				backoff *= 2
			}
		}
	}()
}

func (rt *InstanceRuntime) subscribeOnce(ctx context.Context) error {
	upURL, err := rt.wsUpstreamURL("/process/states/ws", nil)
	if err != nil {
		return err
	}
	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	hdr := http.Header{}
	if rt.Inst.HasToken {
		hdr.Set("X-PC-Token-Key", rt.Inst.Token)
	}
	conn, _, err := dialer.DialContext(ctx, upURL, hdr)
	if err != nil {
		return err
	}
	defer conn.Close()
	for {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			return err
		}
		rt.recordEvent(msg)
	}
}

// ProcessStateEvent is the shape process-compose sends on states/ws. `state`
// is a string in old versions and a full process object in v1.x
// ({"snapshot":true,"state":{...}}), so it is decoded by hand.
type ProcessStateEvent struct {
	Name     string          `json:"name"`
	PID      int             `json:"pid"`
	State    json.RawMessage `json:"state"`
	Snapshot bool            `json:"snapshot"`
	Process  *struct {
		Name  string `json:"name"`
		State string `json:"state"`
		PID   int    `json:"pid"`
	} `json:"process"`
	StderrTail string `json:"stderr_tail"`
}

func (rt *InstanceRuntime) recordEvent(raw []byte) {
	var ev ProcessStateEvent
	if err := json.Unmarshal(raw, &ev); err != nil {
		return
	}
	name, pid := ev.Name, ev.PID
	var state string
	if len(ev.State) > 0 {
		var flat string
		if err := json.Unmarshal(ev.State, &flat); err == nil {
			state = flat
		} else {
			var obj struct {
				Name   string `json:"name"`
				State  string `json:"state"`
				Status string `json:"status"`
				PID    int    `json:"pid"`
			}
			if err := json.Unmarshal(ev.State, &obj); err == nil {
				if obj.Name != "" {
					name = obj.Name
				}
				if obj.PID != 0 {
					pid = obj.PID
				}
				state = obj.State
				if state == "" {
					state = obj.Status
				}
			}
		}
	}
	if ev.Process != nil {
		if ev.Process.Name != "" {
			name = ev.Process.Name
		}
		if ev.Process.State != "" {
			state = ev.Process.State
		}
		if ev.Process.PID != 0 {
			pid = ev.Process.PID
		}
	}
	if name == "" || state == "" {
		return
	}
	// The initial snapshot is the current state, not a transition: remember
	// it so the next event has the right `from`, but do not record it.
	if ev.Snapshot {
		rt.mu.Lock()
		rt.lastState[name] = state
		rt.mu.Unlock()
		return
	}
	rt.mu.Lock()
	prev, seen := rt.lastState[name]
	if seen && prev == state {
		rt.mu.Unlock()
		return
	}
	rt.lastState[name] = state
	rt.mu.Unlock()
	from := prev
	if !seen {
		from = ""
	}
	_ = rt.Hist.Append(history.Entry{
		TS:         time.Now(),
		InstanceID: rt.Inst.ID,
		Name:       name,
		From:       from,
		To:         state,
		PID:        pid,
		StderrTail: ev.StderrTail,
	})
}

// SubscribeAll starts history subscription for every instance.
func (s *Server) SubscribeAll(ctx context.Context) {
	for _, id := range s.order {
		s.instances[id].SubscribeHistory(ctx, s.log)
	}
}
