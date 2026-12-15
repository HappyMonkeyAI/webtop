//go:build windows

package collect

import "testing"

func TestReadPerformanceInfo(t *testing.T) {
	pi, ok := readPerformanceInfo()
	if !ok {
		t.Fatal("GetPerformanceInfo failed")
	}
	if pi.PageSize != 4096 && pi.PageSize != 8192 && pi.PageSize != 16384 {
		t.Errorf("unexpected page size %d (struct layout wrong?)", pi.PageSize)
	}
	if pi.ProcessCount == 0 || pi.ThreadCount < pi.ProcessCount || pi.HandleCount == 0 {
		t.Errorf("implausible counts: procs %d threads %d handles %d", pi.ProcessCount, pi.ThreadCount, pi.HandleCount)
	}
	if pi.CommitPeak < pi.CommitTotal || pi.PhysicalAvailable > pi.PhysicalTotal {
		t.Errorf("implausible memory figures: %+v", pi)
	}
}
