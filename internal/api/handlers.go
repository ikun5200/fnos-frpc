package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ikun5200/fnos-frpc/internal/frpc"
	"github.com/ikun5200/fnos-frpc/internal/probe"
	"github.com/ikun5200/fnos-frpc/internal/store"
	"github.com/ikun5200/fnos-frpc/internal/system"
)

// ---------- helpers ----------

func decode(r *http.Request, v any) error {
	body := io.LimitReader(r.Body, 8<<20)
	return json.NewDecoder(body).Decode(v)
}

var proxyNameRe = regexp.MustCompile(`^[A-Za-z0-9_.\-]{1,64}$`)

func (s *Server) loadNode(w http.ResponseWriter, r *http.Request) (store.Node, bool) {
	id := r.PathValue("id")
	n, ok := s.st.Node(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "节点不存在")
		return store.Node{}, false
	}
	return n, true
}

// ---------- auth ----------

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decode(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	cfg := s.st.Settings()
	ip := clientIP(r)
	ok, wait := s.limiter.allow(ip, cfg.LoginMaxFail, time.Duration(cfg.LoginLockMinutes)*time.Minute)
	if !ok {
		writeErr(w, http.StatusTooManyRequests, fmt.Sprintf("尝试次数过多，请 %d 秒后再试", int(wait.Seconds())))
		return
	}
	if strings.TrimSpace(body.Username) != "admin" || !s.st.CheckPassword(body.Password) {
		s.limiter.fail(ip, cfg.LoginMaxFail, time.Duration(cfg.LoginLockMinutes)*time.Minute)
		s.st.AddEvent("warn", "面板登录失败，来源 "+ip)
		writeErr(w, http.StatusUnauthorized, "用户名或密码错误")
		return
	}
	s.limiter.success(ip)
	ttl := time.Duration(cfg.SessionHours) * time.Hour
	if ttl <= 0 {
		ttl = 72 * time.Hour
	}
	tok := s.sessions.create(ttl)
	s.setSessionCookie(w, tok, ttl)
	s.st.AddEvent("info", "面板登录成功，来源 "+ip)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": "admin"})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		s.sessions.drop(c.Value)
	}
	s.clearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": s.authed(r),
		"user":          "admin",
		"version":       s.version,
		"frpcVersion":   s.mgr.BinaryVersion(),
		"bootTime":      s.boot,
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "version": s.version,
		"uptimeSec": int(time.Since(s.boot).Seconds()),
	})
}

// ---------- state ----------

type nodeView struct {
	store.Node
	Runtime     frpc.Runtime       `json:"runtime"`
	ProxyStates []frpc.ProxyStatus `json:"proxyStates"`
}

type summary struct {
	Nodes       int   `json:"nodes"`
	Running     int   `json:"running"`
	Proxies     int   `json:"proxies"`
	Online      int   `json:"online"`
	Conns       int   `json:"conns"`
	TrafficIn   int64 `json:"trafficIn"`
	TrafficOut  int64 `json:"trafficOut"`
	ProxyErrors int   `json:"proxyErrors"`
}

