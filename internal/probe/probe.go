package probe

import (
	"context"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Service is one listening service discovered on the NAS itself.
type Service struct {
	Port           int    `json:"port"`
	Addr           string `json:"addr"`
	Protocol       string `json:"protocol"` // http | https | ssh | tcp
	Service        string `json:"service"`  // 人类可读的服务名
	Title          string `json:"title,omitempty"`
	Server         string `json:"server,omitempty"`
	Banner         string `json:"banner,omitempty"`
	CertCN         string `json:"certCN,omitempty"`
	CertDays       int    `json:"certDays,omitempty"`
	SuggestName    string `json:"suggestName"`
	SuggestRemote  int    `json:"suggestRemotePort,omitempty"`
	AlreadyProxied bool   `json:"alreadyProxied"`
	ProxyName      string `json:"proxyName,omitempty"`
}

type listener struct {
	addr string
	port int
}

type known struct {
	label string
	slug  string
}

var portKnown = map[int]known{
	22:    {"SSH", "ssh"},
	21:    {"FTP", "ftp"},
	80:    {"Web 网站", "web"},
	443:   {"HTTPS 网站", "web"},
	139:   {"SMB 文件共享", "smb"},
	445:   {"SMB 文件共享", "smb"},
	2049:  {"NFS 文件共享", "nfs"},
	3000:  {"Web 应用", "web"},
	3306:  {"MySQL", "mysql"},
	3389:  {"远程桌面 RDP", "rdp"},
	5000:  {"Web 应用", "web"},
	5244:  {"AList", "alist"},
	5432:  {"PostgreSQL", "postgres"},
	5666:  {"飞牛 fnOS", "fnos"},
	6379:  {"Redis", "redis"},
	7000:  {"frps", "frps"},
	8000:  {"Web 应用", "web"},
	8080:  {"Web 应用", "web"},
	8096:  {"Jellyfin / Emby", "media"},
	8384:  {"Syncthing", "syncthing"},
	8443:  {"HTTPS 网站", "web"},
	9000:  {"Portainer", "portainer"},
	9090:  {"Web 应用", "web"},
	9091:  {"Transmission", "transmission"},
	2375:  {"Docker API", "docker"},
	27017: {"MongoDB", "mongo"},
	32400: {"Plex", "plex"},
}

var titleKnown = []struct {
	match string
	known
}{
	{"飞牛", known{"飞牛 fnOS", "fnos"}},
	{"fnos", known{"飞牛 fnOS", "fnos"}},
	{"fn os", known{"飞牛 fnOS", "fnos"}},
	{"jellyfin", known{"Jellyfin", "jellyfin"}},
	{"emby", known{"Emby", "emby"}},
	{"plex", known{"Plex", "plex"}},
	{"qbittorrent", known{"qBittorrent", "qbittorrent"}},
	{"transmission", known{"Transmission", "transmission"}},
	{"alist", known{"AList", "alist"}},
	{"portainer", known{"Portainer", "portainer"}},
	{"syncthing", known{"Syncthing", "syncthing"}},
	{"grafana", known{"Grafana", "grafana"}},
	{"home assistant", known{"Home Assistant", "hass"}},
	{"nextcloud", known{"Nextcloud", "nextcloud"}},
	{"immich", known{"Immich", "immich"}},
	{"openwrt", known{"OpenWrt", "openwrt"}},
	{"luci", known{"OpenWrt", "openwrt"}},
	{"gitea", known{"Gitea", "gitea"}},
	{"gitlab", known{"GitLab", "gitlab"}},
	{"wordpress", known{"WordPress", "wordpress"}},
	{"cloudreve", known{"Cloudreve", "cloudreve"}},
	{"kodbox", known{"可道云", "kodbox"}},
	{"vaultwarden", known{"Vaultwarden", "vaultwarden"}},
	{"nginx", known{"Nginx 网站", "web"}},
	{"apache", known{"Apache 网站", "web"}},
	{"caddy", known{"Caddy 网站", "web"}},
	{"docker registry", known{"Docker Registry", "registry"}},
}

var titleRe = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
var spaceRe = regexp.MustCompile(`\s+`)

// Scan probes every listening port on this host (or a curated list where
// /proc is unavailable) and fingerprints each one.
func Scan(ctx context.Context, exclude map[int]bool) []Service {
	ls := listeners()
	if len(ls) == 0 {
		for _, p := range []int{22, 80, 443, 445, 3306, 5244, 5666, 6379, 7000, 8000, 8080, 8096, 8384, 8443, 9000, 9091, 32400} {
			ls = append(ls, listener{addr: "127.0.0.1", port: p})
		}
	}
	var targets []listener
	for _, l := range ls {
		if exclude[l.port] {
			continue
		}
		targets = append(targets, l)
		if len(targets) >= 80 {
			break
		}
	}

	out := make([]Service, len(targets))
	sem := make(chan struct{}, 12)
	var wg sync.WaitGroup
	for i, l := range targets {
		wg.Add(1)
		go func(i int, l listener) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			out[i] = probeOne(ctx, l)
		}(i, l)
	}
	wg.Wait()

	services := out[:0]
	for _, s := range out {
		if s.Protocol != "" {
			services = append(services, s)
		}
	}
	sort.Slice(services, func(i, j int) bool { return services[i].Port < services[j].Port })
	return services
}

