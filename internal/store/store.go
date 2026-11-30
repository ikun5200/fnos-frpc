package store

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Store is the file backed state of the panel.
type Store struct {
	mu     sync.RWMutex
	dir    string
	path   string
	snap   Snapshot
	events []Event

	// InitPassword is set when the panel generated a random first-run
	// password because none was supplied.
	InitPassword string
}

var ErrNotFound = errors.New("not found")

// Open loads (or creates) the state under dir.
func Open(dir, initialPassword string) (*Store, error) {
	s := &Store{dir: dir, path: filepath.Join(dir, "state.json")}
	for _, d := range []string{"", "logs", "configs", "history", "events", "bin"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			return nil, err
		}
	}
	b, err := os.ReadFile(s.path)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}
		s.snap = Snapshot{Version: 1, Settings: DefaultSettings(), Nodes: []Node{}}
		if initialPassword == "" {
			initialPassword = randomPassword()
			s.InitPassword = initialPassword
			_ = os.WriteFile(filepath.Join(dir, "initial-password.txt"), []byte(initialPassword+"\n"), 0o600)
		}
		s.snap.Settings.PasswordHash = HashPassword(initialPassword)
		if err := s.save(); err != nil {
			return nil, err
		}
		return s, nil
	}
	if err := json.Unmarshal(b, &s.snap); err != nil {
		return nil, fmt.Errorf("state.json 损坏: %w", err)
	}
	// Backfill defaults for newly added settings.
	def := DefaultSettings()
	if s.snap.Settings.PollIntervalSec <= 0 {
		s.snap.Settings.PollIntervalSec = def.PollIntervalSec
	}
	if s.snap.Settings.LogRetentionDays <= 0 {
		s.snap.Settings.LogRetentionDays = def.LogRetentionDays
	}
	if s.snap.Settings.AdminPortBase == 0 {
		s.snap.Settings.AdminPortBase = def.AdminPortBase
	}
	if s.snap.Settings.SessionHours == 0 {
		s.snap.Settings.SessionHours = def.SessionHours
	}
	if s.snap.Settings.StopTimeoutSec == 0 {
		s.snap.Settings.StopTimeoutSec = def.StopTimeoutSec
	}
	if s.snap.Settings.HistoryKeep == 0 {
		s.snap.Settings.HistoryKeep = def.HistoryKeep
	}
	if s.snap.Settings.FrpcLogMaxMB == 0 {
		s.snap.Settings.FrpcLogMaxMB = def.FrpcLogMaxMB
	}
	if s.snap.Settings.FrpcLogLevel == "" {
		s.snap.Settings.FrpcLogLevel = def.FrpcLogLevel
	}
	if s.snap.Nodes == nil {
		s.snap.Nodes = []Node{}
	}
	for i := range s.snap.Nodes {
		s.snap.Nodes[i].normalize()
	}
	return s, nil
}

func (n *Node) normalize() {
	if n.Protocol == "" {
		n.Protocol = "tcp"
	}
	if n.AuthMethod == "" {
		n.AuthMethod = "token"
	}
	if n.AdminUser == "" {
		n.AdminUser = "panel"
	}
	if n.ServerPort == 0 {
		n.ServerPort = 7000
	}
	if n.HeartbeatInterval == 0 {
		n.HeartbeatInterval = 30
	}
	if n.HeartbeatTimeout == 0 {
		n.HeartbeatTimeout = 90
	}
	if n.Proxies == nil {
		n.Proxies = []Proxy{}
	}
	for i := range n.Proxies {
		if n.Proxies[i].LocalIP == "" {
			n.Proxies[i].LocalIP = "127.0.0.1"
		}
	}
}

func (s *Store) save() error {
	b, err := json.MarshalIndent(s.snap, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Dir returns the data directory.
func (s *Store) Dir() string { return s.dir }

// Path joins a sub path inside the data dir.
func (s *Store) Path(elem ...string) string {
	return filepath.Join(append([]string{s.dir}, elem...)...)
}

// Snapshot returns a deep copy of the state.
func (s *Store) Snapshot() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return deepCopy(s.snap)
}

// Settings returns a copy of the settings.
func (s *Store) Settings() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := s.snap.Settings
	out.AllowedCIDRs = append([]string(nil), s.snap.Settings.AllowedCIDRs...)
	return out
}

