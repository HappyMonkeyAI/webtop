package collect

import (
	"fmt"
	"sort"
	"strings"

	"github.com/shirou/gopsutil/v4/process"
)

// ProcCollector reuses process handles between samples so gopsutil can
// compute CPU percentages from a real baseline. Names are cached per PID
// because they never change for the life of a process.
type ProcCollector struct {
	top   int
	known map[int32]*process.Process
	names map[int32]string
}

func NewProc(top int) *ProcCollector {
	if top <= 0 {
		top = 8
	}
	if top > 50 {
		top = 50
	}
	return &ProcCollector{
		top:   top,
		known: make(map[int32]*process.Process),
		names: make(map[int32]string),
	}
}

// Sample scans every process once and ranks the result four ways: single
// processes and whole apps (processes grouped by name), each by CPU and by
// memory. CPU is percent of one logical core, as gopsutil reports it; the
// viewer can rescale it to percent of the whole machine.
func (p *ProcCollector) Sample() *ProcList {
	list, err := process.Processes()
	if err != nil {
		return nil
	}
	next := make(map[int32]*process.Process, len(list))
	names := make(map[int32]string, len(list))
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
		name, ok := p.names[pid]
		if !ok {
			name, err = pr.Name()
			if err != nil || name == "" {
				name = fmt.Sprintf("pid %d", pid)
			}
		}
		names[pid] = name
		row := Proc{Name: name, PID: pid, CPU: cpuPct}
		if mi, err := pr.MemoryInfo(); err == nil {
			row.RSS = mi.RSS
		}
		rows = append(rows, row)
	}
	p.known = next
	p.names = names
	return RankProcs(rows, p.top)
}

// RankProcs builds the top-N lists from one scan. It is separate from
// Sample so the ranking and grouping can be tested without real processes.
func RankProcs(rows []Proc, top int) *ProcList {
	out := &ProcList{Total: len(rows)}

	byCPU := func(list []Proc) {
		sort.Slice(list, func(i, j int) bool {
			if list[i].CPU == list[j].CPU {
				return list[i].RSS > list[j].RSS
			}
			return list[i].CPU > list[j].CPU
		})
	}
	byMem := func(list []Proc) {
		sort.Slice(list, func(i, j int) bool {
			if list[i].RSS == list[j].RSS {
				return list[i].Name < list[j].Name
			}
			return list[i].RSS > list[j].RSS
		})
	}
	head := func(list []Proc) []Proc {
		if len(list) > top {
			list = list[:top]
		}
		res := make([]Proc, len(list))
		copy(res, list)
		for i := range res {
			res[i].CPU = round1(res[i].CPU)
		}
		return res
	}

	byCPU(rows)
	out.ByCPU = head(rows)
	byMem(rows)
	out.ByMem = head(rows)

	// Group by name case-insensitively ("Chrome.exe" and "chrome.exe" are
	// one app on Windows), keeping the first spelling seen.
	index := make(map[string]int, len(rows))
	apps := make([]Proc, 0, len(rows))
	for _, r := range rows {
		key := strings.ToLower(r.Name)
		i, ok := index[key]
		if !ok {
			i = len(apps)
			index[key] = i
			apps = append(apps, Proc{Name: r.Name})
		}
		apps[i].CPU += r.CPU
		apps[i].RSS += r.RSS
		apps[i].Count++
	}
	byCPU(apps)
	out.AppsCPU = head(apps)
	byMem(apps)
	out.AppsMem = head(apps)
	return out
}