func listeners() []listener {
	seen := map[int]bool{}
	var out []listener
	for _, file := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		data, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		for i, line := range strings.Split(string(data), "\n") {
			if i == 0 || strings.TrimSpace(line) == "" {
				continue
			}
			f := strings.Fields(line)
			if len(f) < 4 || f[3] != "0A" { // 0A = LISTEN
				continue
			}
			idx := strings.LastIndex(f[1], ":")
			if idx < 0 {
				continue
			}
			ipHex, portHex := f[1][:idx], f[1][idx+1:]
			pv, err := strconv.ParseInt(portHex, 16, 32)
			if err != nil || pv <= 0 || pv > 65535 {
				continue
			}
			port := int(pv)
			if seen[port] {
				continue
			}
			addr := "127.0.0.1"
			if len(ipHex) == 8 {
				if b, err := hex.DecodeString(ipHex); err == nil && len(b) == 4 {
					ip := net.IPv4(b[3], b[2], b[1], b[0])
					if !ip.IsUnspecified() {
						addr = ip.String()
					}
				}
			} else {
				addr = "::1"
			}
			seen[port] = true
			out = append(out, listener{addr: addr, port: port})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].port < out[j].port })
	return out
}

func probeOne(ctx context.Context, l listener) Service {
	svc := Service{Port: l.port, Addr: l.addr}
	hostPort := net.JoinHostPort(l.addr, strconv.Itoa(l.port))

	d := net.Dialer{Timeout: 900 * time.Millisecond}
	conn, err := d.DialContext(ctx, "tcp", hostPort)
	if err != nil {
		return svc // not reachable from this container
	}
	conn.SetReadDeadline(time.Now().Add(180 * time.Millisecond))
	buf := make([]byte, 256)
	n, _ := conn.Read(buf)
	conn.Close()
	banner := strings.TrimSpace(string(buf[:n]))

	switch {
	case strings.HasPrefix(banner, "SSH-"):
		svc.Protocol = "ssh"
		svc.Banner = firstLine(banner, 80)
	case strings.HasPrefix(banner, "220 "):
		svc.Protocol, svc.Banner = "tcp", firstLine(banner, 80)
	}

	// HTTP first; fall back to HTTPS for TLS-only endpoints and for servers
	// that answer plain HTTP with "plain HTTP request was sent to HTTPS port".
	httpTitle, httpServer, httpOK := fetch(ctx, l.addr, l.port, false)
	plainTLS := strings.Contains(strings.ToLower(httpTitle), "plain http request")
	if httpOK && httpTitle != "" && !plainTLS {
		svc.Protocol = "http"
		svc.Title, svc.Server = httpTitle, httpServer
	} else if title, server, cn, days, ok := fetchTLS(ctx, l.addr, l.port); ok {
		svc.Protocol = "https"
		svc.Title, svc.Server = title, server
		svc.CertCN, svc.CertDays = cn, days
	} else if httpOK {
		svc.Protocol = "http"
		svc.Title, svc.Server = httpTitle, httpServer
	} else if svc.Protocol == "" {
		svc.Protocol = "tcp"
	}

	if svc.Protocol == "tcp" && svc.Banner == "" {
		svc.Banner = firstLine(banner, 60)
	}
	classify(&svc)
	return svc
}

