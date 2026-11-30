package collect

import (
	"fmt"
	"sort"

	"github.com/shirou/gopsutil/v4/process"
)

// ProcCollector reuses process handles between samples so gopsutil can
// compute CPU percentages from a real baseline.
type ProcCollector struct {
	top   int
	known map[int32]*process.Process
}

func NewProc(top int) *ProcCollector {
	if top <= 0 {
		top = 8
	}
	if top > 50 {
		top = 50
	}
	return &ProcCollector{top: top, known: make(map[int32]*process.Process)}
}

func (p *ProcCollector) Sample() []Proc {
	list, err := process.Processes()
	if err != nil {
		return nil
	}
	next := make(map[int32]*process.Process, len(list))
	rows := make([]Proc, 0, len(list))
	for _, pr := range list {
		pid := pr.Pid
		if old, ok := p.known[pid]; ok {
			pr = old
		}
		next[pid] = pr
		cpuPct, err := pr.CPUPercent()
		if err != nil {
			continue
		}
		name, err := pr.Name()
		if err != nil || name == "" {
			name = fmt.Sprintf("pid %d", pid)
		}
		rows = append(rows, Proc{Name: name, PID: pid, CPU: round1(cpuPct)})
	}
	p.known = next

	sort.Slice(rows, func(i, j int) bool {
		if rows[i].CPU == rows[j].CPU {
			return rows[i].Name < rows[j].Name
		}
		return rows[i].CPU > rows[j].CPU
	})
	if len(rows) > p.top {
		rows = rows[:p.top]
	}
	for i := range rows {
		if pr, ok := next[rows[i].PID]; ok {
			if mi, err := pr.MemoryInfo(); err == nil {
				rows[i].RSS = mi.RSS
			}
		}
	}
	return rows
}
