package store

import (
	"encoding/json"
	"time"
)

// Proxy is a single frpc proxy entry.
type Proxy struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Type       string `json:"type"` // tcp | udp | http | https
	Enabled    bool   `json:"enabled"`
	Note       string `json:"note"`
	LocalIP    string `json:"localIP"`
	LocalPort  int    `json:"localPort"`
	RemotePort int    `json:"remotePort"`

	// http / https
	CustomDomains     []string `json:"customDomains,omitempty"`
	Subdomain         string   `json:"subdomain,omitempty"`
	Locations         []string `json:"locations,omitempty"`
	HostHeaderRewrite string   `json:"hostHeaderRewrite,omitempty"`
	HTTPUser          string   `json:"httpUser,omitempty"`
	HTTPPassword      string   `json:"httpPassword,omitempty"`

	// 健康检查（tcp/udp，frp 原生）
	HealthCheckType      string `json:"healthCheckType,omitempty"` // "" | tcp | http
	HealthCheckPath      string `json:"healthCheckPath,omitempty"`
	HealthCheckInterval  int    `json:"healthCheckInterval,omitempty"`
	HealthCheckTimeout   int    `json:"healthCheckTimeout,omitempty"`
	HealthCheckMaxFailed int    `json:"healthCheckMaxFailed,omitempty"`

	// 限速与连接数
	BandwidthLimit     string `json:"bandwidthLimit,omitempty"`     // 如 2MB
	BandwidthLimitMode string `json:"bandwidthLimitMode,omitempty"` // client | server
	MaxConns           int    `json:"maxConns,omitempty"`           // 0 = 不限
	OnConnLimit        string `json:"onConnLimit,omitempty"`        // warn | disable

	// 部分服务商要求开启（frp 原生）
	UseEncryption  bool `json:"useEncryption,omitempty"`
	UseCompression bool `json:"useCompression,omitempty"`
}

