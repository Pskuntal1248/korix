//go:build linux

package capacity

import (
	"os"
	"runtime"
	"strconv"
	"strings"
)

// ProbeHost reads Linux host capacity from /proc and statfs. Unreadable
// values stay unknown (-1); they are never defaulted to a pass.
func ProbeHost() Host {
	h := Host{MemoryTotalMiB: -1, MemoryAvailableMiB: -1, CPUs: runtime.NumCPU(), OS: "linux"}
	if b, err := os.ReadFile("/proc/meminfo"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			f := strings.Fields(line)
			if len(f) < 2 {
				continue
			}
			kb, err := strconv.ParseInt(f[1], 10, 64)
			if err != nil {
				continue
			}
			switch strings.TrimSuffix(f[0], ":") {
			case "MemTotal":
				h.MemoryTotalMiB = kb / 1024
			case "MemAvailable":
				h.MemoryAvailableMiB = kb / 1024
			}
		}
	}
	return h
}
