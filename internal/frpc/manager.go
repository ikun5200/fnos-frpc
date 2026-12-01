package frpc

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ikun5200/fnos-frpc/internal/store"
)

// Runtime is the live state of a node's frpc process.
type Runtime struct {
	NodeID     string        `json:"nodeId"`
	Process    bool          `json:"process"`
	Phase      string        `json:"phase"` // stopped|starting|connecting|connected|backoff|error
	Connected  bool          `json:"connected"`
	Pid        int           `json:"pid"`
	StartedAt  time.Time     `json:"startedAt"`
	Restarts   int           `json:"restarts"`
	LastError  string        `json:"lastError"`
	LastExit   string        `json:"lastExit"`
	Proxies    []ProxyStatus `json:"proxies"`
	TrafficIn  int64         `json:"trafficIn"`
	TrafficOut int64         `json:"trafficOut"`
	CurConns   int           `json:"curConns"`
	DashOK     bool          `json:"dashOk"`
	DashError  string        `json:"dashError"`
	UpdatedAt  time.Time     `json:"updatedAt"`
}

type instance struct {
	cmd        *exec.Cmd
	writer     *lineWriter
	done       chan struct{}
	pid        int
	desired    bool
	stopping   bool
	startedAt  time.Time
	restarts   int
	generation int
	timer      *time.Timer
}

// Manager supervises one frpc process per node.
type Manager struct {
	st        *store.Store
	logs      *Logs
	mu        sync.Mutex
	upgradeMu sync.Mutex
	limitMu   sync.Mutex
	limitHits map[string]time.Time
	insts     map[string]*instance
	runtime   map[string]*Runtime
	binPath   string
	stop      chan struct{}
}

// NewManager builds a manager and resolves the frpc binary.
func NewManager(st *store.Store, logs *Logs) *Manager {
	m := &Manager{
		st: st, logs: logs,
		insts:     map[string]*instance{},
		runtime:   map[string]*Runtime{},
		limitHits: map[string]time.Time{},
		stop:      make(chan struct{}),
	}
	m.binPath = m.resolveBinary()
	return m
}

func (m *Manager) resolveBinary() string {
	candidates := []string{filepath.Join(m.st.Dir(), "bin", "frpc"), "/usr/local/bin/frpc", "frpc"}
	for _, c := range candidates {
		if strings.Contains(c, "/") {
			if st, err := os.Stat(c); err == nil && !st.IsDir() {
				return c
			}
			continue
		}
		if p, err := exec.LookPath(c); err == nil {
			return p
		}
	}
	return "frpc"
}

// BinPath returns the frpc binary in use.
func (m *Manager) BinPath() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.binPath
}

// BinaryVersion runs frpc -v.
func (m *Manager) BinaryVersion() string {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, m.BinPath(), "-v").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// Logs returns the log hub.
func (m *Manager) Logs() *Logs { return m.logs }

func (m *Manager) ensureInst(id string) *instance {
	if m.insts[id] == nil {
		m.insts[id] = &instance{done: make(chan struct{})}
	}
	return m.insts[id]
}

func (m *Manager) rt(id string) *Runtime {
	if m.runtime[id] == nil {
		m.runtime[id] = &Runtime{NodeID: id, Phase: "stopped"}
	}
	return m.runtime[id]
}

// RuntimeAll returns a copy of every runtime.
func (m *Manager) RuntimeAll() map[string]Runtime {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]Runtime, len(m.runtime))
	for id, r := range m.runtime {
		out[id] = *r
	}
	return out
}

// RuntimeOf returns one runtime copy.
func (m *Manager) RuntimeOf(id string) Runtime {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, ok := m.runtime[id]; ok {
		return *r
	}
	return Runtime{NodeID: id, Phase: "stopped"}
}

// StartAuto starts nodes marked enabled + autostart.
func (m *Manager) StartAuto() {
	if !m.st.Settings().AutoStartAll {
		return
	}
	for _, n := range m.st.Nodes() {
		if n.Enabled && n.AutoStart {
			if err := m.Start(n.ID); err != nil {
				m.st.AddEvent("error", fmt.Sprintf("节点 %s 自动启动失败: %v", n.Name, err))
			}
		}
	}
}