// SaveSettings persists settings.
func (s *Store) SaveSettings(v Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if v.PasswordHash == "" {
		v.PasswordHash = s.snap.Settings.PasswordHash
	}
	s.snap.Settings = v
	return s.save()
}

// SetPassword replaces the panel password.
func (s *Store) SetPassword(pw string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.snap.Settings.PasswordHash = HashPassword(pw)
	_ = os.Remove(filepath.Join(s.dir, "initial-password.txt"))
	return s.save()
}

// CheckPassword verifies the panel password.
func (s *Store) CheckPassword(pw string) bool {
	s.mu.RLock()
	hash := s.snap.Settings.PasswordHash
	s.mu.RUnlock()
	return VerifyPassword(pw, hash)
}

// Nodes returns a deep copy of all nodes.
func (s *Store) Nodes() []Node {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Node, len(s.snap.Nodes))
	copy(out, s.snap.Nodes)
	for i := range out {
		out[i].Proxies = append([]Proxy(nil), out[i].Proxies...)
	}
	return out
}

// Node returns one node by id.
func (s *Store) Node(id string) (Node, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, n := range s.snap.Nodes {
		if n.ID == id {
			n.Proxies = append([]Proxy(nil), n.Proxies...)
			return n, true
		}
	}
	return Node{}, false
}

// CreateNode inserts a node and assigns an id when missing.
func (s *Store) CreateNode(n Node) (Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(n.Name) == "" {
		return Node{}, errors.New("节点名称不能为空")
	}
	for _, x := range s.snap.Nodes {
		if strings.EqualFold(x.Name, n.Name) {
			return Node{}, errors.New("节点名称已存在")
		}
	}
	if n.ID == "" {
		n.ID = NewID(6)
	}
	now := time.Now()
	n.CreatedAt, n.UpdatedAt = now, now
	if n.AdminPort == 0 {
		n.AdminPort = nextAdminPort(s.snap.Nodes, s.snap.Settings.AdminPortBase)
	}
	n.normalize()
	s.snap.Nodes = append(s.snap.Nodes, n)
	if err := s.save(); err != nil {
		s.snap.Nodes = s.snap.Nodes[:len(s.snap.Nodes)-1]
		return Node{}, err
	}
	return n, nil
}

func nextAdminPort(nodes []Node, base int) int {
	used := map[int]bool{}
	for _, n := range nodes {
		used[n.AdminPort] = true
	}
	for p := base; p < base+500; p++ {
		if !used[p] {
			return p
		}
	}
	return base
}

// UpdateNode replaces a node, preserving creation time and proxy helpers.
func (s *Store) UpdateNode(n Node) (Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i, x := range s.snap.Nodes {
		if x.ID == n.ID {
			idx = i
			break
		}
		if strings.EqualFold(x.Name, n.Name) {
			return Node{}, errors.New("节点名称已存在")
		}
	}
	if idx < 0 {
		return Node{}, ErrNotFound
	}
	n.normalize()
	n.CreatedAt = s.snap.Nodes[idx].CreatedAt
	n.UpdatedAt = time.Now()
	s.snap.Nodes[idx] = n
	if err := s.save(); err != nil {
		return Node{}, err
	}
	return n, nil
}

// DeleteNode removes a node.
func (s *Store) DeleteNode(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, n := range s.snap.Nodes {
		if n.ID == id {
			s.snap.Nodes = append(s.snap.Nodes[:i], s.snap.Nodes[i+1:]...)
			return s.save()
		}
	}
	return ErrNotFound
}

