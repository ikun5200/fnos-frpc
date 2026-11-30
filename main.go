package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/ikun5200/fnos-frpc/internal/api"
	"github.com/ikun5200/fnos-frpc/internal/frpc"
	"github.com/ikun5200/fnos-frpc/internal/store"
	"github.com/ikun5200/fnos-frpc/web"
)

var version = "1.0.0"

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func main() {
	log.SetFlags(log.LstdFlags)

	dataDir, err := filepath.Abs(env("FRPC_DATA", "./data"))
	if err != nil {
		log.Fatalf("数据目录无效: %v", err)
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		log.Fatalf("无法创建数据目录 %s: %v", dataDir, err)
	}
	port := env("PANEL_PORT", "7400")
	password := os.Getenv("PANEL_PASSWORD")

	st, err := store.Open(dataDir, password)
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}
	st.LoadEvents()

	logs := frpc.NewLogs()
	mgr := frpc.NewManager(st, logs)
	srv := api.New(st, mgr, web.FS, version)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go mgr.Loop(ctx)
	mgr.StartAuto()

	// Periodic log cleanup.
	go func() {
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				cfg := st.Settings()
				freed, removed := st.Purge(cfg.LogRetentionDays)
				if removed > 0 {
					log.Printf("清理过期日志: %d 个文件, %.1f MB", removed, float64(freed)/(1<<20))
				}
			}
		}
	}()

	httpSrv := &http.Server{
		Addr:              ":" + port,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		log.Printf("fnos-frpc %s 启动", version)
		log.Printf("数据目录: %s", dataDir)
		log.Printf("frpc 二进制: %s (%s)", mgr.BinPath(), mgr.BinaryVersion())
		if st.InitPassword != "" {
			log.Printf("首次启动，已生成登录密码: %s（同时写入 %s）", st.InitPassword, filepath.Join(dataDir, "initial-password.txt"))
		}
		for _, ip := range localIPs() {
			log.Printf("面板地址: http://%s:%s", ip, port)
		}
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("监听失败: %v", err)
		}
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	fmt.Println()
	log.Println("正在退出，停止所有 frpc 进程…")
	cancel()
	mgr.Shutdown()
	shutdownCtx, done := context.WithTimeout(context.Background(), 10*time.Second)
	defer done()
	_ = httpSrv.Shutdown(shutdownCtx)
	log.Println("已退出")
}

func localIPs() []string {
	var out []string
	ifaces, err := net.Interfaces()
	if err != nil {
		return []string{"127.0.0.1"}
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		name := iface.Name
		// Skip container/bridge/VPN plumbing; keep real LAN and tunnel links.
		if strings.HasPrefix(name, "docker") || strings.HasPrefix(name, "veth") ||
			strings.HasPrefix(name, "br-") || strings.HasPrefix(name, "virbr") ||
			strings.HasPrefix(name, "dummy") {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			if v4 := ipnet.IP.To4(); v4 != nil {
				out = append(out, v4.String())
			}
		}
	}
	if len(out) == 0 {
		out = append(out, "127.0.0.1")
	}
	return out
}
