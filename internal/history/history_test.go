package history

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAppendListAndTrim(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "h.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 250; i++ {
		if err := s.Append(Entry{TS: time.Now(), Name: "adguard", From: "Stopped", To: "Running", PID: 1}); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := s.List("adguard", 1000)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 200 {
		t.Fatalf("expected trim to 200, got %d", len(entries))
	}
	if entries[0].To != "Running" {
		t.Fatalf("newest first expected, got %+v", entries[0])
	}
}

func TestListEmptyAndFilter(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "h.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	entries, err := s.List("", 10)
	if err != nil || len(entries) != 0 {
		t.Fatalf("expected empty list, got %v %v", entries, err)
	}
	_ = s.Append(Entry{TS: time.Now(), InstanceID: "moto", Name: "adguard", From: "", To: "Running"})
	_ = s.Append(Entry{TS: time.Now(), InstanceID: "pc2", Name: "adguard", From: "", To: "Failed"})
	entries, err = s.List("adguard", 10)
	if err != nil || len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d %v", len(entries), err)
	}
	if entries[0].InstanceID != "pc2" {
		t.Fatalf("newest first, expected pc2 entry, got %+v", entries[0])
	}
}

func TestNewBadPath(t *testing.T) {
	if _, err := New(filepath.Join(t.TempDir(), "nope", "h.jsonl")); err == nil {
		t.Fatal("expected error for bad path")
	}
}

func TestListCorruptLinesSkipped(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "h.jsonl")
	if err := os.WriteFile(p, []byte("not json\n{\"ts\":\"2026-12-16T00:00:00Z\",\"name\":\"x\",\"to\":\"Running\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := New(p)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := s.List("", 0)
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d %v", len(entries), err)
	}
}