// UpdateProxies replaces the proxy list of a node.
func (s *Store) UpdateProxies(nodeID string, fn func([]Proxy) ([]Proxy, error)) (Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.snap.Nodes {
		if s.snap.Nodes[i].ID != nodeID {
			continue
		}
		next, err := fn(append([]Proxy(nil), s.snap.Nodes[i].Proxies...))
		if err != nil {
			return Node{}, err
		}
		seen := map[string]bool{}
		for j := range next {
			if next[j].Name == "" {
				return Node{}, errors.New("代理名称不能为空")
			}
			if seen[strings.ToLower(next[j].Name)] {
				return Node{}, fmt.Errorf("代理名称重复: %s", next[j].Name)
			}
			seen[strings.ToLower(next[j].Name)] = true
			if next[j].ID == "" {
				next[j].ID = NewID(6)
			}
			if next[j].LocalIP == "" {
				next[j].LocalIP = "127.0.0.1"
			}
		}
		s.snap.Nodes[i].Proxies = next
		s.snap.Nodes[i].UpdatedAt = time.Now()
		if err := s.save(); err != nil {
			return Node{}, err
		}
		return s.snap.Nodes[i], nil
	}
	return Node{}, ErrNotFound
}

// ReplaceState swaps in a whole snapshot (used by import/restore).
func (s *Store) ReplaceState(snap Snapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	keep := s.snap.Settings.PasswordHash
	if snap.Nodes == nil {
		snap.Nodes = []Node{}
	}
	for i := range snap.Nodes {
		snap.Nodes[i].normalize()
		if snap.Nodes[i].ID == "" {
			snap.Nodes[i].ID = NewID(6)
		}
	}
	if snap.Settings.PasswordHash == "" {
		snap.Settings.PasswordHash = keep
	}
	s.snap = snap
	return s.save()
}

// ---------- ids ----------

// NewID returns a short random hex id.
func NewID(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(b)
}

// ---------- password ----------

const pbkdf2Iter = 120000

func pbkdf2Key(password, salt []byte, iter, keyLen int) []byte {
	h := hmac.New(sha256.New, password)
	blocks := (keyLen + sha256.Size - 1) / sha256.Size
	out := make([]byte, 0, blocks*sha256.Size)
	buf := make([]byte, 4)
	for block := 1; block <= blocks; block++ {
		h.Reset()
		h.Write(salt)
		buf[0] = byte(block >> 24)
		buf[1] = byte(block >> 16)
		buf[2] = byte(block >> 8)
		buf[3] = byte(block)
		h.Write(buf)
		u := h.Sum(nil)
		t := make([]byte, len(u))
		copy(t, u)
		for i := 1; i < iter; i++ {
			h.Reset()
			h.Write(u)
			u = h.Sum(nil)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		out = append(out, t...)
	}
	return out[:keyLen]
}

// HashPassword returns an encoded pbkdf2 hash.
func HashPassword(pw string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	key := pbkdf2Key([]byte(pw), salt, pbkdf2Iter, 32)
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", pbkdf2Iter,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key))
}

// VerifyPassword checks pw against an encoded hash.
func VerifyPassword(pw, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter <= 0 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil {
		return false
	}
	got := pbkdf2Key([]byte(pw), salt, iter, len(want))
	return subtle.ConstantTimeCompare(got, want) == 1
}

func deepCopy(s Snapshot) Snapshot {
	b, _ := json.Marshal(s)
	var out Snapshot
	json.Unmarshal(b, &out)
	if out.Nodes == nil {
		out.Nodes = []Node{}
	}
	for i := range out.Nodes {
		if out.Nodes[i].Proxies == nil {
			out.Nodes[i].Proxies = []Proxy{}
		}
	}
	return out
}

func sortHistoryDesc(h []HistoryMeta) {
	sort.Slice(h, func(i, j int) bool { return h[i].Time.After(h[j].Time) })
}

const pwAlphabet = "abcdefghjkmnpqrstuvwxyzABCDEFGHJKMNPQRSTUVWXYZ23456789"

func randomPassword() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "frpc-" + NewID(6)
	}
	for i := range b {
		b[i] = pwAlphabet[int(b[i])%len(pwAlphabet)]
	}
	return string(b)
}