// Start launches the frpc process of a node.
func (m *Manager) Start(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.startLocked(id)
}

func (m *Manager) startLocked(id string) error {
	n, ok := m.st.Node(id)
	if !ok {
		return store.ErrNotFound
	}
	inst := m.ensureInst(id)
	if inst.cmd != nil {
		return nil
	}
	if strings.TrimSpace(n.ServerAddr) == "" {
		return errors.New("未填写 frps 地址")
	}
	s := m.st.Settings()
	cfgPath, err := WriteConfig(m.st.Dir(), n, s)
	if err != nil {
		return fmt.Errorf("写入配置失败: %w", err)
	}
	logPath := filepath.Join(m.st.Dir(), "logs", id+".log")
	maxBytes := int64(s.FrpcLogMaxMB) * 1024 * 1024
	if maxBytes <= 0 {
		maxBytes = 10 * 1024 * 1024
	}
	inst.writer = newLineWriter(logPath, maxBytes, id, m.logs)

	cmd := exec.Command(m.binPath, "-c", cfgPath)
	cmd.Stdout = inst.writer
	cmd.Stderr = inst.writer
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Env = append(os.Environ(), "TZ=Asia/Shanghai")
	if err := cmd.Start(); err != nil {
		inst.writer.Close()
		inst.writer = nil
		return fmt.Errorf("启动 frpc 失败: %w", err)
	}

	inst.generation++
	inst.cmd = cmd
	inst.pid = cmd.Process.Pid
	inst.desired = true
	inst.stopping = false
	inst.startedAt = time.Now()
	inst.done = make(chan struct{})

	rt := m.rt(id)
	rt.Process = true
	rt.Pid = inst.pid
	rt.StartedAt = inst.startedAt
	rt.Phase = "starting"
	rt.LastError = ""
	rt.Restarts = inst.restarts
	rt.UpdatedAt = time.Now()

	m.logs.System(id, fmt.Sprintf("[面板] 启动 frpc (pid %d, 配置 %s)", inst.pid, cfgPath))
	m.st.AddEvent("info", fmt.Sprintf("节点 %s 已启动", n.Name))

	gen := inst.generation
	done := inst.done
	go func(cmd *exec.Cmd, gen int, done chan struct{}) {
		err := cmd.Wait()
		close(done)
		m.handleExit(id, gen, err)
	}(cmd, gen, done)
	return nil
}

func (m *Manager) handleExit(id string, gen int, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	inst := m.insts[id]
	if inst == nil || inst.generation != gen {
		return
	}
	rt := m.rt(id)
	uptime := time.Since(inst.startedAt)
	if uptime > time.Minute {
		inst.restarts = 0
	}
	inst.cmd = nil
	inst.pid = 0
	rt.Process = false
	rt.Pid = 0
	rt.Connected = false
	rt.UpdatedAt = time.Now()
	if inst.writer != nil {
		inst.writer.Close()
		inst.writer = nil
	}

	exitMsg := "进程退出"
	if err != nil {
		exitMsg = err.Error()
	}
	rt.LastExit = exitMsg
	m.logs.System(id, "[面板] frpc "+exitMsg)

	if inst.stopping || !inst.desired {
		inst.stopping = false
		rt.Phase = "stopped"
		return
	}

	s := m.st.Settings()
	if !s.Watchdog {
		inst.desired = false
		rt.Phase = "error"
		rt.LastError = exitMsg
		m.st.AddEvent("error", fmt.Sprintf("节点 %s 已退出（看门狗关闭）: %s", m.nodeName(id), exitMsg))
		return
	}
	if s.RestartMaxRetries > 0 && inst.restarts >= s.RestartMaxRetries {
		inst.desired = false
		rt.Phase = "error"
		rt.LastError = fmt.Sprintf("%s（已重试 %d 次，停止）", exitMsg, inst.restarts)
		m.st.AddEvent("error", fmt.Sprintf("节点 %s 重试达到上限，已停止", m.nodeName(id)))
		return
	}

	backoff := s.RestartBackoffSec
	if backoff <= 0 {
		backoff = 5
	}
	delay := time.Duration(backoff*(inst.restarts+1)) * time.Second
	if delay > 60*time.Second {
		delay = 60 * time.Second
	}
	inst.restarts++
	rt.Phase = "backoff"
	rt.Restarts = inst.restarts
	rt.LastError = exitMsg
	m.st.AddEvent("warn", fmt.Sprintf("节点 %s 退出，%s 后重启（第 %d 次）", m.nodeName(id), delay, inst.restarts))

	inst.timer = time.AfterFunc(delay, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if inst.desired && inst.cmd == nil {
			if err := m.startLocked(id); err != nil {
				rt.Phase = "error"
				rt.LastError = err.Error()
				m.st.AddEvent("error", fmt.Sprintf("节点 %s 重启失败: %v", m.nodeName(id), err))
				inst.desired = false
			}
		}
	})
}

