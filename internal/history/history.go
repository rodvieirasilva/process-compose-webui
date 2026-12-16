// Package history persists process state transitions to a local JSONL file.
//
// process-compose has no history endpoint, so this file IS the history:
// every transition observed on the /process/states/ws stream is appended
// here, newest 200 entries kept per process.
package history

import (
	"bufio"
	"encoding/json"
	"os"
	"sync"
	"time"
)

// Entry is one state transition.
type Entry struct {
	TS         time.Time `json:"ts"`
	InstanceID string    `json:"instance_id,omitempty"`
	Name       string    `json:"name"`
	From       string    `json:"from"`
	To         string    `json:"to"`
	PID        int       `json:"pid,omitempty"`
	StderrTail string    `json:"stderr_tail,omitempty"`
}

// Store is a goroutine-safe append-only JSONL log with per-process trimming.
type Store struct {
	mu   sync.Mutex
	path string
}

// New opens (creating if needed) the history file at path.
func New(path string) (*Store, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	_ = f.Close()
	return &Store{path: path}, nil
}

// Append adds one entry, then trims the file to the newest 200 entries
// per process. Trimming rewrites the whole file; the file is small by
// design (bounded), so this stays cheap.
func (s *Store) Append(e Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	f, err := os.OpenFile(s.path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if err := json.NewEncoder(f).Encode(e); err != nil {
		_ = f.Close()
		return err
	}
	_ = f.Close()
	return s.trimLocked()
}

// List returns entries for name (empty name = all), newest first, capped
// at limit (limit <= 0 means 100).
func (s *Store) List(name string, limit int) ([]Entry, error) {
	if limit <= 0 {
		limit = 100
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	f, err := os.Open(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return []Entry{}, nil
		}
		return nil, err
	}
	defer f.Close()

	var all []Entry = []Entry{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		var e Entry
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			continue
		}
		if name != "" && e.Name != name {
			continue
		}
		all = append(all, e)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	// Newest first.
	for i, j := 0, len(all)-1; i < j; i, j = i+1, j-1 {
		all[i], all[j] = all[j], all[i]
	}
	if len(all) > limit {
		all = all[:limit]
	}
	return all, nil
}

// trimLocked rewrites the file keeping only the newest 200 entries per
// process. Caller must hold s.mu.
func (s *Store) trimLocked() error {
	f, err := os.Open(s.path)
	if err != nil {
		return err
	}
	var all []Entry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		var e Entry
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			continue
		}
		all = append(all, e)
	}
	_ = f.Close()
	if err := sc.Err(); err != nil {
		return err
	}

	// Count from newest backwards, keep 200 per process.
	keep := make([]bool, len(all))
	seen := map[string]int{}
	for i := len(all) - 1; i >= 0; i-- {
		if seen[all[i].Name] < 200 {
			keep[i] = true
			seen[all[i].Name]++
		}
	}
	kept := 0
	for _, k := range keep {
		if k {
			kept++
		}
	}
	if kept == len(all) {
		return nil
	}
	tmp := s.path + ".tmp"
	tf, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(tf)
	for i, e := range all {
		if keep[i] {
			if err := enc.Encode(e); err != nil {
				_ = tf.Close()
				return err
			}
		}
	}
	if err := tf.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
