package collect

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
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
	model    string

	system   *System
	procsAt  time.Time
	lastTime *cpu.TimesStat

	partitions   []disk.PartitionStat
	partitionsAt time.Time

	lastDiskRead  uint64
	lastDiskWrite uint64
	lastDiskAt    time.Time
	lastDiskDev   map[string]disk.IOCountersStat

	lastNet   map[string]gnet.IOCountersStat
	lastNetAt time.Time

	ifaces   map[string]gnet.InterfaceStat
	ifacesAt time.Time
}

func NewCore() *CoreCollector {
	c := &CoreCollector{cores: runtime.NumCPU()}
	sys := &System{Arch: runtime.GOARCH, LogicalCores: c.cores}
	if info, err := host.Info(); err == nil {
		c.hostName = info.Hostname
		c.osName = strings.TrimSpace(info.Platform + " " + info.PlatformVersion)
		sys.OS = info.OS
		sys.Platform = c.osName
		sys.Kernel = info.KernelVersion
		if info.KernelArch != "" {
			sys.Arch = info.KernelArch
		}
		sys.Procs = info.Procs
		if info.VirtualizationSystem != "" {
			sys.Virtual = strings.TrimSpace(info.VirtualizationSystem + " " + info.VirtualizationRole)
		}
	}
	if bt, err := host.BootTime(); err == nil {
		c.bootTime = time.Unix(int64(bt), 0)
		sys.BootTime = int64(bt)
	}
	if infos, err := cpu.Info(); err == nil && len(infos) > 0 {
		c.mhz = infos[0].Mhz
		c.model = strings.Join(strings.Fields(infos[0].ModelName), " ")
		sys.CPUModel = c.model
		sys.CPUVendor = infos[0].VendorID
		sys.BaseMHz = round0(infos[0].Mhz)
		sys.CacheKB = infos[0].CacheSize
	}
	if n, err := cpu.Counts(false); err == nil {
		sys.PhysicalCores = n
	}
	if vm, err := mem.VirtualMemory(); err == nil {
		sys.MemTotal = vm.Total
	}
	c.system = sys
	c.procsAt = time.Now()

	// Establish baselines so the first tick yields rates instead of zeros.
	_, _ = cpu.Percent(0, true)
	if t, err := cpu.Times(false); err == nil && len(t) > 0 {
		c.lastTime = &t[0]
	}
	if io, err := diskIO(); err == nil {
		c.lastDiskRead, c.lastDiskWrite = physicalDiskBytes(io)
		c.lastDiskDev = io
		c.lastDiskAt = time.Now()
	}
	if nio, err := gnet.IOCounters(true); err == nil {
		c.lastNet = make(map[string]gnet.IOCountersStat, len(nio))
		for _, v := range nio {
			c.lastNet[v.Name] = v
		}
		c.lastNetAt = time.Now()
	}
	return c
}

func (c *CoreCollector) Fill(s *Sample, p config.Panels) {
	now := time.Now()
	zone, offset := now.Zone()
	h := &Host{
		Name:      c.hostName,
		OS:        c.osName,
		TimeMS:    now.UnixMilli(),
		TZOffsetS: offset,
		TZ:        zoneLabel(zone, offset),
	}
	if !c.bootTime.IsZero() {
		if up := time.Since(c.bootTime); up > 0 {
			h.UptimeS = uint64(up.Seconds())
		}
	}
	s.Host = h

	if p.System {
		c.fillSystem(s, now)
	}
	if p.CPU {
		c.fillCPU(s)
	}
	if p.Memory {
		c.fillMem(s)
	}
	if p.Disk {
		c.fillDisk(s, now)
	}
	if p.Network {
		c.fillNet(s, now)
	}
}

// fillSystem attaches the static inventory. Only the process count changes,
// and it is refreshed at most every 10 s because enumerating is not free.
func (c *CoreCollector) fillSystem(s *Sample, now time.Time) {
	if now.Sub(c.procsAt) >= 10*time.Second {
		c.procsAt = now
		if n, err := host.Info(); err == nil && n.Procs != c.system.Procs {
			next := *c.system
			next.Procs = n.Procs
			c.system = &next
		}
	}
	s.System = c.system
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
		Model:   c.model,
	}
	for i, v := range pct {
		out.PerCore[i] = round1(v)
	}
	fillCPUPlatform(out)
	if t, err := cpu.Times(false); err == nil && len(t) > 0 {
		if c.lastTime != nil {
			out.User, out.System, out.IRQ = cpuSplit(*c.lastTime, t[0])
		}
		c.lastTime = &t[0]
	}
	s.CPU = out
}