func fetch(ctx context.Context, addr string, port int, useTLS bool) (title, server string, ok bool) {
	scheme := "http"
	if useTLS {
		scheme = "https"
	}
	u := fmt.Sprintf("%s://%s/", scheme, net.JoinHostPort(addr, strconv.Itoa(port)))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", "", false
	}
	req.Header.Set("User-Agent", "fnos-frpc-probe/1.0")
	client := &http.Client{
		Timeout: 1200 * time.Millisecond,
		Transport: &http.Transport{
			DisableKeepAlives: true,
			TLSClientConfig:   &tls.Config{InsecureSkipVerify: true},
			DialContext:       (&net.Dialer{Timeout: 900 * time.Millisecond}).DialContext,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			// 只跟随同一主机内的跳转，避免把本机探测变成对外请求。
			if len(via) >= 2 || req.URL.Hostname() != addr {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", false
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	t := extractTitle(string(body))
	return t, resp.Header.Get("Server"), true
}

func fetchTLS(ctx context.Context, addr string, port int) (title, server, cn string, days int, ok bool) {
	hostPort := net.JoinHostPort(addr, strconv.Itoa(port))
	d := net.Dialer{Timeout: 900 * time.Millisecond}
	raw, err := d.DialContext(ctx, "tcp", hostPort)
	if err != nil {
		return "", "", "", 0, false
	}
	tc := tls.Client(raw, &tls.Config{InsecureSkipVerify: true, ServerName: addr})
	tc.SetDeadline(time.Now().Add(1200 * time.Millisecond))
	if err := tc.HandshakeContext(ctx); err != nil {
		tc.Close()
		return "", "", "", 0, false
	}
	cs := tc.ConnectionState()
	tc.Close()
	if len(cs.PeerCertificates) > 0 {
		c := cs.PeerCertificates[0]
		cn = c.Subject.CommonName
		if cn == "" && len(c.DNSNames) > 0 {
			cn = c.DNSNames[0]
		}
		days = int(time.Until(c.NotAfter).Hours() / 24)
	}
	// TLS 握手成功已说明是 HTTPS；标题再单独尝试一次普通请求。
	t, s, _ := fetch(ctx, addr, port, true)
	return t, s, cn, days, true
}

func extractTitle(body string) string {
	m := titleRe.FindStringSubmatch(body)
	if len(m) < 2 {
		return ""
	}
	t := html.UnescapeString(m[1])
	t = strings.Join(spaceRe.Split(strings.TrimSpace(t), -1), " ")
	if len([]rune(t)) > 60 {
		t = string([]rune(t)[:60])
	}
	return strings.TrimSpace(t)
}

func firstLine(s string, max int) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSpace(s)
	if len([]rune(s)) > max {
		s = string([]rune(s)[:max])
	}
	return s
}

func classify(svc *Service) {
	// 1. 标题里能认出的产品名优先
	title := strings.ToLower(svc.Title)
	for _, k := range titleKnown {
		if strings.Contains(title, k.match) {
			svc.Service, svc.SuggestName = k.label, k.slug
			finalize(svc)
			return
		}
	}
	// 2. 有标题就先用标题，不要被 Server: nginx 抢走
	if svc.Title != "" {
		svc.Service, svc.SuggestName = svc.Title, "web"
		finalize(svc)
		return
	}
	// 3. 再看 Server / banner（nginx、OpenSSH 等）
	text := strings.ToLower(svc.Server + " " + svc.Banner)
	for _, k := range titleKnown {
		if strings.Contains(text, k.match) {
			svc.Service, svc.SuggestName = k.label, k.slug
			finalize(svc)
			return
		}
	}
	// 4. 端口映射，最后按协议兜底
	if k, ok := portKnown[svc.Port]; ok {
		svc.Service, svc.SuggestName = k.label, k.slug
	} else {
		switch svc.Protocol {
		case "ssh":
			svc.Service, svc.SuggestName = "SSH", "ssh"
		case "https":
			svc.Service, svc.SuggestName = "HTTPS 服务", "web"
		case "http":
			svc.Service, svc.SuggestName = "Web 服务", "web"
		default:
			svc.Service, svc.SuggestName = "TCP 服务", "tcp"
		}
	}
	finalize(svc)
}

func finalize(svc *Service) {
	slug := svc.SuggestName
	if slug == "" {
		slug = "port"
	}
	svc.SuggestName = fmt.Sprintf("%s-%d", slug, svc.Port)
	if svc.Port+10000 <= 65535 {
		svc.SuggestRemote = svc.Port + 10000
	}
}