func (s *Server) buildState() map[string]any {
	snap := s.st.Snapshot()
	cfg := snap.Settings
	cfg.PasswordHash = ""
	rts := s.mgr.RuntimeAll()

	nodes := make([]nodeView, 0, len(snap.Nodes))
	sum := summary{Nodes: len(snap.Nodes)}
	for _, n := range snap.Nodes {
		rt := rts[n.ID]
		if rt.NodeID == "" {
			rt = frpc.Runtime{NodeID: n.ID, Phase: "stopped"}
		}
		states := make([]frpc.ProxyStatus, 0, len(n.Proxies))
		byName := map[string]frpc.ProxyStatus{}
		for _, ps := range rt.Proxies {
			byName[ps.Name] = ps
		}
		for _, p := range n.Proxies {
			if !p.Enabled {
				states = append(states, frpc.ProxyStatus{Name: p.Name, Type: p.Type, Status: "disabled"})
				continue
			}
			if ps, ok := byName[p.Name]; ok {
				states = append(states, ps)
			} else {
				st := "waiting"
				if !rt.Process {
					st = "stopped"
				}
				states = append(states, frpc.ProxyStatus{Name: p.Name, Type: p.Type, Status: st})
			}
		}
		if rt.Process {
			sum.Running++
		}
		sum.Proxies += len(n.Proxies)
		sum.Conns += rt.CurConns
		sum.TrafficIn += rt.TrafficIn
		sum.TrafficOut += rt.TrafficOut
		for _, ps := range states {
			if ps.Status == "running" {
				sum.Online++
			}
			if ps.Status == "start error" || ps.Status == "error" {
				sum.ProxyErrors++
			}
		}
		nodes = append(nodes, nodeView{Node: n, Runtime: rt, ProxyStates: states})
	}

	return map[string]any{
		"user":        "admin",
		"version":     s.version,
		"frpcVersion": s.mgr.BinaryVersion(),
		"bootTime":    s.boot,
		"settings":    cfg,
		"nodes":       nodes,
		"system":      system.Read(s.st.Dir()),
		"events":      s.st.Events(40),
		"summary":     sum,
		"dataDir":     s.st.Dir(),
	}
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.buildState())
}

func (s *Server) handleSystem(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, system.Read(s.st.Dir()))
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 {
		limit = 100
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": s.st.Events(limit)})
}

// ---------- nodes ----------

func validateNode(n *store.Node, existing bool, old store.Node) error {
	n.Name = strings.TrimSpace(n.Name)
	n.ServerAddr = strings.TrimSpace(n.ServerAddr)
	if n.Name == "" {
		return errors.New("节点名称不能为空")
	}
	if n.ServerAddr == "" {
		return errors.New("frps 地址不能为空")
	}
	if n.ServerPort < 1 || n.ServerPort > 65535 {
		return errors.New("frps 端口需在 1-65535 之间")
	}
	switch n.AuthMethod {
	case "token", "oidc", "none":
	default:
		return errors.New("认证方式无效")
	}
	if n.AuthMethod == "token" && strings.TrimSpace(n.Token) == "" {
		return errors.New("token 认证需要填写 token")
	}
	switch n.Protocol {
	case "", "tcp", "kcp", "quic", "websocket":
	default:
		return errors.New("传输协议无效")
	}
	if n.Protocol == "" {
		n.Protocol = "tcp"
	}
	if n.AdminPort < 1024 || n.AdminPort > 65535 {
		return errors.New("管理端口需在 1024-65535 之间")
	}
	if n.AdminPort == n.ServerPort && n.ServerAddr == "127.0.0.1" {
		return errors.New("管理端口不能与 frps 端口相同")
	}
	if n.AdminPass == "" {
		if existing {
			n.AdminPass = old.AdminPass
		} else {
			n.AdminPass = store.NewID(12)
		}
	}
	if n.AdminUser == "" {
		n.AdminUser = "panel"
	}
	if n.PoolCount < 0 || n.PoolCount > 100 {
		return errors.New("连接池数量需在 0-100 之间")
	}
	if n.HeartbeatInterval < 0 || n.HeartbeatInterval > 3600 {
		return errors.New("心跳间隔无效")
	}
	if n.HeartbeatTimeout < 0 || n.HeartbeatTimeout > 3600 {
		return errors.New("心跳超时无效")
	}
	return nil
}

func (s *Server) ensureAdminPortFree(n store.Node) error {
	for _, x := range s.st.Nodes() {
		if x.ID != n.ID && x.AdminPort == n.AdminPort {
			return fmt.Errorf("管理端口 %d 已被节点「%s」占用", n.AdminPort, x.Name)
		}
	}
	return nil
}