// cpuSplit returns user, system and interrupt shares (percent of all CPU
// time) between two cumulative readings.
func cpuSplit(prev, cur cpu.TimesStat) (user, system, irq float64) {
	total := func(t cpu.TimesStat) float64 {
		return t.User + t.System + t.Idle + t.Nice + t.Iowait + t.Irq + t.Softirq + t.Steal
	}
	dt := total(cur) - total(prev)
	if dt <= 0 {
		return 0, 0, 0
	}
	pct := func(a, b float64) float64 { return round1(math.Max(0, (a-b)/dt*100)) }
	return pct(cur.User+cur.Nice, prev.User+prev.Nice),
		pct(cur.System, prev.System),
		pct(cur.Irq+cur.Softirq, prev.Irq+prev.Softirq)
}

// zoneLabel prefers Go's abbreviation (e.g. GMT, BST) and falls back to a
// UTC offset when the platform gives a numeric or empty name.
func zoneLabel(zone string, offset int) string {
	if zone != "" && len(zone) <= 6 && !strings.HasPrefix(zone, "+") && !strings.HasPrefix(zone, "-") {
		return zone
	}
	sign := "+"
	if offset < 0 {
		sign = "-"
		offset = -offset
	}
	h, m := offset/3600, (offset%3600)/60
	if m == 0 {
		return "UTC" + sign + strconv.Itoa(h)
	}
	return fmt.Sprintf("UTC%s%d:%02d", sign, h, m)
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
		Cached:    vm.Cached,
		Buffers:   vm.Buffers,
	}
	fillMemPlatform(out)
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
	devices := make(map[string]string, len(c.partitions))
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
		fstype := u.Fstype
		if fstype == "" {
			fstype = p.Fstype
		}
		devices[mount] = p.Device
		vols = append(vols, Volume{
			Mount:   mount,
			Total:   u.Total,
			Free:    u.Free,
			Used:    u.Used,
			UsedPct: round1(u.UsedPercent),
			FSType:  fstype,
		})
	}
	sort.Slice(vols, func(i, j int) bool { return vols[i].Mount < vols[j].Mount })

	out := &Disk{Volumes: vols}
	var read, write uint64
	io, err := diskIO()
	if err == nil {
		read, write = physicalDiskBytes(io)
	}
	secs := 0.0
	if !c.lastDiskAt.IsZero() {
		secs = now.Sub(c.lastDiskAt).Seconds()
	}
	if secs > 0 {
		out.ReadBps = float64(delta(read, c.lastDiskRead)) / secs
		out.WriteBps = float64(delta(write, c.lastDiskWrite)) / secs
		var sum ioDelta
		for name, cur := range io {
			if prev, ok := c.lastDiskDev[name]; ok {
				sum.add(cur, prev)
			}
		}
		out.ReadIOPS, out.WriteIOPS, out.ReadLatMS, out.WriteLatMS = sum.rates(secs)
		for i := range out.Volumes {
			v := &out.Volumes[i]
			cur, ok := ioFor(io, devices[v.Mount], v.Mount)
			prev, okPrev := ioFor(c.lastDiskDev, devices[v.Mount], v.Mount)
			if !ok || !okPrev {
				continue
			}
			v.ReadBps = float64(delta(cur.ReadBytes, prev.ReadBytes)) / secs
			v.WriteBps = float64(delta(cur.WriteBytes, prev.WriteBytes)) / secs
			busyMS := float64(delta(cur.ReadTime+cur.WriteTime, prev.ReadTime+prev.WriteTime))
			if cur.IoTime > 0 {
				busyMS = float64(delta(cur.IoTime, prev.IoTime))
			}
			v.BusyPct = round1(math.Min(100, busyMS/(secs*10)))
			var d ioDelta
			d.add(cur, prev)
			v.ReadIOPS, v.WriteIOPS, v.ReadLatMS, v.WriteLatMS = d.rates(secs)
			v.HasIO = true
		}
	}
	out.ReadTotal, out.WriteTotal = read, write
	if err == nil {
		c.lastDiskDev = io
	}
	c.lastDiskRead, c.lastDiskWrite, c.lastDiskAt = read, write, now
	s.Disk = out
}

// ioDelta accumulates counter differences between two disk readings.
type ioDelta struct {
	reads, writes   uint64
	readMS, writeMS uint64
}

func (d *ioDelta) add(cur, prev disk.IOCountersStat) {
	d.reads += delta(cur.ReadCount, prev.ReadCount)
	d.writes += delta(cur.WriteCount, prev.WriteCount)
	d.readMS += delta(cur.ReadTime, prev.ReadTime)
	d.writeMS += delta(cur.WriteTime, prev.WriteTime)
}

