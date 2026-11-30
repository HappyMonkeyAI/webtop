package collect

import (
	"math"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/HappyMonkeyAI/webtop/internal/config"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
	gnet "github.com/shirou/gopsutil/v4/net"
)

// CoreCollector reads the cheap, always-available counters. It keeps the
// previous totals so rates can be derived between ticks.
type CoreCollector struct {
	hostName string
	osName   string
	bootTime time.Time
	mhz      float64
	cores    int

	partitions   []disk.PartitionStat
	partitionsAt time.Time

	lastDiskRead  uint64
	lastDiskWrite uint64
	lastDiskAt    time.Time

	lastNet   map[string][2]uint64
	lastNetAt time.Time
}

func NewCore() *CoreCollector {
	c := &CoreCollector{cores: runtime.NumCPU()}
	if info, err := host.Info(); err == nil {
		c.hostName = info.Hostname
		c.osName = strings.TrimSpace(info.Platform + " " + info.PlatformVersion)
	}
	if bt, err := host.BootTime(); err == nil {
		c.bootTime = time.Unix(int64(bt), 0)
	}
	if infos, err := cpu.Info(); err == nil && len(infos) > 0 {
		c.mhz = infos[0].Mhz
	}
	// Establish baselines so the first tick yields rates instead of zeros.
	_, _ = cpu.Percent(0, true)
	if io, err := disk.IOCounters(); err == nil {
		for _, v := range io {
			c.lastDiskRead += v.ReadBytes
			c.lastDiskWrite += v.WriteBytes
		}
		c.lastDiskAt = time.Now()
	}
	if nio, err := gnet.IOCounters(true); err == nil {
		c.lastNet = make(map[string][2]uint64, len(nio))
		for _, v := range nio {
			c.lastNet[v.Name] = [2]uint64{v.BytesRecv, v.BytesSent}
		}
		c.lastNetAt = time.Now()
	}
	return c
}

func (c *CoreCollector) Fill(s *Sample, p config.Panels) {
	h := &Host{Name: c.hostName, OS: c.osName}
	if !c.bootTime.IsZero() {
		if up := time.Since(c.bootTime); up > 0 {
			h.UptimeS = uint64(up.Seconds())
		}
	}
	s.Host = h

	if p.CPU {
		c.fillCPU(s)
	}
	if p.Memory {
		c.fillMem(s)
	}
	if p.Disk {
		c.fillDisk(s, time.Now())
	}
	if p.Network {
		c.fillNet(s, time.Now())
	}
}

func (c *CoreCollector) fillCPU(s *Sample) {
	pct, err := cpu.Percent(0, true)
	if err != nil || len(pct) == 0 {
		return
	}
	total := 0.0
	for _, v := range pct {
		total += v
	}
	total /= float64(len(pct))
	out := &CPU{
		Total:   round1(total),
		PerCore: make([]float64, len(pct)),
		Cores:   len(pct),
		MHz:     round0(c.mhz),
	}
	for i, v := range pct {
		out.PerCore[i] = round1(v)
	}
	s.CPU = out
}

func (c *CoreCollector) fillMem(s *Sample) {
	vm, err := mem.VirtualMemory()
	if err != nil {
		return
	}
	out := &Mem{
		Total:     vm.Total,
		Used:      vm.Used,
		Available: vm.Available,
		UsedPct:   round1(vm.UsedPercent),
	}
	if sw, err := mem.SwapMemory(); err == nil {
		out.SwapTotal = sw.Total
		out.SwapUsed = sw.Used
		out.SwapPct = round1(sw.UsedPercent)
	}
	s.Mem = out
}

func (c *CoreCollector) fillDisk(s *Sample, now time.Time) {
	if now.Sub(c.partitionsAt) > 30*time.Second {
		if parts, err := disk.Partitions(false); err == nil {
			c.partitions = parts
			c.partitionsAt = now
		}
	}
	vols := make([]Volume, 0, len(c.partitions))
	for _, p := range c.partitions {
		u, err := disk.Usage(p.Mountpoint)
		if err != nil || u.Total == 0 {
			continue
		}
		mount := p.Mountpoint
		if len(mount) > 1 {
			mount = strings.TrimRight(mount, "\\/")
		}
		if mount == "" {
			mount = p.Mountpoint
		}
		vols = append(vols, Volume{
			Mount:   mount,
			Total:   u.Total,
			Free:    u.Free,
			UsedPct: round1(u.UsedPercent),
		})
	}
	sort.Slice(vols, func(i, j int) bool { return vols[i].Mount < vols[j].Mount })

	out := &Disk{Volumes: vols}
	var read, write uint64
	if io, err := disk.IOCounters(); err == nil {
		for _, v := range io {
			read += v.ReadBytes
			write += v.WriteBytes
		}
	}
	if !c.lastDiskAt.IsZero() {
		secs := now.Sub(c.lastDiskAt).Seconds()
		if secs > 0 {
			out.ReadBps = float64(delta(read, c.lastDiskRead)) / secs
			out.WriteBps = float64(delta(write, c.lastDiskWrite)) / secs
		}
	}
	c.lastDiskRead, c.lastDiskWrite, c.lastDiskAt = read, write, now
	s.Disk = out
}

func (c *CoreCollector) fillNet(s *Sample, now time.Time) {
	nio, err := gnet.IOCounters(true)
	if err != nil {
		return
	}
	next := make(map[string][2]uint64, len(nio))
	out := &Net{Interfaces: make([]Interface, 0, len(nio))}
	secs := 0.0
	if !c.lastNetAt.IsZero() {
		secs = now.Sub(c.lastNetAt).Seconds()
	}
	for _, v := range nio {
		if skipInterface(v.Name) {
			continue
		}
		next[v.Name] = [2]uint64{v.BytesRecv, v.BytesSent}
		if v.BytesRecv == 0 && v.BytesSent == 0 {
			continue
		}
		iface := Interface{
			Name:    v.Name,
			RxTotal: v.BytesRecv,
			TxTotal: v.BytesSent,
		}
		if prev, ok := c.lastNet[v.Name]; ok && secs > 0 {
			iface.RxBps = float64(delta(v.BytesRecv, prev[0])) / secs
			iface.TxBps = float64(delta(v.BytesSent, prev[1])) / secs
		}
		out.Interfaces = append(out.Interfaces, iface)
	}
	sort.Slice(out.Interfaces, func(i, j int) bool { return out.Interfaces[i].Name < out.Interfaces[j].Name })
	c.lastNet, c.lastNetAt = next, now
	s.Net = out
}

func skipInterface(name string) bool {
	l := strings.ToLower(name)
	return strings.Contains(l, "loopback") ||
		strings.Contains(l, "isatap") ||
		strings.Contains(l, "teredo") ||
		strings.Contains(l, "pseudo-interface")
}

func delta(cur, prev uint64) uint64 {
	if cur < prev {
		return 0
	}
	return cur - prev
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func round0(v float64) float64 {
	return math.Round(v)
}
