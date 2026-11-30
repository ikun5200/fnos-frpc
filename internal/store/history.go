package store

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// HistoryMeta describes one configuration snapshot.
type HistoryMeta struct {
	ID      string    `json:"id"`
	Time    time.Time `json:"time"`
	Reason  string    `json:"reason"`
	Nodes   int       `json:"nodes"`
	Proxies int       `json:"proxies"`
	File    string    `json:"-"`
}

// HistoryEntry is a snapshot plus metadata.
type HistoryEntry struct {
	HistoryMeta
	Snapshot Snapshot `json:"snapshot"`
}

// SaveHistory writes the current state to the history directory.
func (s *Store) SaveHistory(reason string) (HistoryMeta, error) {
	snap := s.Snapshot()
	snap.Settings.PasswordHash = ""
	proxies := 0
	for _, n := range snap.Nodes {
		proxies += len(n.Proxies)
	}
	meta := HistoryMeta{
		ID:      time.Now().Format("20060102-150405") + "-" + NewID(3),
		Time:    time.Now(),
		Reason:  reason,
		Nodes:   len(snap.Nodes),
		Proxies: proxies,
	}
	meta.File = filepath.Join(s.dir, "history", meta.ID+".json")
	entry := HistoryEntry{HistoryMeta: meta, Snapshot: snap}
	b, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return meta, err
	}
	if err := os.WriteFile(meta.File, b, 0o600); err != nil {
		return meta, err
	}
	s.PurgeHistory(s.Settings().HistoryKeep)
	return meta, nil
}

// History lists snapshots, newest first.
func (s *Store) History() []HistoryMeta {
	entries, _ := os.ReadDir(filepath.Join(s.dir, "history"))
	out := []HistoryMeta{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		full := filepath.Join(s.dir, "history", e.Name())
		b, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		var entry HistoryEntry
		if err := json.Unmarshal(b, &entry); err != nil {
			continue
		}
		entry.HistoryMeta.File = full
		out = append(out, entry.HistoryMeta)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time.After(out[j].Time) })
	return out
}

// GetHistory loads one snapshot.
func (s *Store) GetHistory(id string) (*HistoryEntry, error) {
	if strings.ContainsAny(id, "/\\.") {
		return nil, ErrNotFound
	}
	b, err := os.ReadFile(filepath.Join(s.dir, "history", id+".json"))
	if err != nil {
		return nil, ErrNotFound
	}
	var entry HistoryEntry
	if err := json.Unmarshal(b, &entry); err != nil {
		return nil, err
	}
	return &entry, nil
}

// DeleteHistory removes one snapshot.
func (s *Store) DeleteHistory(id string) error {
	if strings.ContainsAny(id, "/\\.") {
		return ErrNotFound
	}
	return os.Remove(filepath.Join(s.dir, "history", id+".json"))
}

// RestoreHistory applies a snapshot, keeping the current panel password.
func (s *Store) RestoreHistory(id string) error {
	entry, err := s.GetHistory(id)
	if err != nil {
		return err
	}
	entry.Snapshot.Settings.PasswordHash = ""
	return s.ReplaceState(entry.Snapshot)
}

// PurgeHistory keeps only the newest n snapshots.
func (s *Store) PurgeHistory(n int) {
	if n <= 0 {
		return
	}
	list := s.History()
	for i, m := range list {
		if i >= n {
			os.Remove(m.File)
		}
	}
}

// Export returns the full state as indented JSON (without the password hash).
func (s *Store) Export() ([]byte, error) {
	snap := s.Snapshot()
	snap.Settings.PasswordHash = ""
	return json.MarshalIndent(struct {
		ExportedAt string   `json:"exportedAt"`
		State      Snapshot `json:"state"`
	}{time.Now().Format(time.RFC3339), snap}, "", "  ")
}

// ---------- events ----------

// Event is one panel level log entry.
type Event struct {
	Time  time.Time `json:"time"`
	Level string    `json:"level"`
	Msg   string    `json:"msg"`
}

func (s *Store) eventsFile(t time.Time) string {
	return filepath.Join(s.dir, "events", t.Format("2006-01-02")+".jsonl")
}

// AddEvent appends an event to memory and today's event file.
func (s *Store) AddEvent(level, msg string) {
	ev := Event{Time: time.Now(), Level: level, Msg: msg}
	s.mu.Lock()
	s.events = append(s.events, ev)
	if len(s.events) > 1000 {
		s.events = s.events[len(s.events)-1000:]
	}
	s.mu.Unlock()

	f, err := os.OpenFile(s.eventsFile(ev.Time), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	b, _ := json.Marshal(ev)
	f.Write(append(b, '\n'))
}

// Events returns the newest events, oldest first.
func (s *Store) Events(limit int) []Event {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 || limit > len(s.events) {
		limit = len(s.events)
	}
	out := make([]Event, limit)
	copy(out, s.events[len(s.events)-limit:])
	return out
}

// LoadEvents seeds the in-memory ring from today's and yesterday's files.
func (s *Store) LoadEvents() {
	var all []Event
	now := time.Now()
	for _, day := range []time.Time{now.AddDate(0, 0, -1), now} {
		f, err := os.Open(s.eventsFile(day))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			var ev Event
			if json.Unmarshal(sc.Bytes(), &ev) == nil {
				all = append(all, ev)
			}
		}
		f.Close()
	}
	if len(all) > 1000 {
		all = all[len(all)-1000:]
	}
	s.mu.Lock()
	s.events = all
	s.mu.Unlock()
}

// Purge deletes event files, rotated frpc logs and history older than retention.
func (s *Store) Purge(retentionDays int) (int64, int) {
	if retentionDays <= 0 {
		retentionDays = 7
	}
	cutoff := time.Now().AddDate(0, 0, -retentionDays)
	var freed int64
	removed := 0

	dirs := []struct {
		path  string
		match func(string) bool
	}{
		{filepath.Join(s.dir, "events"), func(n string) bool { return strings.HasSuffix(n, ".jsonl") }},
		{filepath.Join(s.dir, "logs"), func(n string) bool { return strings.HasSuffix(n, ".log.1") || strings.HasSuffix(n, ".log.2") }},
	}
	for _, d := range dirs {
		entries, _ := os.ReadDir(d.path)
		for _, e := range entries {
			if e.IsDir() || !d.match(e.Name()) {
				continue
			}
			info, err := e.Info()
			if err != nil || info.ModTime().After(cutoff) {
				continue
			}
			full := filepath.Join(d.path, e.Name())
			if os.Remove(full) == nil {
				freed += info.Size()
				removed++
			}
		}
	}
	s.PurgeHistory(s.Settings().HistoryKeep)
	return freed, removed
}

// LogCleanupSummary is used by the settings page.
func (s *Store) LogCleanupSummary(retentionDays int) string {
	return fmt.Sprintf("日志保留 %d 天", retentionDays)
}