// rates returns operations per second and average milliseconds per
// operation. Latency is zero when there were no operations to time.
func (d ioDelta) rates(secs float64) (readIOPS, writeIOPS, readLat, writeLat float64) {
	readIOPS = round1(float64(d.reads) / secs)
	writeIOPS = round1(float64(d.writes) / secs)
	if d.reads > 0 {
		readLat = round2(float64(d.readMS) / float64(d.reads))
	}
	if d.writes > 0 {
		writeLat = round2(float64(d.writeMS) / float64(d.writes))
	}
	return
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// diskIOCtx asks gopsutil for read/write times in milliseconds on Windows;
// its default there is whole seconds, too coarse for an activity figure.
var diskIOCtx = context.WithValue(context.Background(), disk.WillBeDeletedOptInWindowsIOTimeMs, true) //nolint:staticcheck // string key is gopsutil's API

func diskIO() (map[string]disk.IOCountersStat, error) {
	return disk.IOCountersWithContext(diskIOCtx)
}

// ioFor finds the counters for a volume. Windows keys them by drive letter
// ("C:"), which matches the trimmed mount. Linux keys them by block device
// name ("nvme0n1p4"), which the partition table gives as /dev/nvme0n1p4; a
// mapper or LVM path is resolved to its device first.
func ioFor(io map[string]disk.IOCountersStat, device, mount string) (disk.IOCountersStat, bool) {
	if io == nil {
		return disk.IOCountersStat{}, false
	}
	if v, ok := io[mount]; ok {
		return v, true
	}
	if v, ok := io[strings.ToUpper(mount)]; ok {
		return v, true
	}
	if device == "" {
		return disk.IOCountersStat{}, false
	}
	name := device
	if strings.HasPrefix(name, "/dev/") {
		if resolved, err := filepath.EvalSymlinks(name); err == nil {
			name = resolved
		}
		if v, ok := io[filepath.Base(name)]; ok {
			return v, true
		}
	}
	if v, ok := io[name]; ok {
		return v, true
	}
	return disk.IOCountersStat{}, false
}

// physicalDiskBytes sums counters for whole disks only, so a Linux partition
// is not counted once on its own and again on the disk that contains it.
func physicalDiskBytes(io map[string]disk.IOCountersStat) (read, write uint64) {
	for name, v := range io {
		if !countIODevice(name) {
			continue
		}
		read += v.ReadBytes
		write += v.WriteBytes
	}
	return read, write
}

func (c *CoreCollector) fillNet(s *Sample, now time.Time) {
	nio, err := gnet.IOCounters(true)
	if err != nil {
		return
	}
	if now.Sub(c.ifacesAt) > 30*time.Second {
		c.ifacesAt = now
		if list, err := gnet.Interfaces(); err == nil {
			c.ifaces = make(map[string]gnet.InterfaceStat, len(list))
			for _, i := range list {
				c.ifaces[i.Name] = i
			}
		}
	}
	next := make(map[string]gnet.IOCountersStat, len(nio))
	out := &Net{Interfaces: make([]Interface, 0, len(nio))}
	secs := 0.0
	if !c.lastNetAt.IsZero() {
		secs = now.Sub(c.lastNetAt).Seconds()
	}
	for _, v := range nio {
		if skipInterface(v.Name) {
			continue
		}
		next[v.Name] = v
		if v.BytesRecv == 0 && v.BytesSent == 0 {
			continue
		}
		iface := Interface{
			Name:    v.Name,
			RxTotal: v.BytesRecv,
			TxTotal: v.BytesSent,
			Errors:  v.Errin + v.Errout,
			Drops:   v.Dropin + v.Dropout,
		}
		if prev, ok := c.lastNet[v.Name]; ok && secs > 0 {
			iface.RxBps = float64(delta(v.BytesRecv, prev.BytesRecv)) / secs
			iface.TxBps = float64(delta(v.BytesSent, prev.BytesSent)) / secs
			iface.RxPps = round1(float64(delta(v.PacketsRecv, prev.PacketsRecv)) / secs)
			iface.TxPps = round1(float64(delta(v.PacketsSent, prev.PacketsSent)) / secs)
		}
		if st, ok := c.ifaces[v.Name]; ok {
			iface.MTU = st.MTU
			for _, a := range st.Addrs {
				iface.Addrs = append(iface.Addrs, a.Addr)
			}
		}
		out.Interfaces = append(out.Interfaces, iface)
	}
	sort.Slice(out.Interfaces, func(i, j int) bool { return out.Interfaces[i].Name < out.Interfaces[j].Name })
	c.lastNet, c.lastNetAt = next, now
	s.Net = out
}

func skipInterface(name string) bool {
	l := strings.ToLower(name)
	return l == "lo" ||
		strings.Contains(l, "loopback") ||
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
