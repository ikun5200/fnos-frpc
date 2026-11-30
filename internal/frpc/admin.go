package frpc

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ProxyStatus is the merged view of one proxy.
type ProxyStatus struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Status     string `json:"status"`
	Err        string `json:"err"`
	LocalAddr  string `json:"localAddr"`
	RemoteAddr string `json:"remoteAddr"`
	CurConns   int    `json:"curConns"`
	TodayIn    int64  `json:"todayIn"`
	TodayOut   int64  `json:"todayOut"`
}

type adminClient struct {
	base string
	user string
	pass string
	hc   *http.Client
}

func newAdminClient(port int, user, pass string) *adminClient {
	return &adminClient{
		base: fmt.Sprintf("http://127.0.0.1:%d", port),
		user: user,
		pass: pass,
		hc:   &http.Client{Timeout: 3 * time.Second},
	}
}

func (c *adminClient) do(ctx context.Context, method, path string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, nil)
	if err != nil {
		return nil, 0, err
	}
	if c.user != "" {
		req.SetBasicAuth(c.user, c.pass)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return b, resp.StatusCode, err
}

type rawProxy struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Status     string `json:"status"`
	Err        string `json:"err"`
	LocalAddr  string `json:"local_addr"`
	RemoteAddr string `json:"remote_addr"`
}

// Status fetches /api/status from the frpc admin server.
func (c *adminClient) Status(ctx context.Context) ([]ProxyStatus, error) {
	b, code, err := c.do(ctx, http.MethodGet, "/api/status")
	if err != nil {
		return nil, err
	}
	if code != http.StatusOK {
		return nil, fmt.Errorf("admin api %d", code)
	}
	var raw map[string][]rawProxy
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, err
	}
	out := []ProxyStatus{}
	for typ, list := range raw {
		for _, p := range list {
			out = append(out, ProxyStatus{
				Name: p.Name, Type: typ, Status: p.Status, Err: p.Err,
				LocalAddr: p.LocalAddr, RemoteAddr: p.RemoteAddr,
			})
		}
	}
	return out, nil
}

// Reload asks frpc to reload its config file.
func (c *adminClient) Reload(ctx context.Context) error {
	b, code, err := c.do(ctx, http.MethodGet, "/api/reload")
	if err != nil {
		return err
	}
	if code == http.StatusMethodNotAllowed {
		b, code, err = c.do(ctx, http.MethodPut, "/api/reload")
		if err != nil {
			return err
		}
	}
	if code != http.StatusOK {
		return fmt.Errorf("reload %d: %s", code, strings.TrimSpace(string(b)))
	}
	return nil
}

// Healthy reports whether the admin endpoint answers.
func (c *adminClient) Healthy(ctx context.Context) bool {
	_, code, err := c.do(ctx, http.MethodGet, "/healthz")
	return err == nil && code == http.StatusOK
}

// ConfigText returns the config frpc currently runs with.
func (c *adminClient) ConfigText(ctx context.Context) (string, error) {
	b, code, err := c.do(ctx, http.MethodGet, "/api/config")
	if err != nil {
		return "", err
	}
	if code != http.StatusOK {
		return "", fmt.Errorf("config api %d", code)
	}
	return string(b), nil
}

// ---------- frps dashboard (optional, for traffic) ----------

type DashSummary struct {
	Proxies     map[string]ProxyStatus
	TotalIn     int64
	TotalOut    int64
	CurConns    int
	ClientCount int
	Version     string
}

type dashProxy struct {
	Name            string `json:"name"`
	Status          string `json:"status"`
	CurConns        int    `json:"curConns"`
	TodayTrafficIn  int64  `json:"todayTrafficIn"`
	TodayTrafficOut int64  `json:"todayTrafficOut"`
	LastStartTime   string `json:"lastStartTime"`
}

// FetchDash reads the frps dashboard API for traffic and connection counts.
func FetchDash(ctx context.Context, dashURL, user, pass string) (*DashSummary, error) {
	dashURL = strings.TrimRight(strings.TrimSpace(dashURL), "/")
	if dashURL == "" {
		return nil, fmt.Errorf("未配置 frps 面板")
	}
	if !strings.HasPrefix(dashURL, "http://") && !strings.HasPrefix(dashURL, "https://") {
		dashURL = "http://" + dashURL
	}
	if _, err := url.Parse(dashURL); err != nil {
		return nil, err
	}
	hc := &http.Client{Timeout: 3 * time.Second}
	summary := &DashSummary{Proxies: map[string]ProxyStatus{}}
	get := func(path string, out any) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, dashURL+path, nil)
		if err != nil {
			return err
		}
		if user != "" {
			req.SetBasicAuth(user, pass)
		}
		resp, err := hc.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("dashboard %s: %d", path, resp.StatusCode)
		}
		return json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(out)
	}

	var info struct {
		Version      string `json:"version"`
		TotalIn      int64  `json:"totalTrafficIn"`
		TotalOut     int64  `json:"totalTrafficOut"`
		CurConns     int    `json:"curConns"`
		ClientCounts int    `json:"clientCounts"`
	}
	if err := get("/api/serverinfo", &info); err != nil {
		return nil, err
	}
	summary.Version = info.Version
	summary.TotalIn, summary.TotalOut = info.TotalIn, info.TotalOut
	summary.CurConns, summary.ClientCount = info.CurConns, info.ClientCounts

	for _, typ := range []string{"tcp", "udp", "http", "https"} {
		var body struct {
			Proxies []dashProxy `json:"proxies"`
		}
		if err := get("/api/proxy/"+typ, &body); err != nil {
			continue
		}
		for _, p := range body.Proxies {
			summary.Proxies[p.Name] = ProxyStatus{
				Name: p.Name, Type: typ, Status: p.Status,
				CurConns: p.CurConns, TodayIn: p.TodayTrafficIn, TodayOut: p.TodayTrafficOut,
			}
		}
	}
	return summary, nil
}

// TCPSpeaker checks whether host:port is reachable from the panel.
func TCPSpeaker(ctx context.Context, addr string, timeout time.Duration) error {
	d := net.Dialer{Timeout: timeout}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	return conn.Close()
}
