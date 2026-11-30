package api

import (
	"bytes"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/ikun5200/fnos-frpc/internal/frpc"
	"github.com/ikun5200/fnos-frpc/internal/store"
)

// Server is the panel HTTP server.
type Server struct {
	st       *store.Store
	mgr      *frpc.Manager
	webFS    fs.FS
	version  string
	sessions *sessionStore
	limiter  *loginLimiter
	boot     time.Time

	updateMu   chan struct{}
	lastCheck  time.Time
	lastLatest *frpc.Release
	lastErr    string
}

// New builds the server.
func New(st *store.Store, mgr *frpc.Manager, webFS fs.FS, version string) *Server {
	s := &Server{
		st: st, mgr: mgr, webFS: webFS, version: version,
		sessions: newSessionStore(),
		limiter:  newLoginLimiter(),
		boot:     time.Now(),
		updateMu: make(chan struct{}, 1),
	}
	s.updateMu <- struct{}{}
	return s
}

// Handler returns the HTTP handler with middleware applied.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("POST /api/login", s.handleLogin)
	mux.HandleFunc("POST /api/logout", s.handleLogout)
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/session", s.handleSession)

	mux.HandleFunc("GET /api/state", s.need(s.handleState))
	mux.HandleFunc("GET /api/system", s.need(s.handleSystem))
	mux.HandleFunc("GET /api/events", s.need(s.handleEvents))

	mux.HandleFunc("POST /api/nodes", s.need(s.handleNodeCreate))
	mux.HandleFunc("PUT /api/nodes/{id}", s.need(s.handleNodeUpdate))
	mux.HandleFunc("DELETE /api/nodes/{id}", s.need(s.handleNodeDelete))
	mux.HandleFunc("POST /api/nodes/{id}/start", s.need(s.handleNodeStart))
	mux.HandleFunc("POST /api/nodes/{id}/stop", s.need(s.handleNodeStop))
	mux.HandleFunc("POST /api/nodes/{id}/restart", s.need(s.handleNodeRestart))
	mux.HandleFunc("POST /api/nodes/{id}/reload", s.need(s.handleNodeReload))
	mux.HandleFunc("GET /api/nodes/{id}/config", s.need(s.handleNodeConfig))
	mux.HandleFunc("GET /api/nodes/{id}/probe", s.need(s.handleNodeProbe))

	mux.HandleFunc("POST /api/nodes/{id}/proxies", s.need(s.handleProxyCreate))
	mux.HandleFunc("PUT /api/nodes/{id}/proxies/{pid}", s.need(s.handleProxyUpdate))
	mux.HandleFunc("DELETE /api/nodes/{id}/proxies/{pid}", s.need(s.handleProxyDelete))
	mux.HandleFunc("POST /api/nodes/{id}/proxies/{pid}/toggle", s.need(s.handleProxyToggle))

	mux.HandleFunc("GET /api/logs", s.need(s.handleLogs))
	mux.HandleFunc("GET /api/logs/stream", s.need(s.handleLogStream))
	mux.HandleFunc("POST /api/logs/clear", s.need(s.handleLogClear))
	mux.HandleFunc("GET /api/logs/download", s.need(s.handleLogDownload))

	mux.HandleFunc("GET /api/settings", s.need(s.handleSettingsGet))
	mux.HandleFunc("PUT /api/settings", s.need(s.handleSettingsPut))
	mux.HandleFunc("POST /api/password", s.need(s.handlePassword))

	mux.HandleFunc("GET /api/history", s.need(s.handleHistoryList))
	mux.HandleFunc("POST /api/history", s.need(s.handleHistorySave))
	mux.HandleFunc("GET /api/history/{id}", s.need(s.handleHistoryGet))
	mux.HandleFunc("POST /api/history/{id}/restore", s.need(s.handleHistoryRestore))
	mux.HandleFunc("DELETE /api/history/{id}", s.need(s.handleHistoryDelete))

	mux.HandleFunc("GET /api/export", s.need(s.handleExport))
	mux.HandleFunc("POST /api/import", s.need(s.handleImport))

	mux.HandleFunc("POST /api/test/tcp", s.need(s.handleTestTCP))
	mux.HandleFunc("GET /api/upgrade/check", s.need(s.handleUpgradeCheck))
	mux.HandleFunc("POST /api/upgrade", s.need(s.handleUpgrade))

	mux.Handle("/", s.staticHandler())

	return s.middleware(mux)
}

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic: %v", rec)
				writeErr(w, http.StatusInternalServerError, "服务内部错误")
			}
		}()
		if !s.ipAllowed(clientIP(r)) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

var contentTypes = map[string]string{
	".html":        "text/html; charset=utf-8",
	".css":         "text/css; charset=utf-8",
	".js":          "application/javascript; charset=utf-8",
	".svg":         "image/svg+xml",
	".png":         "image/png",
	".ico":         "image/x-icon",
	".json":        "application/json; charset=utf-8",
	".webmanifest": "application/manifest+json",
}

func (s *Server) staticHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		upath := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if upath == "" || upath == "." {
			upath = "index.html"
		}
		b, err := fs.ReadFile(s.webFS, upath)
		if err != nil {
			upath = "index.html"
			b, err = fs.ReadFile(s.webFS, "index.html")
			if err != nil {
				http.Error(w, "not found", http.StatusNotFound)
				return
			}
		}
		if upath == "index.html" {
			// Cache-bust assets per process start so an upgraded image never
			// serves stale JS/CSS to an open browser.
			tag := fmt.Sprintf("%s.%d", s.version, s.boot.Unix())
			b = bytes.ReplaceAll(b, []byte("{{VERSION}}"), []byte(tag))
			w.Header().Set("Cache-Control", "no-store")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		if ct, ok := contentTypes[path.Ext(upath)]; ok {
			w.Header().Set("Content-Type", ct)
		}
		w.Write(b)
	})
}
