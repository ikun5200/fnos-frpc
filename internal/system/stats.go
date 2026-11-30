package system

import (
	"bufio"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Stats is a snapshot of the host (or container) resources.
type Stats struct {
	Hostname   string  `json:"hostname"`
	Platform   string  `json:"platform"`
	Kernel     string  `json:"kernel"`
	Arch       string  `json:"arch"`
	UptimeSec  int64   `json:"uptimeSec"`
	Load1      float64 `json:"load1"`
	Load5      float64 `json:"load5"`
	Load15     float64 `json:"load15"`
	CPUPercent float64 `json:"cpuPercent"`
	CPUCores   int     `json:"cpuCores"`

	MemTotal     uint64 `json:"memTotal"`
	MemUsed      uint64 `json:"memUsed"`
	MemAvailable uint64 `json:"memAvailable"`
	SwapTotal    uint64 `json:"swapTotal"`
	SwapUsed     uint64 `json:"swapUsed"`

	NetRxBytes int64   `json:"netRxBytes"`
	NetTxBytes int64   `json:"netTxBytes"`
	NetRxRate  float64 `json:"netRxRate"`
	NetTxRate  float64 `json:"netTxRate"`

	DiskTotal uint64 `json:"diskTotal"`
	DiskUsed  uint64 `json:"diskUsed"`

	Time time.Time `json:"time"`
}

var (
	mu       sync.Mutex
	prevCPU  cpuTick
	prevNet  netTick
	hasPrev  bool
	prevTime time.Time
)

type cpuTick struct{ idle, total uint64 }
type netTick struct{ rx, tx int64 }

// Read samples the system.
func Read(dataDir string) Stats {
	mu.Lock()
	defer mu.Unlock()

	// First call has no baseline: take a short sample so the UI does not
	// flash 0% CPU until the next poll.
	if !hasPrev {
		prevCPU = readCPU()
		prevNet = readNet()
		prevTime = time.Now()
		time.Sleep(250 * time.Millisecond)
		hasPrev = true
	}

	now := time.Now()
	st := Stats{Time: now, Platform: platform(), Arch: archName()}
	st.Hostname, _ = os.Hostname()
	st.Kernel = unameRelease()

	cpu := readCPU()
	if hasPrev && cpu.total > prevCPU.total {
		dt := float64(cpu.total - prevCPU.total)
		di := float64(cpu.idle - prevCPU.idle)
		st.CPUPercent = (1 - di/dt) * 100
		if st.CPUPercent < 0 {
			st.CPUPercent = 0
		}
		if st.CPUPercent > 100 {
			st.CPUPercent = 100
		}
	}
	st.CPUCores = readCPUCores()
	prevCPU = cpu

	readMem(&st)
	readLoad(&st)
	if v, ok := readUptime(); ok {
		st.UptimeSec = v
	}

	net := readNet()
	st.NetRxBytes, st.NetTxBytes = net.rx, net.tx
	if hasPrev && now.After(prevTime) {
		secs := now.Sub(prevTime).Seconds()
		if secs > 0.2 {
			st.NetRxRate = float64(net.rx-prevNet.rx) / secs
			st.NetTxRate = float64(net.tx-prevNet.tx) / secs
			if st.NetRxRate < 0 {
				st.NetRxRate = 0
			}
			if st.NetTxRate < 0 {
				st.NetTxRate = 0
			}
		}
	}
	prevNet = net
	prevTime = now
	hasPrev = true

	if total, free, ok := diskUsage(dataDir); ok {
		st.DiskTotal = total
		st.DiskUsed = total - free
	}
	return st
}

func platform() string {
	switch {
	case fileExists("/etc/fnos-release"), fileExists("/usr/trim"):
		return "fnOS"
	case fileExists("/etc/openwrt_release"):
		return "OpenWrt"
	case fileExists("/etc/debian_version"):
		return "Debian"
	}
	return "Linux"
}

func archName() string {
	switch runtime.GOARCH {
	case "amd64":
		return "x86_64"
	case "arm64":
		return "arm64"
	case "arm":
		return "armv7"
	}
	return runtime.GOARCH
}

func arch() string { return runtime.GOARCH }

func unameRelease() string {
	if b, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		return strings.TrimSpace(string(b))
	}
	return runtime.GOOS
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func readCPU() cpuTick {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return cpuTick{}
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		return cpuTick{}
	}
	fields := strings.Fields(sc.Text())
	if len(fields) < 5 || fields[0] != "cpu" {
		return cpuTick{}
	}
	var t cpuTick
	for i, f := range fields[1:] {
		v, _ := strconv.ParseUint(f, 10, 64)
		if i == 3 || i == 4 { // idle + iowait
			t.idle += v
		}
		t.total += v
	}
	return t
}

func readCPUCores() int {
	b, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return 0
	}
	return strings.Count(string(b), "processor\t")
}

func readMem(st *Stats) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return
	}
	defer f.Close()
	vals := map[string]uint64{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		parts := strings.Fields(sc.Text())
		if len(parts) < 2 {
			continue
		}
		v, _ := strconv.ParseUint(parts[1], 10, 64)
		vals[strings.TrimSuffix(parts[0], ":")] = v * 1024
	}
	st.MemTotal = vals["MemTotal"]
	st.MemAvailable = vals["MemAvailable"]
	if st.MemTotal > st.MemAvailable {
		st.MemUsed = st.MemTotal - st.MemAvailable
	}
	st.SwapTotal = vals["SwapTotal"]
	st.SwapUsed = st.SwapTotal - vals["SwapFree"]
}

func readLoad(st *Stats) {
	b, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return
	}
	parts := strings.Fields(string(b))
	if len(parts) >= 3 {
		st.Load1, _ = strconv.ParseFloat(parts[0], 64)
		st.Load5, _ = strconv.ParseFloat(parts[1], 64)
		st.Load15, _ = strconv.ParseFloat(parts[2], 64)
	}
}

func readUptime() (int64, bool) {
	b, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0, false
	}
	parts := strings.Fields(string(b))
	if len(parts) == 0 {
		return 0, false
	}
	v, err := strconv.ParseFloat(parts[0], 64)
	return int64(v), err == nil
}

func readNet() netTick {
	f, err := os.Open("/proc/net/dev")
	if err != nil {
		return netTick{}
	}
	defer f.Close()
	var t netTick
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		idx := strings.Index(line, ":")
		if idx < 0 {
			continue
		}
		name := strings.TrimSpace(line[:idx])
		if name == "lo" || strings.HasPrefix(name, "veth") || strings.HasPrefix(name, "docker") || strings.HasPrefix(name, "br-") {
			continue
		}
		fields := strings.Fields(line[idx+1:])
		if len(fields) < 9 {
			continue
		}
		rx, _ := strconv.ParseInt(fields[0], 10, 64)
		tx, _ := strconv.ParseInt(fields[8], 10, 64)
		t.rx += rx
		t.tx += tx
	}
	return t
}

func diskUsage(path string) (uint64, uint64, bool) {
	var fs syscall.Statfs_t
	if err := syscall.Statfs(path, &fs); err != nil {
		return 0, 0, false
	}
	bs := uint64(fs.Bsize)
	return fs.Blocks * bs, fs.Bavail * bs, true
}
