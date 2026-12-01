package frpc

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ikun5200/fnos-frpc/internal/store"
)

// RenderConfig produces the frpc.toml for a node.
func RenderConfig(n store.Node, s store.Settings) string {
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	q := func(v string) string { return strconv.Quote(v) }

	w("serverAddr = %s", q(n.ServerAddr))
	w("serverPort = %d", n.ServerPort)
	if n.User != "" {
		w("user = %s", q(n.User))
	}
	w("loginFailExit = false")
	w("")

	switch n.AuthMethod {
	case "token":
		w("auth.method = \"token\"")
		w("auth.token = %s", q(n.Token))
	case "oidc":
		w("auth.method = \"oidc\"")
		w("auth.oidc.clientID = %s", q(n.OIDCClientID))
		w("auth.oidc.clientSecret = %s", q(n.OIDCClientSecret))
		if n.OIDCAudience != "" {
			w("auth.oidc.audience = %s", q(n.OIDCAudience))
		}
	default:
		// no auth
	}
	if n.AuthMethod != "none" {
		w("")
	}

	proto := n.Protocol
	if proto == "" {
		proto = "tcp"
	}
	w("transport.protocol = %s", q(proto))
	w("transport.tls.enable = %t", n.TLSEnable)
	if n.TLSServerName != "" {
		w("transport.tls.serverName = %s", q(n.TLSServerName))
	}
	if n.PoolCount > 0 {
		w("transport.poolCount = %d", n.PoolCount)
	}
	w("transport.tcpMux = %t", n.TCPMux)
	if n.HeartbeatInterval > 0 {
		w("transport.heartbeatInterval = %d", n.HeartbeatInterval)
	}
	if n.HeartbeatTimeout > 0 {
		w("transport.heartbeatTimeout = %d", n.HeartbeatTimeout)
	}
	w("")

	w("log.level = %s", q(s.FrpcLogLevel))
	w("log.disablePrintColor = true")
	w("")

	if n.AdminPort > 0 {
		w("webServer.addr = \"127.0.0.1\"")
		w("webServer.port = %d", n.AdminPort)
		w("webServer.user = %s", q(n.AdminUser))
		w("webServer.password = %s", q(n.AdminPass))
		w("")
	}

	for _, p := range n.Proxies {
		if !p.Enabled {
			continue
		}
		name := strings.TrimSpace(p.Name)
		if name == "" {
			continue
		}
		w("[[proxies]]")
		w("name = %s", q(name))
		w("type = %s", q(p.Type))
		ip := p.LocalIP
		if ip == "" {
			ip = "127.0.0.1"
		}
		w("localIP = %s", q(ip))
		w("localPort = %d", p.LocalPort)

		if p.UseEncryption {
			w("transport.useEncryption = true")
		}
		if p.UseCompression {
			w("transport.useCompression = true")
		}

		if p.BandwidthLimit != "" {
			w("transport.bandwidthLimit = %s", q(p.BandwidthLimit))
			mode := p.BandwidthLimitMode
			if mode != "server" {
				mode = "client"
			}
			w("transport.bandwidthLimitMode = %s", q(mode))
		}

		switch p.Type {
		case "tcp", "udp":
			if p.RemotePort > 0 {
				w("remotePort = %d", p.RemotePort)
			}
			if p.HealthCheckType == "tcp" || p.HealthCheckType == "http" {
				w("healthCheck.type = %s", q(p.HealthCheckType))
				if p.HealthCheckType == "http" {
					path := p.HealthCheckPath
					if path == "" {
						path = "/"
					}
					w("healthCheck.path = %s", q(path))
				}
				iv, to, mf := p.HealthCheckInterval, p.HealthCheckTimeout, p.HealthCheckMaxFailed
				if iv <= 0 {
					iv = 10
				}
				if to <= 0 {
					to = 3
				}
				if mf <= 0 {
					mf = 3
				}
				w("healthCheck.intervalSeconds = %d", iv)
				w("healthCheck.timeoutSeconds = %d", to)
				w("healthCheck.maxFailed = %d", mf)
			}
		case "http", "https":
			if len(p.CustomDomains) > 0 {
				w("customDomains = %s", tomlStringArray(p.CustomDomains))
			}
			if p.Subdomain != "" {
				w("subdomain = %s", q(p.Subdomain))
			}
			if len(p.Locations) > 0 {
				w("locations = %s", tomlStringArray(p.Locations))
			}
			if p.HostHeaderRewrite != "" {
				w("hostHeaderRewrite = %s", q(p.HostHeaderRewrite))
			}
			if p.HTTPUser != "" {
				w("httpUser = %s", q(p.HTTPUser))
				w("httpPassword = %s", q(p.HTTPPassword))
			}
		}
		w("")
	}

	return b.String()
}

func tomlStringArray(v []string) string {
	parts := make([]string, 0, len(v))
	for _, s := range v {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		parts = append(parts, strconv.Quote(s))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// WriteConfig writes the generated config and returns its path.
func WriteConfig(dataDir string, n store.Node, s store.Settings) (string, error) {
	dir := filepath.Join(dataDir, "configs", n.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "frpc.toml")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(RenderConfig(n, s)), 0o600); err != nil {
		return "", err
	}
	return path, os.Rename(tmp, path)
}
