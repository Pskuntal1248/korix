//go:build windows

package capacity

import (
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// memoryStatusEx mirrors MEMORYSTATUSEX; x/sys/windows does not export
// GlobalMemoryStatusEx, so it is resolved from kernel32 directly.
type memoryStatusEx struct {
	Length                                    uint32
	MemoryLoad                                uint32
	TotalPhys, AvailPhys                      uint64
	TotalPageFile, AvailPageFile              uint64
	TotalVirtual, AvailVirtual, AvailExtended uint64
}

var procGlobalMemoryStatusEx = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")

// ProbeHost reads Windows host capacity through GlobalMemoryStatusEx.
// Daemon-side capacity (ceiling, usage, VM disk) is probed from Docker
// separately; host free disk is never the Docker Desktop VM's disk.
func ProbeHost() Host {
	h := Host{MemoryTotalMiB: -1, MemoryAvailableMiB: -1, CPUs: runtime.NumCPU(), OS: "windows"}
	ms := memoryStatusEx{Length: uint32(unsafe.Sizeof(memoryStatusEx{}))}
	if r, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&ms))); r != 0 {
		h.MemoryTotalMiB = int64(ms.TotalPhys / (1 << 20))
		h.MemoryAvailableMiB = int64(ms.AvailPhys / (1 << 20))
	}
	return h
}