func (s *Server) handleNodeCreate(w http.ResponseWriter, r *http.Request) {
	var body store.Node
	if err := decode(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	body.ID = ""
	body.Proxies = nil
	body.Enabled = false
	def := store.DefaultNode()
	if body.AuthMethod == "" {
		body.AuthMethod = def.AuthMethod
	}
	if body.ServerPort == 0 {
		body.ServerPort = 7000
	}
	if body.AdminPort == 0 {
		body.AdminPort = nextFreePort(s.st.Nodes(), s.st.Settings().AdminPortBase)
	}
	if body.Protocol == "" {
		body.Protocol = "tcp"
	}
	if body.AdminUser == "" {
		body.AdminUser = "panel"
	}
	if err := validateNode(&body, false, store.Node{}); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.ensureAdminPortFree(body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	n, err := s.st.CreateNode(body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.st.AddEvent("info", "新增节点 "+n.Name)
	s.mgr.SyncNode(n, store.Node{})
	writeJSON(w, http.StatusOK, n)
}

func nextFreePort(nodes []store.Node, base int) int {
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

func (s *Server) handleNodeUpdate(w http.ResponseWriter, r *http.Request) {
	old, ok := s.loadNode(w, r)
	if !ok {
		return
	}
	var body store.Node
	if err := decode(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	body.ID = old.ID
	body.Proxies = old.Proxies
	body.Enabled = old.Enabled
	body.CreatedAt = old.CreatedAt
	if err := validateNode(&body, true, old); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.ensureAdminPortFree(body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	n, err := s.st.UpdateNode(body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.st.AddEvent("info", "修改节点 "+n.Name)
	s.mgr.SyncNode(n, old)
	writeJSON(w, http.StatusOK, n)
}

func (s *Server) handleNodeDelete(w http.ResponseWriter, r *http.Request) {
	n, ok := s.loadNode(w, r)
	if !ok {
		return
	}
	_, _ = s.st.SaveHistory("删除节点前：" + n.Name)
	s.mgr.Remove(n.ID)
	if err := s.st.DeleteNode(n.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.st.AddEvent("info", "删除节点 "+n.Name)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleNodeStart(w http.ResponseWriter, r *http.Request) {
	n, ok := s.loadNode(w, r)
	if !ok {
		return
	}
	n.Enabled = true
	if _, err := s.st.UpdateNode(n); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.mgr.Start(n.ID); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleNodeStop(w http.ResponseWriter, r *http.Request) {
	n, ok := s.loadNode(w, r)
	if !ok {
		return
	}
	n.Enabled = false
	if _, err := s.st.UpdateNode(n); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.mgr.Stop(n.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleNodeRestart(w http.ResponseWriter, r *http.Request) {
	n, ok := s.loadNode(w, r)
	if !ok {
		return
	}
	n.Enabled = true
	if _, err := s.st.UpdateNode(n); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.mgr.Restart(n.ID); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleNodeReload(w http.ResponseWriter, r *http.Request) {
	n, ok := s.loadNode(w, r)
	if !ok {
		return
	}
	if err := s.mgr.Reload(n.ID); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleNodeConfig(w http.ResponseWriter, r *http.Request) {
	n, ok := s.loadNode(w, r)
	if !ok {
		return
	}
	text := frpc.RenderConfig(n, s.st.Settings())
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	io.WriteString(w, text)
}

// ---------- proxies ----------

var bandwidthRe = regexp.MustCompile(`^\d+(\.\d+)?(KB|MB|GB)$`)

func validateProxy(p *store.Proxy) error {
	p.Name = strings.TrimSpace(p.Name)
	p.LocalIP = strings.TrimSpace(p.LocalIP)
	if p.LocalIP == "" {
		p.LocalIP = "127.0.0.1"
	}
	if !proxyNameRe.MatchString(p.Name) {
		return errors.New("代理名称只能包含字母、数字、下划线、短横线和点，最长 64 字符")
	}
	switch p.Type {
	case "tcp", "udp":
		if p.LocalPort < 1 || p.LocalPort > 65535 {
			return errors.New("本地端口需在 1-65535 之间")
		}
		if p.RemotePort < 1 || p.RemotePort > 65535 {
			return errors.New("远程端口需在 1-65535 之间")
		}
	case "http", "https":
		var domains []string
		for _, d := range p.CustomDomains {
			d = strings.TrimSpace(d)
			if d != "" {
				domains = append(domains, d)
			}
		}
		p.CustomDomains = domains
		if len(domains) == 0 && strings.TrimSpace(p.Subdomain) == "" {
			return errors.New("HTTP/HTTPS 代理需要自定义域名或子域名")
		}
		if p.LocalPort < 1 || p.LocalPort > 65535 {
			return errors.New("本地端口需在 1-65535 之间")
		}
	default:
		return errors.New("代理类型无效")
	}

	switch p.HealthCheckType {
	case "":
	case "tcp", "http":
		if p.Type != "tcp" && p.Type != "udp" {
			return errors.New("健康检查只支持 TCP / UDP 代理")
		}
		if p.HealthCheckInterval < 0 || p.HealthCheckInterval > 3600 {
			return errors.New("健康检查间隔无效")
		}
		if p.HealthCheckTimeout < 0 || p.HealthCheckTimeout > 60 {
			return errors.New("健康检查超时无效")
		}
		if p.HealthCheckMaxFailed < 0 || p.HealthCheckMaxFailed > 100 {
			return errors.New("健康检查失败次数无效")
		}
		if p.HealthCheckType == "http" && p.HealthCheckPath != "" && !strings.HasPrefix(p.HealthCheckPath, "/") {
			return errors.New("健康检查路径需以 / 开头")
		}
	default:
		return errors.New("健康检查类型无效")
	}

	p.BandwidthLimit = strings.ToUpper(strings.TrimSpace(p.BandwidthLimit))
	if p.BandwidthLimit != "" && !bandwidthRe.MatchString(p.BandwidthLimit) {
		return errors.New("限速格式示例：2MB、500KB、1GB")
	}
	switch p.BandwidthLimitMode {
	case "", "client", "server":
	default:
		return errors.New("限速模式无效")
	}
	if p.MaxConns < 0 || p.MaxConns > 100000 {
		return errors.New("连接数上限需在 0-100000 之间")
	}
	switch p.OnConnLimit {
	case "", "warn", "disable":
	default:
		return errors.New("超限动作无效")
	}
	return nil
}

func (s *Server) handleProxyCreate(w http.ResponseWriter, r *http.Request) {
	n, ok := s.loadNode(w, r)
	if !ok {
		return
	}
	var p store.Proxy
	if err := decode(r, &p); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	p.ID = ""
	if p.Type == "" {
		p.Type = "tcp"
	}
	if p.Type == "tcp" || p.Type == "udp" {
		p.Enabled = true
	}
	if err := validateProxy(&p); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	updated, err := s.st.UpdateProxies(n.ID, func(list []store.Proxy) ([]store.Proxy, error) {
		return append(list, p), nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.st.AddEvent("info", fmt.Sprintf("节点 %s 新增代理 %s", n.Name, p.Name))
	s.mgr.SyncNode(updated, n)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleProxyUpdate(w http.ResponseWriter, r *http.Request) {
	n, ok := s.loadNode(w, r)
	if !ok {
		return
	}
	pid := r.PathValue("pid")
	var p store.Proxy
	if err := decode(r, &p); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	p.ID = pid
	if err := validateProxy(&p); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	updated, err := s.st.UpdateProxies(n.ID, func(list []store.Proxy) ([]store.Proxy, error) {
		for i := range list {
			if list[i].ID == pid {
				list[i] = p
				return list, nil
			}
		}
		return nil, store.ErrNotFound
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, "代理不存在")
		return
	}
	s.st.AddEvent("info", fmt.Sprintf("节点 %s 修改代理 %s", n.Name, p.Name))
	s.mgr.SyncNode(updated, n)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleProxyDelete(w http.ResponseWriter, r *http.Request) {
	n, ok := s.loadNode(w, r)
	if !ok {
		return
	}
	pid := r.PathValue("pid")
	var name string
	updated, err := s.st.UpdateProxies(n.ID, func(list []store.Proxy) ([]store.Proxy, error) {
		out := list[:0]
		for _, p := range list {
			if p.ID == pid {
				name = p.Name
				continue
			}
			out = append(out, p)
		}
		return out, nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.st.AddEvent("info", fmt.Sprintf("节点 %s 删除代理 %s", n.Name, name))
	s.mgr.SyncNode(updated, n)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleProxyToggle(w http.ResponseWriter, r *http.Request) {
	n, ok := s.loadNode(w, r)
	if !ok {
		return
	}
	pid := r.PathValue("pid")
	var now bool
	updated, err := s.st.UpdateProxies(n.ID, func(list []store.Proxy) ([]store.Proxy, error) {
		for i := range list {
			if list[i].ID == pid {
				list[i].Enabled = !list[i].Enabled
				now = list[i].Enabled
				return list, nil
			}
		}
		return nil, store.ErrNotFound
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, "代理不存在")
		return
	}
	s.mgr.SyncNode(updated, n)
	writeJSON(w, http.StatusOK, map[string]any{"enabled": now})
}

// ---------- logs ----------

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	nodeID := r.URL.Query().Get("node")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 1500 {
		limit = 500
	}
	var lines []frpc.LogLine
	if nodeID == "" {
		lines = s.mgr.Logs().RingAll(limit)
	} else {
		lines = s.mgr.Logs().Ring(nodeID, limit)
	}
	if len(lines) == 0 && nodeID != "" {
		raw := frpc.TailFile(s.mgr.LogPath(nodeID), limit)
		lines = frpc.ParseLines(nodeID, raw)
	}
	writeJSON(w, http.StatusOK, map[string]any{"lines": lines})
}

func (s *Server) handleLogStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "不支持流式输出")
		return
	}
	nodeID := r.URL.Query().Get("node")
	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, ": connected %s\n\n", nodeID)
	flusher.Flush()

	subID, ch := s.mgr.Logs().Subscribe()
	defer s.mgr.Logs().Unsubscribe(subID)
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev, open := <-ch:
			if !open {
				return
			}
			if nodeID != "" && ev.Node != nodeID {
				continue
			}
			b, _ := json.Marshal(ev)
			fmt.Fprintf(w, "data: %s\n\n", b)
			flusher.Flush()
		case <-ticker.C:
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

func (s *Server) handleLogClear(w http.ResponseWriter, r *http.Request) {
	nodeID := r.URL.Query().Get("node")
	if nodeID == "" {
		writeErr(w, http.StatusBadRequest, "缺少 node")
		return
	}
	s.mgr.Logs().Clear(nodeID)
	os.Remove(s.mgr.LogPath(nodeID))
	s.mgr.Logs().System(nodeID, "[面板] 日志已清空")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleLogDownload(w http.ResponseWriter, r *http.Request) {
	nodeID := r.URL.Query().Get("node")
	if nodeID == "" {
		writeErr(w, http.StatusBadRequest, "缺少 node")
		return
	}
	path := s.mgr.LogPath(nodeID)
	if _, err := os.Stat(path); err != nil {
		writeErr(w, http.StatusNotFound, "日志文件不存在")
		return
	}
	id := nodeID
	if n, ok := s.st.Node(nodeID); ok {
		id = n.Name
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"frpc-%s.log\"", id))
	http.ServeFile(w, r, path)
}

// ---------- settings ----------

func (s *Server) handleSettingsGet(w http.ResponseWriter, r *http.Request) {
	cfg := s.st.Settings()
	cfg.PasswordHash = ""
	writeJSON(w, http.StatusOK, cfg)
}

func validateSettings(c *store.Settings) error {
	c.SiteName = strings.TrimSpace(c.SiteName)
	if c.SiteName == "" {
		c.SiteName = "frpc 控制台"
	}
	switch c.Theme {
	case "auto", "light", "dark":
	default:
		return errors.New("主题设置无效")
	}
	if c.SessionHours < 1 || c.SessionHours > 720 {
		return errors.New("会话时长需在 1-720 小时之间")
	}
	if c.LoginMaxFail < 1 || c.LoginMaxFail > 100 {
		return errors.New("登录失败上限需在 1-100 之间")
	}
	if c.LoginLockMinutes < 1 || c.LoginLockMinutes > 1440 {
		return errors.New("锁定时间需在 1-1440 分钟之间")
	}
	if c.LogRetentionDays < 1 || c.LogRetentionDays > 365 {
		return errors.New("日志保留天数需在 1-365 之间")
	}
	switch c.FrpcLogLevel {
	case "trace", "debug", "info", "warn", "error":
	default:
		return errors.New("日志级别无效")
	}
	if c.FrpcLogMaxMB < 1 || c.FrpcLogMaxMB > 500 {
		return errors.New("单个日志大小需在 1-500 MB 之间")
	}
	if c.PollIntervalSec < 2 || c.PollIntervalSec > 60 {
		return errors.New("状态刷新间隔需在 2-60 秒之间")
	}
	if c.RestartBackoffSec < 1 || c.RestartBackoffSec > 60 {
		return errors.New("重启退避需在 1-60 秒之间")
	}
	if c.RestartMaxRetries < 0 || c.RestartMaxRetries > 100 {
		return errors.New("最大重试次数需在 0-100 之间")
	}
	if c.StopTimeoutSec < 1 || c.StopTimeoutSec > 60 {
		return errors.New("停止超时需在 1-60 秒之间")
	}
	if c.HistoryKeep < 1 || c.HistoryKeep > 200 {
		return errors.New("配置历史保留数量需在 1-200 之间")
	}
	if c.AdminPortBase < 1024 || c.AdminPortBase > 60000 {
		return errors.New("管理端口起始值需在 1024-60000 之间")
	}
	if c.MirrorPrefix != "" {
		if !strings.HasPrefix(c.MirrorPrefix, "http://") && !strings.HasPrefix(c.MirrorPrefix, "https://") {
			return errors.New("下载加速地址需以 http:// 或 https:// 开头")
		}
	}
	for _, raw := range c.AllowedCIDRs {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if strings.Contains(raw, "/") {
			if _, _, err := net.ParseCIDR(raw); err != nil {
				return fmt.Errorf("IP 白名单格式错误: %s", raw)
			}
		} else if net.ParseIP(raw) == nil {
			return fmt.Errorf("IP 白名单格式错误: %s", raw)
		}
	}
	return nil
}

func (s *Server) handleSettingsPut(w http.ResponseWriter, r *http.Request) {
	old := s.st.Settings()
	var body store.Settings
	if err := decode(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if err := validateSettings(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	body.PasswordHash = old.PasswordHash
	if err := s.st.SaveSettings(body); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.mgr.ApplySettings()
	s.st.Purge(body.LogRetentionDays)
	s.st.AddEvent("info", "面板设置已更新")
	body.PasswordHash = ""
	writeJSON(w, http.StatusOK, body)
}

func (s *Server) handlePassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Current string `json:"current"`
		Next    string `json:"next"`
	}
	if err := decode(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if !s.st.CheckPassword(body.Current) {
		writeErr(w, http.StatusBadRequest, "当前密码错误")
		return
	}
	if len(body.Next) < 6 {
		writeErr(w, http.StatusBadRequest, "新密码至少 6 位")
		return
	}
	if err := s.st.SetPassword(body.Next); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.sessions.dropAll()
	s.clearSessionCookie(w)
	s.st.AddEvent("warn", "面板密码已修改，所有会话已失效")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------- history / backup ----------

func (s *Server) handleHistoryList(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"history": s.st.History()})
}

func (s *Server) handleHistorySave(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Reason string `json:"reason"`
	}
	_ = decode(r, &body)
	reason := strings.TrimSpace(body.Reason)
	if reason == "" {
		reason = "手动快照"
	}
	meta, err := s.st.SaveHistory(reason)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.st.AddEvent("info", "保存配置快照："+reason)
	writeJSON(w, http.StatusOK, meta)
}

func (s *Server) handleHistoryGet(w http.ResponseWriter, r *http.Request) {
	entry, err := s.st.GetHistory(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "快照不存在")
		return
	}
	entry.Snapshot.Settings.PasswordHash = ""
	writeJSON(w, http.StatusOK, entry)
}

func (s *Server) handleHistoryRestore(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	entry, err := s.st.GetHistory(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "快照不存在")
		return
	}
	_, _ = s.st.SaveHistory("恢复快照前")
	if err := s.st.RestoreHistory(id); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.mgr.Reconcile()
	s.st.AddEvent("warn", fmt.Sprintf("已恢复配置快照 %s（%s）", id, entry.Reason))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleHistoryDelete(w http.ResponseWriter, r *http.Request) {
	if err := s.st.DeleteHistory(r.PathValue("id")); err != nil {
		writeErr(w, http.StatusNotFound, "快照不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	b, err := s.st.Export()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"fnos-frpc-%s.json\"", time.Now().Format("20060102-1504")))
	w.Write(b)
}

func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "读取请求失败")
		return
	}
	var wrapper struct {
		State *store.Snapshot `json:"state"`
	}
	snap := &store.Snapshot{}
	if json.Unmarshal(raw, &wrapper) == nil && wrapper.State != nil {
		snap = wrapper.State
	} else if err := json.Unmarshal(raw, snap); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON 格式不正确")
		return
	}
	if snap.Settings.SiteName == "" {
		snap.Settings = s.st.Settings()
	}
	snap.Settings.PasswordHash = s.st.Settings().PasswordHash
	_, _ = s.st.SaveHistory("导入配置前")
	if err := s.st.ReplaceState(*snap); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.mgr.Reconcile()
	s.st.AddEvent("warn", fmt.Sprintf("已导入配置（%d 个节点）", len(snap.Nodes)))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "nodes": len(snap.Nodes)})
}

// ---------- misc ----------

func (s *Server) handleTestTCP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Host string `json:"host"`
		Port int    `json:"port"`
	}
	if err := decode(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	body.Host = strings.TrimSpace(body.Host)
	if body.Host == "" || body.Port < 1 || body.Port > 65535 {
		writeErr(w, http.StatusBadRequest, "地址或端口无效")
		return
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	err := frpc.TCPSpeaker(ctx, net.JoinHostPort(body.Host, strconv.Itoa(body.Port)), 4*time.Second)
	ms := time.Since(start).Milliseconds()
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error(), "ms": ms})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "ms": ms})
}

func (s *Server) checkLatest(force bool) (*frpc.Release, error) {
	select {
	case <-s.updateMu:
		defer func() { s.updateMu <- struct{}{} }()
	default:
		// Another check is running; wait for it.
		<-s.updateMu
		s.updateMu <- struct{}{}
		if s.lastLatest != nil && s.lastErr == "" {
			return s.lastLatest, nil
		}
		return nil, errors.New("正在检查更新")
	}
	if !force && s.lastLatest != nil && time.Since(s.lastCheck) < 10*time.Minute {
		return s.lastLatest, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	rel, err := frpc.LatestRelease(ctx, s.st.Settings().MirrorPrefix)
	s.lastCheck = time.Now()
	if err != nil {
		s.lastErr = err.Error()
		return nil, err
	}
	s.lastErr = ""
	s.lastLatest = rel
	return rel, nil
}

func (s *Server) handleUpgradeCheck(w http.ResponseWriter, r *http.Request) {
	force := r.URL.Query().Get("force") == "1"
	rel, err := s.checkLatest(force)
	current := s.mgr.BinaryVersion()
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": false, "error": err.Error(), "current": current,
		})
		return
	}
	latest := strings.TrimPrefix(rel.Version, "v")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"current":     current,
		"latest":      latest,
		"publishedAt": rel.PublishedAt,
		"hasUpdate":   current != latest && latest != "",
		"notes":       rel.Notes,
	})
}

func (s *Server) handleUpgrade(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version string `json:"version"`
	}
	_ = decode(r, &body)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	ver, err := s.mgr.Upgrade(ctx, strings.TrimSpace(body.Version))
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": ver})
}

// handleNodeProbe scans listening ports on this host and fingerprints them.
func (s *Server) handleNodeProbe(w http.ResponseWriter, r *http.Request) {
	n, ok := s.loadNode(w, r)
	if !ok {
		return
	}
	exclude := map[int]bool{}
	panelPort := 7400
	if v := os.Getenv("PANEL_PORT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			panelPort = p
		}
	}
	exclude[panelPort] = true
	for _, x := range s.st.Nodes() {
		if x.AdminPort > 0 {
			exclude[x.AdminPort] = true
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	services := probe.Scan(ctx, exclude)

	used := map[int]string{}
	for _, p := range n.Proxies {
		used[p.LocalPort] = p.Name
	}
	for i := range services {
		if name, ok := used[services[i].Port]; ok {
			services[i].AlreadyProxied = true
			services[i].ProxyName = name
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"services": services})
}
