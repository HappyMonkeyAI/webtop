//go:build windows

package collect

import "github.com/shirou/gopsutil/v4/mem"

var memEx = mem.NewExWindows()

// fillMemPlatform adds the Windows commit charge (Task Manager's "Committed"),
// which can run out before physical RAM does.
func fillMemPlatform(m *Mem) {
	if ex, err := memEx.VirtualMemory(); err == nil {
		m.CommitTotal = ex.CommitTotal
		m.CommitLimit = ex.CommitLimit
	}
}
