//go:build darwin

package capacity

import (
	"runtime"
	"syscall"
)

// ProbeHost reads macOS host capacity. Total memory comes from
// hw.memsize; "available" memory has no honest single sysctl equivalent
// (vm_stat pressure is not a capacity number), so it stays unknown and the
// preflight names that instead of guessing. Docker Desktop's VM allocation
// is the number that matters there anyway.
func ProbeHost() Host {
	h := Host{MemoryTotalMiB: -1, MemoryAvailableMiB: -1, CPUs: runtime.NumCPU(), OS: "darwin"}
	if v, err := syscall.Sysctl("hw.memsize"); err == nil {
		var total uint64
		for i := 0; i < len(v) && i < 8; i++ {
			total |= uint64(v[i]) << (8 * i)
		}
		if total > 0 {
			h.MemoryTotalMiB = int64(total / (1 << 20))
		}
	}
	return h
}
