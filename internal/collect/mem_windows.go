//go:build windows

package collect

import (
	"runtime"
	"unsafe"

	"github.com/shirou/gopsutil/v4/mem"
	"golang.org/x/sys/windows"
)

var (
	memEx                 = mem.NewExWindows()
	procGetPerformanceInf = windows.NewLazySystemDLL("kernel32.dll").NewProc("K32GetPerformanceInfo")
)

// performanceInformation mirrors PERFORMANCE_INFORMATION. Sizes are in pages
// (multiply by PageSize); Go lays the fields out as the C struct does.
type performanceInformation struct {
	cb                uint32
	CommitTotal       uintptr
	CommitLimit       uintptr
	CommitPeak        uintptr
	PhysicalTotal     uintptr
	PhysicalAvailable uintptr
	SystemCache       uintptr
	KernelTotal       uintptr
	KernelPaged       uintptr
	KernelNonpaged    uintptr
	PageSize          uintptr
	HandleCount       uint32
	ProcessCount      uint32
	ThreadCount       uint32
}

// readPerformanceInfo is one cheap kernel call that gives Task Manager's
// memory composition and the system-wide handle/thread/process counts.
func readPerformanceInfo() (performanceInformation, bool) {
	var pi performanceInformation
	pi.cb = uint32(unsafe.Sizeof(pi))
	r1, _, _ := procGetPerformanceInf.Call(uintptr(unsafe.Pointer(&pi)), uintptr(pi.cb))
	runtime.KeepAlive(&pi)
	return pi, r1 != 0 && pi.PageSize != 0
}

// fillMemPlatform adds the Windows commit charge (Task Manager's "Committed"),
// commit peak, system cache and kernel pools.
func fillMemPlatform(m *Mem) {
	if ex, err := memEx.VirtualMemory(); err == nil {
		m.CommitTotal = ex.CommitTotal
		m.CommitLimit = ex.CommitLimit
	}
	if pi, ok := readPerformanceInfo(); ok {
		page := uint64(pi.PageSize)
		m.CommitPeak = uint64(pi.CommitPeak) * page
		m.SystemCache = uint64(pi.SystemCache) * page
		m.KernelPaged = uint64(pi.KernelPaged) * page
		m.KernelNonpaged = uint64(pi.KernelNonpaged) * page
	}
}

// fillCPUPlatform adds system-wide process, thread and handle counts, as
// shown under Task Manager's CPU graph.
func fillCPUPlatform(c *CPU) {
	if pi, ok := readPerformanceInfo(); ok {
		c.Processes = int(pi.ProcessCount)
		c.Threads = int(pi.ThreadCount)
		c.Handles = int(pi.HandleCount)
	}
}