func (m *Manager) nodeName(id string) string {
	if n, ok := m.st.Node(id); ok {
		return n.Name
	}
	return id
}

// Stop terminates a node's frpc process.
func (m *Manager) Stop(id string) error {
	m.mu.Lock()
	inst := m.ensureInst(id)
	inst.desired = false
	inst.stopping = true
	if inst.timer != nil {
		inst.timer.Stop()
		inst.timer = nil
	}
	if inst.cmd == nil {
		m.rt(id).Phase = "stopped"
		m.rt(id).Process = false
		inst.stopping = false
		m.mu.Unlock()
		return nil
	}
	pid := inst.pid
	done := inst.done
	timeout := time.Duration(m.st.Settings().StopTimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	m.logs.System(id, fmt.Sprintf("[面板] 停止 frpc (pid %d)", pid))
	m.mu.Unlock()

	_ = syscall.Kill(-pid, syscall.SIGTERM)
	select {
	case <-done:
	case <-time.After(timeout):
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
	m.mu.Lock()
	m.rt(id).Phase = "stopped"
	m.mu.Unlock()
	m.st.AddEvent("info", fmt.Sprintf("节点 %s 已停止", m.nodeName(id)))
	return nil
}

// Restart stops then starts a node.
func (m *Manager) Restart(id string) error {
	if err := m.Stop(id); err != nil {
		return err
	}
	m.mu.Lock()
	inst := m.ensureInst(id)
	inst.restarts = 0
	m.mu.Unlock()
	return m.Start(id)
}

// Reload rewrites the config and asks frpc to reload it.
func (m *Manager) Reload(id string) error {
	n, ok := m.st.Node(id)
	if !ok {
		return store.ErrNotFound
	}
	s := m.st.Settings()
	if _, err := WriteConfig(m.st.Dir(), n, s); err != nil {
		return err
	}
	m.mu.Lock()
	running := m.insts[id] != nil && m.insts[id].cmd != nil
	m.mu.Unlock()
	if !running {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cl := newAdminClient(n.AdminPort, n.AdminUser, n.AdminPass)
	if err := cl.Reload(ctx); err != nil {
		m.logs.System(id, "[面板] 热重载失败，改为重启进程: "+err.Error())
		return m.Restart(id)
	}
	m.logs.System(id, "[面板] 配置已热重载")
	return nil
}

// SyncNode applies a saved node: restart on port change, otherwise reload.
func (m *Manager) SyncNode(n store.Node, old store.Node) {
	m.mu.Lock()
	running := m.insts[n.ID] != nil && m.insts[n.ID].cmd != nil
	m.mu.Unlock()
	if !running {
		// Keep the file fresh even while stopped.
		_, _ = WriteConfig(m.st.Dir(), n, m.st.Settings())
		return
	}
	// These fields only take effect when frpc logs in again, so a hot reload
	// is not enough: restart the process when any of them changes.
	critical := old.ID != "" && (old.AdminPort != n.AdminPort ||
		old.ServerAddr != n.ServerAddr || old.ServerPort != n.ServerPort ||
		old.User != n.User || old.AuthMethod != n.AuthMethod || old.Token != n.Token ||
		old.OIDCClientID != n.OIDCClientID || old.OIDCClientSecret != n.OIDCClientSecret ||
		old.OIDCAudience != n.OIDCAudience || old.TLSEnable != n.TLSEnable ||
		old.TLSServerName != n.TLSServerName || old.Protocol != n.Protocol ||
		old.TCPMux != n.TCPMux || old.PoolCount != n.PoolCount ||
		old.HeartbeatInterval != n.HeartbeatInterval || old.HeartbeatTimeout != n.HeartbeatTimeout)
	if critical {
		_ = m.Restart(n.ID)
		return
	}
	_ = m.Reload(n.ID)
}

// Remove stops and forgets a node.
func (m *Manager) Remove(id string) {
	_ = m.Stop(id)
	m.mu.Lock()
	delete(m.insts, id)
	delete(m.runtime, id)
	m.mu.Unlock()
	_ = os.RemoveAll(filepath.Join(m.st.Dir(), "configs", id))
	_ = os.Remove(m.LogPath(id))
	_ = os.Remove(m.LogPath(id) + ".1")
	m.logs.Clear(id)
}

// ApplySettings reloads every running node after settings changes.
func (m *Manager) ApplySettings() {
	for _, n := range m.st.Nodes() {
		m.mu.Lock()
		running := m.insts[n.ID] != nil && m.insts[n.ID].cmd != nil
		m.mu.Unlock()
		if running {
			_ = m.Reload(n.ID)
		} else {
			_, _ = WriteConfig(m.st.Dir(), n, m.st.Settings())
		}
	}
}

// Loop polls proxy status until Stop is called.
func (m *Manager) Loop(ctx context.Context) {
	for {
		s := m.st.Settings()
		interval := time.Duration(s.PollIntervalSec) * time.Second
		if interval < 2*time.Second {
			interval = 2 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-m.stop:
			return
		case <-time.After(interval):
			m.poll()
		}
	}
}

// Shutdown stops every frpc process.
func (m *Manager) Shutdown() {
	close(m.stop)
	for _, n := range m.st.Nodes() {
		_ = m.Stop(n.ID)
	}
}

func (m *Manager) poll() {
	m.mu.Lock()
	ids := make([]string, 0, len(m.insts))
	for id, inst := range m.insts {
		if inst.cmd != nil {
			ids = append(ids, id)
		}
	}
	m.mu.Unlock()

	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			m.pollOne(id)
		}(id)
	}
	wg.Wait()
}

func (m *Manager) pollOne(id string) {
	n, ok := m.st.Node(id)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()

	statuses, err := newAdminClient(n.AdminPort, n.AdminUser, n.AdminPass).Status(ctx)
	rt := m.RuntimeOf(id)
	rt.UpdatedAt = time.Now()

	if err != nil {
		// Process alive but admin API unreachable: still starting up.
		rt.Phase = "starting"
		rt.Proxies = nil
		m.storeRuntime(id, rt)
		return
	}

	hasRunning := false
	for _, ps := range statuses {
		if ps.Status == "running" {
			hasRunning = true
			break
		}
	}
	phase, lastErr := m.phaseFromLogs(id)
	if hasRunning {
		// A running proxy is proof the frpc<->frps control channel is up.
		phase = "connected"
		lastErr = ""
	} else if phase == "" {
		// No log evidence either way: with no proxies configured frpc has
		// nothing to report, so call it running instead of connecting forever.
		phase = "running"
	}
	rt.Phase = phase
	rt.Connected = phase == "connected"
	rt.LastError = lastErr

	if n.DashURL != "" {
		dash, derr := FetchDash(ctx, n.DashURL, n.DashUser, n.DashPass)
		if derr != nil {
			rt.DashOK = false
			rt.DashError = derr.Error()
		} else {
			rt.DashOK = true
			rt.DashError = ""
			rt.TrafficIn = dash.TotalIn
			rt.TrafficOut = dash.TotalOut
			rt.CurConns = dash.CurConns
			for i := range statuses {
				if dp, ok := dash.Proxies[statuses[i].Name]; ok {
					statuses[i].CurConns = dp.CurConns
					statuses[i].TodayIn = dp.TodayIn
					statuses[i].TodayOut = dp.TodayOut
					if statuses[i].Status != "running" && dp.Status == "online" {
						statuses[i].Status = "running"
					}
				}
			}
		}
	}

	m.enforceConnLimits(n, statuses)

	// Disabled proxies never appear in frpc; add them as skipped for the UI.
	for _, p := range n.Proxies {
		if p.Enabled {
			continue
		}
		statuses = append(statuses, ProxyStatus{Name: p.Name, Type: p.Type, Status: "disabled"})
	}
	rt.Proxies = statuses
	m.storeRuntime(id, rt)
}

func (m *Manager) storeRuntime(id string, rt Runtime) {
	m.mu.Lock()
	m.runtime[id] = &rt
	m.mu.Unlock()
}

// phaseFromLogs infers the connection phase from recent frpc output.
// It returns "" when the log carries no evidence (e.g. log level is warn).
func (m *Manager) phaseFromLogs(id string) (string, string) {
	lines := m.logs.Ring(id, 300)
	for i := len(lines) - 1; i >= 0; i-- {
		t := lines[i].Text
		switch {
		case strings.Contains(t, "login to server success"):
			return "connected", ""
		case strings.Contains(t, "login to server failed"):
			return "error", t
		case strings.Contains(t, "connect to server error"):
			return "error", t
		case strings.Contains(t, "connection closed"),
			strings.Contains(t, "try to connect to server"):
			return "connecting", ""
		}
	}
	return "", ""
}

// LogPath is the log file of a node.
func (m *Manager) LogPath(id string) string {
	return filepath.Join(m.st.Dir(), "logs", id+".log")
}

// ConfigPath is the generated config file of a node.
func (m *Manager) ConfigPath(id string) string {
	return filepath.Join(m.st.Dir(), "configs", id, "frpc.toml")
}

// enforceConnLimits watches per-proxy connection counts (from the frps
// dashboard) and warns or disables a proxy when it exceeds its limit.
func (m *Manager) enforceConnLimits(n store.Node, statuses []ProxyStatus) {
	byName := make(map[string]int, len(statuses))
	for _, ps := range statuses {
		byName[ps.Name] = ps.CurConns
	}
	for _, p := range n.Proxies {
		if p.MaxConns <= 0 {
			continue
		}
		conns, ok := byName[p.Name]
		if !ok || conns <= p.MaxConns {
			continue
		}
		if p.OnConnLimit != "disable" {
			// Warnings are throttled; auto-disable must act immediately.
			key := n.ID + "/" + p.ID
			m.limitMu.Lock()
			recent := time.Since(m.limitHits[key]) < 5*time.Minute
			if !recent {
				m.limitHits[key] = time.Now()
			}
			m.limitMu.Unlock()
			if recent {
				continue
			}
		}

		if p.OnConnLimit == "disable" {
			m.st.AddEvent("error", fmt.Sprintf("代理 %s 连接数 %d 超过上限 %d，已自动停用", p.Name, conns, p.MaxConns))
			if _, err := m.st.UpdateProxies(n.ID, func(list []store.Proxy) ([]store.Proxy, error) {
				for i := range list {
					if list[i].ID == p.ID {
						list[i].Enabled = false
					}
				}
				return list, nil
			}); err == nil {
				_ = m.Reload(n.ID)
			}
			continue
		}
		m.st.AddEvent("warn", fmt.Sprintf("代理 %s 连接数 %d 超过上限 %d（仅提醒）", p.Name, conns, p.MaxConns))
	}
}