// Node is one frps endpoint with its own frpc process.
type Node struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Note string `json:"note"`

	ServerAddr string `json:"serverAddr"`
	ServerPort int    `json:"serverPort"`
	User       string `json:"user,omitempty"`

	AuthMethod       string `json:"authMethod"` // token | oidc | none
	Token            string `json:"token"`
	OIDCClientID     string `json:"oidcClientID,omitempty"`
	OIDCClientSecret string `json:"oidcClientSecret,omitempty"`
	OIDCAudience     string `json:"oidcAudience,omitempty"`

	TLSEnable         bool   `json:"tlsEnable"`
	TLSServerName     string `json:"tlsServerName,omitempty"`
	Protocol          string `json:"protocol"` // tcp | kcp | quic | websocket
	PoolCount         int    `json:"poolCount"`
	TCPMux            bool   `json:"tcpMux"`
	HeartbeatInterval int    `json:"heartbeatInterval"`
	HeartbeatTimeout  int    `json:"heartbeatTimeout"`

	Enabled   bool `json:"enabled"`   // desired running state
	AutoStart bool `json:"autoStart"` // start on panel boot

	AdminPort int    `json:"adminPort"`
	AdminUser string `json:"adminUser"`
	AdminPass string `json:"adminPass"`

	// Optional frps dashboard (for traffic stats)
	DashURL  string `json:"dashURL,omitempty"`
	DashUser string `json:"dashUser,omitempty"`
	DashPass string `json:"dashPass,omitempty"`

	Proxies   []Proxy   `json:"proxies"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ProxyByID returns a copy of the proxy with the given id.
func (n Node) ProxyByID(id string) (Proxy, bool) {
	for _, p := range n.Proxies {
		if p.ID == id {
			return p, true
		}
	}
	return Proxy{}, false
}

// Settings holds panel-wide configuration.
type Settings struct {
	SiteName string `json:"siteName"`
	Theme    string `json:"theme"` // auto | light | dark

	SessionHours     int      `json:"sessionHours"`
	LoginMaxFail     int      `json:"loginMaxFail"`
	LoginLockMinutes int      `json:"loginLockMinutes"`
	AllowedCIDRs     []string `json:"allowedCIDRs"`

	// Logs
	LogRetentionDays int    `json:"logRetentionDays"` // panel events + kept frpc logs
	FrpcLogLevel     string `json:"frpcLogLevel"`     // trace|debug|info|warn|error
	FrpcLogMaxMB     int    `json:"frpcLogMaxMB"`     // per-node rotation threshold

	// Runtime
	PollIntervalSec   int  `json:"pollIntervalSec"`
	Watchdog          bool `json:"watchdog"`
	RestartBackoffSec int  `json:"restartBackoffSec"`
	RestartMaxRetries int  `json:"restartMaxRetries"`
	StopTimeoutSec    int  `json:"stopTimeoutSec"`
	AutoStartAll      bool `json:"autoStartAll"`

	// Data
	HistoryKeep   int    `json:"historyKeep"`
	AdminPortBase int    `json:"adminPortBase"`
	MirrorPrefix  string `json:"mirrorPrefix"`
	CheckUpdate   bool   `json:"checkUpdate"`

	PasswordHash string `json:"passwordHash"`
}

// Snapshot is the whole persisted state.
type Snapshot struct {
	Version  int      `json:"version"`
	Settings Settings `json:"settings"`
	Nodes    []Node   `json:"nodes"`
}

func DefaultSettings() Settings {
	return Settings{
		SiteName:          "frpc 控制台",
		Theme:             "auto",
		SessionHours:      72,
		LoginMaxFail:      5,
		LoginLockMinutes:  10,
		AllowedCIDRs:      nil,
		LogRetentionDays:  7,
		FrpcLogLevel:      "info",
		FrpcLogMaxMB:      10,
		PollIntervalSec:   5,
		Watchdog:          true,
		RestartBackoffSec: 5,
		RestartMaxRetries: 0, // 0 = unlimited
		StopTimeoutSec:    5,
		AutoStartAll:      true,
		HistoryKeep:       20,
		AdminPortBase:     7410,
		MirrorPrefix:      "https://ghfast.top/",
		CheckUpdate:       true,
	}
}

func DefaultNode() Node {
	return Node{
		AuthMethod:        "token",
		Protocol:          "tcp",
		PoolCount:         0,
		TCPMux:            true,
		HeartbeatInterval: 30,
		HeartbeatTimeout:  90,
		Enabled:           false,
		AutoStart:         true,
		AdminUser:         "panel",
		TLSEnable:         true,
	}
}

// withDefaults fills zero values from DefaultSettings, keeping explicit values.
func withDefaults(v Settings) Settings {
	d := DefaultSettings()
	if v.SiteName == "" {
		v.SiteName = d.SiteName
	}
	switch v.Theme {
	case "auto", "light", "dark":
	default:
		v.Theme = d.Theme
	}
	if v.SessionHours <= 0 {
		v.SessionHours = d.SessionHours
	}
	if v.LoginMaxFail <= 0 {
		v.LoginMaxFail = d.LoginMaxFail
	}
	if v.LoginLockMinutes <= 0 {
		v.LoginLockMinutes = d.LoginLockMinutes
	}
	if v.LogRetentionDays <= 0 {
		v.LogRetentionDays = d.LogRetentionDays
	}
	switch v.FrpcLogLevel {
	case "trace", "debug", "info", "warn", "error":
	default:
		v.FrpcLogLevel = d.FrpcLogLevel
	}
	if v.FrpcLogMaxMB <= 0 {
		v.FrpcLogMaxMB = d.FrpcLogMaxMB
	}
	if v.PollIntervalSec <= 0 {
		v.PollIntervalSec = d.PollIntervalSec
	}
	if v.RestartBackoffSec <= 0 {
		v.RestartBackoffSec = d.RestartBackoffSec
	}
	if v.StopTimeoutSec <= 0 {
		v.StopTimeoutSec = d.StopTimeoutSec
	}
	if v.HistoryKeep <= 0 {
		v.HistoryKeep = d.HistoryKeep
	}
	if v.AdminPortBase <= 0 {
		v.AdminPortBase = d.AdminPortBase
	}
	return v
}

// UnmarshalJSON applies sane defaults before decoding so API callers that omit
// fields (notably the booleans) do not end up with TLS/mux silently disabled.
func (n *Node) UnmarshalJSON(b []byte) error {
	type alias Node
	def := DefaultNode()
	*n = Node(def)
	return json.Unmarshal(b, (*alias)(n))
}
