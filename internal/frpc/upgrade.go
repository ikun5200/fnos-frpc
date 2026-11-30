package frpc

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Release describes an frp release on GitHub.
type Release struct {
	Version     string `json:"version"`
	PublishedAt string `json:"publishedAt"`
	Notes       string `json:"notes"`
	Current     string `json:"current"`
}

type ghRelease struct {
	TagName     string `json:"tag_name"`
	PublishedAt string `json:"published_at"`
	Body        string `json:"body"`
}

func mirrorURL(prefix, url string) string {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return url
	}
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	return prefix + url
}

// LatestRelease queries the newest frp version.
func LatestRelease(ctx context.Context, mirror string) (*Release, error) {
	direct := "https://api.github.com/repos/fatedier/frp/releases/latest"
	urls := []string{direct}
	if strings.TrimSpace(mirror) != "" {
		urls = append(urls, mirrorURL(mirror, direct))
	}
	var lastErr error
	var latest *Release
	for _, url := range urls {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("User-Agent", "fnos-frpc-panel")
		resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		func() {
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				lastErr = fmt.Errorf("GitHub 返回 %d", resp.StatusCode)
				if resp.StatusCode == http.StatusForbidden {
					lastErr = fmt.Errorf("GitHub 接口返回 403（可能限流），可手动填写版本号升级")
				}
				return
			}
			var g ghRelease
			if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&g); err != nil {
				lastErr = err
				return
			}
			lastErr = nil
			latest = &Release{Version: g.TagName, PublishedAt: g.PublishedAt, Notes: g.Body}
		}()
		if lastErr == nil && latest != nil {
			return latest, nil
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("无法获取最新版本")
	}
	return nil, lastErr
}

// Upgrade downloads the requested frp version (empty = latest) and swaps the binary.
func (m *Manager) Upgrade(ctx context.Context, version string) (string, error) {
	// Serialise upgrades, but never hold the state mutex while downloading:
	// the panel must stay responsive during the download.
	m.upgradeMu.Lock()
	defer m.upgradeMu.Unlock()

	s := m.st.Settings()
	if version == "" {
		rel, err := LatestRelease(ctx, s.MirrorPrefix)
		if err != nil {
			return "", fmt.Errorf("查询最新版本失败: %w", err)
		}
		version = rel.Version
	}
	ver := strings.TrimPrefix(strings.TrimSpace(version), "v")
	if ver == "" {
		return "", fmt.Errorf("版本号为空")
	}
	arch := runtime.GOARCH
	file := fmt.Sprintf("frp_%s_linux_%s.tar.gz", ver, arch)
	url := mirrorURL(s.MirrorPrefix, fmt.Sprintf("https://github.com/fatedier/frp/releases/download/v%s/%s", ver, file))

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("User-Agent", "fnos-frpc-panel")
	resp, err := (&http.Client{Timeout: 180 * time.Second}).Do(req)
	if err != nil {
		return "", fmt.Errorf("下载失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("下载失败: HTTP %d", resp.StatusCode)
	}
	gz, err := gzip.NewReader(resp.Body)
	if err != nil {
		return "", fmt.Errorf("解压失败: %w", err)
	}
	defer gz.Close()

	tmpDir := filepath.Join(m.st.Dir(), "bin", "tmp")
	os.RemoveAll(tmpDir)
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		return "", err
	}
	tr := tar.NewReader(gz)
	var extracted string
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("解压失败: %w", err)
		}
		base := filepath.Base(hdr.Name)
		if base != "frpc" || hdr.Typeflag != tar.TypeReg {
			continue
		}
		dst := filepath.Join(tmpDir, "frpc")
		f, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			return "", err
		}
		if _, err := io.Copy(f, io.LimitReader(tr, 200<<20)); err != nil {
			f.Close()
			return "", err
		}
		f.Close()
		extracted = dst
		break
	}
	if extracted == "" {
		return "", fmt.Errorf("压缩包内未找到 frpc")
	}

	// Verify the downloaded binary before swapping it in.
	out, err := execCommand(ctx, extracted, "-v")
	if err != nil {
		os.RemoveAll(tmpDir)
		return "", fmt.Errorf("新版本校验失败: %w", err)
	}
	newVer := strings.TrimSpace(out)

	target := filepath.Join(m.st.Dir(), "bin", "frpc")
	if err := os.Rename(extracted, target); err != nil {
		// Cross-device or busy: copy instead.
		if err := copyFile(extracted, target); err != nil {
			return "", err
		}
	}
	os.RemoveAll(tmpDir)
	_ = os.WriteFile(filepath.Join(m.st.Dir(), "bin", "VERSION"), []byte(newVer+"\n"), 0o644)

	m.mu.Lock()
	m.binPath = target
	var restart []string
	for id, inst := range m.insts {
		if inst.desired {
			restart = append(restart, id)
		}
	}
	m.mu.Unlock()

	// Restart running nodes so they pick up the new binary.
	for _, id := range restart {
		go func(id string) {
			_ = m.Restart(id)
		}(id)
	}
	m.st.AddEvent("info", fmt.Sprintf("frpc 已升级到 %s", newVer))
	return newVer, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".new"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

func execCommand(ctx context.Context, bin string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, bin, args...).Output()
	return string(out), err
}
