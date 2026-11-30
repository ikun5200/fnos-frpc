package frpc

import (
	"os"
	"strings"
	"time"
)

// ParseLines turns raw log file lines into structured entries.
func ParseLines(nodeID string, raw []string) []LogLine {
	out := make([]LogLine, 0, len(raw))
	for _, line := range raw {
		if strings.TrimSpace(line) == "" {
			continue
		}
		ts := time.Now()
		if len(line) >= 23 {
			if t, err := time.Parse("2006-01-02 15:04:05.000", line[:23]); err == nil {
				ts = t
			}
		}
		out = append(out, LogLine{Node: nodeID, Time: ts, Level: parseLevel(line), Text: line})
	}
	return out
}

// Reconcile stops stale processes and restarts enabled nodes after a state swap.
func (m *Manager) Reconcile() {
	m.mu.Lock()
	ids := make([]string, 0, len(m.insts))
	for id := range m.insts {
		ids = append(ids, id)
	}
	m.mu.Unlock()

	for _, id := range ids {
		_ = m.Stop(id)
	}
	m.mu.Lock()
	for id := range m.insts {
		if _, ok := m.st.Node(id); !ok {
			delete(m.insts, id)
			delete(m.runtime, id)
		}
	}
	m.mu.Unlock()

	for _, n := range m.st.Nodes() {
		_, _ = WriteConfig(m.st.Dir(), n, m.st.Settings())
	}
	m.StartAuto()
}

// LogFileSize returns the current size of a node log.
func (m *Manager) LogFileSize(id string) int64 {
	if st, err := os.Stat(m.LogPath(id)); err == nil {
		return st.Size()
	}
	return 0
}
