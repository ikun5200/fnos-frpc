package frpc

import (
	"bytes"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// LogLine is one line of frpc output.
type LogLine struct {
	Node  string    `json:"node"`
	Time  time.Time `json:"time"`
	Level string    `json:"level"`
	Text  string    `json:"text"`
}

var levelRe = regexp.MustCompile(`\[([DIWET])\]`)

func parseLevel(line string) string {
	m := levelRe.FindStringSubmatch(line)
	if len(m) < 2 {
		return "info"
	}
	switch m[1] {
	case "D":
		return "debug"
	case "I":
		return "info"
	case "W":
		return "warn"
	case "E":
		return "error"
	case "T":
		return "trace"
	}
	return "info"
}

// Logs keeps per-node ring buffers and broadcasts new lines.
type Logs struct {
	mu    sync.RWMutex
	rings map[string][]LogLine
	subs  map[int]chan LogLine
	next  int
}

const ringSize = 1500

func NewLogs() *Logs {
	return &Logs{rings: map[string][]LogLine{}, subs: map[int]chan LogLine{}}
}

// isNoise reports lines produced by the admin API's own request logging.
func isNoise(line string) bool {
	return strings.Contains(line, "[http/middleware.go")
}

// Append adds a raw line for a node.
func (l *Logs) Append(nodeID, line string) {
	line = strings.TrimRight(line, "\r\n")
	if strings.TrimSpace(line) == "" {
		return
	}
	if isNoise(line) {
		return
	}
	ev := LogLine{Node: nodeID, Time: time.Now(), Level: parseLevel(line), Text: line}
	l.Push(ev)
}

// Push adds a structured line.
func (l *Logs) Push(ev LogLine) {
	l.mu.Lock()
	ring := append(l.rings[ev.Node], ev)
	if len(ring) > ringSize {
		ring = ring[len(ring)-ringSize:]
	}
	l.rings[ev.Node] = ring
	subs := make([]chan LogLine, 0, len(l.subs))
	for _, ch := range l.subs {
		subs = append(subs, ch)
	}
	l.mu.Unlock()

	for _, ch := range subs {
		select {
		case ch <- ev:
		default: // slow consumer: drop rather than block frpc output
		}
	}
}

// System appends a panel generated line for a node.
func (l *Logs) System(nodeID, text string) {
	l.Push(LogLine{Node: nodeID, Time: time.Now(), Level: "sys", Text: text})
}

// Ring returns up to limit buffered lines, oldest first.
func (l *Logs) Ring(nodeID string, limit int) []LogLine {
	l.mu.RLock()
	defer l.mu.RUnlock()
	ring := l.rings[nodeID]
	if limit <= 0 || limit > len(ring) {
		limit = len(ring)
	}
	out := make([]LogLine, limit)
	copy(out, ring[len(ring)-limit:])
	return out
}

// RingAll merges every node's ring buffer, oldest first.
func (l *Logs) RingAll(limit int) []LogLine {
	l.mu.RLock()
	all := make([]LogLine, 0, 256)
	for _, ring := range l.rings {
		all = append(all, ring...)
	}
	l.mu.RUnlock()
	sort.SliceStable(all, func(i, j int) bool { return all[i].Time.Before(all[j].Time) })
	if limit > 0 && len(all) > limit {
		all = all[len(all)-limit:]
	}
	return all
}

// Subscribe returns a channel of live lines (all nodes).
func (l *Logs) Subscribe() (int, chan LogLine) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.next++
	id := l.next
	ch := make(chan LogLine, 256)
	l.subs[id] = ch
	return id, ch
}

// Unsubscribe removes a subscriber.
func (l *Logs) Unsubscribe(id int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if ch, ok := l.subs[id]; ok {
		delete(l.subs, id)
		close(ch)
	}
}

// Clear drops the ring for a node.
func (l *Logs) Clear(nodeID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.rings, nodeID)
}

// lineWriter writes frpc output to a rotating file and the log ring.
type lineWriter struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	f        *os.File
	size     int64
	pending  []byte
	nodeID   string
	logs     *Logs
}

func newLineWriter(path string, maxBytes int64, nodeID string, logs *Logs) *lineWriter {
	w := &lineWriter{path: path, maxBytes: maxBytes, nodeID: nodeID, logs: logs}
	w.open()
	return w
}

func (w *lineWriter) open() {
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	w.f = f
	if st, err := f.Stat(); err == nil {
		w.size = st.Size()
	}
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := len(p)
	w.pending = append(w.pending, p...)
	for {
		idx := bytes.IndexByte(w.pending, '\n')
		if idx < 0 {
			break
		}
		line := string(w.pending[:idx])
		w.pending = w.pending[idx+1:]
		if isNoise(line) {
			continue
		}
		w.logs.Append(w.nodeID, line)
		w.writeFile(line + "\n")
	}
	// Guard against a writer that never emits newlines.
	if len(w.pending) > 64*1024 {
		w.logs.Append(w.nodeID, string(w.pending))
		w.pending = w.pending[:0]
	}
	return n, nil
}

func (w *lineWriter) writeFile(s string) {
	if w.f == nil {
		return
	}
	if w.maxBytes > 0 && w.size+int64(len(s)) > w.maxBytes {
		w.rotate()
	}
	if w.f == nil {
		return
	}
	if _, err := w.f.WriteString(s); err == nil {
		w.size += int64(len(s))
	}
}

func (w *lineWriter) rotate() {
	w.f.Close()
	_ = os.Remove(w.path + ".1")
	_ = os.Rename(w.path, w.path+".1")
	w.f = nil
	w.size = 0
	w.open()
}

func (w *lineWriter) Close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f != nil {
		w.f.Close()
		w.f = nil
	}
}

// TailFile returns the last n lines of a log file.
func TailFile(path string, n int) []string {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if n > 0 && len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	if len(lines) == 1 && lines[0] == "" {
		return nil
	}
	return lines
}
