package logging

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestParseLevel(t *testing.T) {
	cases := map[string]Level{"": Info, "info": Info, "debug": Debug, "warn": Warn, "error": Error, "silent": Silent, "trace": Trace, "bogus": Info}
	for in, want := range cases {
		if got := ParseLevel(in); got != want {
			t.Fatalf("ParseLevel(%q)=%v want %v", in, got, want)
		}
	}
}

func TestScrubRedactsSecrets(t *testing.T) {
	if got := scrub("token=abc123"); got != "[redacted]" {
		t.Fatalf("expected redaction, got %q", got)
	}
	if got := scrub("hello world"); got != "hello world" {
		t.Fatalf("expected passthrough, got %q", got)
	}
}

func TestJSONLinesAndLevelFilter(t *testing.T) {
	var buf bytes.Buffer
	l := &Logger{out: &buf, level: Warn}
	l.Info("should not appear", nil)
	l.Warn("appears", map[string]any{"request_id": "abc"})
	l.Error("also appears", nil)
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d: %s", len(lines), buf.String())
	}
	var rec map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &rec); err != nil {
		t.Fatal(err)
	}
	if rec["level"] != "warn" || rec["request_id"] != "abc" {
		t.Fatalf("unexpected record: %v", rec)
	}
}
