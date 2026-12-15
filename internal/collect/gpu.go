package collect

import (
	"bufio"
	"context"
	"fmt"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// GPUCollector keeps one nvidia-smi process alive and caches the latest line
// for each GPU it reports, keyed by nvidia-smi's index.
type GPUCollector struct {
	provider string
	// tier indexes gpuTiers. A driver that rejects a field fails the whole
	// query, so on a run that parses nothing the collector drops to the next,
	// smaller field list and stays there.
	tier int

	mu     sync.RWMutex
	latest map[int]GPU
}

var (
	gpuBasicFields = []string{
		"name", "utilization.gpu", "memory.used", "memory.total", "temperature.gpu",
		"power.draw", "fan.speed", "clocks.current.graphics", "clocks.current.memory",
	}
	gpuExtraFields = []string{
		"driver_version", "pstate", "power.limit", "utilization.memory", "utilization.encoder",
		"utilization.decoder", "pcie.link.gen.current", "pcie.link.width.current",
		"clocks.max.graphics", "clocks.max.memory",
	}
	// gpuFullLayout is the richest query. Throttle reasons were renamed
	// clocks_event_reasons in newer drivers; older ones only know
	// clocks_throttle_reasons, hence two near-identical tiers.
	gpuFullLayout = concat(gpuBasicFields, gpuExtraFields, []string{"index", "clocks_event_reasons.active"})
	gpuTiers      = [][]string{
		gpuFullLayout,
		concat(gpuBasicFields, gpuExtraFields, []string{"index", "clocks_throttle_reasons.active"}),
		concat(gpuBasicFields, gpuExtraFields, []string{"index"}),
		concat(gpuBasicFields, []string{"index"}),
		gpuBasicFields,
	}
)

func concat(parts ...[]string) []string {
	var out []string
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func NewGPU(ctx context.Context, provider string) (*GPUCollector, bool) {
	if provider == "" {
		provider = "nvidia-smi"
	}
	if _, err := exec.LookPath(provider); err == nil {
		g := &GPUCollector{provider: provider, latest: make(map[int]GPU)}
		go g.loop(ctx)
		return g, true
	}
	// No NVIDIA tool: use the platform's own driver interface when there is
	// one (currently AMD amdgpu sysfs on Linux).
	return newPlatformGPU(ctx)
}

// Latest returns every GPU seen, ordered by index, or nil before the first
// line arrives.
func (g *GPUCollector) Latest() []GPU {
	g.mu.RLock()
	defer g.mu.RUnlock()
	if len(g.latest) == 0 {
		return nil
	}
	out := make([]GPU, 0, len(g.latest))
	for _, v := range g.latest {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Index < out[j].Index })
	return out
}

func (g *GPUCollector) loop(ctx context.Context) {
	backoff := time.Second
	for ctx.Err() == nil {
		started := time.Now()
		parsed := g.runOnce(ctx)
		if ctx.Err() != nil {
			return
		}
		if parsed == 0 && g.tier < len(gpuTiers)-1 {
			g.tier++
			continue
		}
		if time.Since(started) > 30*time.Second {
			backoff = time.Second
		} else if backoff < 30*time.Second {
			backoff *= 2
		}
		select {
		case <-time.After(backoff):
		case <-ctx.Done():
			return
		}
	}
}

func (g *GPUCollector) runOnce(ctx context.Context) (parsed int) {
	layout := gpuTiers[g.tier]
	cmd := exec.CommandContext(ctx, g.provider,
		"--query-gpu="+strings.Join(layout, ","),
		"--format=csv,noheader,nounits",
		"-l", "1",
	)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return 0
	}
	if err := cmd.Start(); err != nil {
		return 0
	}
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}()

	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 0, 64*1024), 256*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if gpu, err := ParseGPULine(layout, line); err == nil {
			parsed++
			g.mu.Lock()
			g.latest[gpu.Index] = *gpu
			g.mu.Unlock()
		}
	}
	return parsed
}

// ParseGPUCSV parses a line in the full field order, tolerating lines that
// stop early (as older field lists do). Kept for tests and callers that do
// not track the layout.
func ParseGPUCSV(line string) (*GPU, error) {
	return ParseGPULine(gpuFullLayout, line)
}

// ParseGPULine maps one nvidia-smi CSV line onto the named fields of layout.
// Values may be "[N/A]" on hardware without that sensor; those become zero
// or empty. At least the nine basic fields must be present.
func ParseGPULine(layout []string, line string) (*GPU, error) {
	f := strings.Split(line, ",")
	if len(f) < len(gpuBasicFields) {
		return nil, fmt.Errorf("gpu csv: got %d fields, want at least %d", len(f), len(gpuBasicFields))
	}
	v := make(map[string]string, len(layout))
	for i, name := range layout {
		if i < len(f) {
			v[name] = f[i]
		}
	}
	g := &GPU{
		Name:        strings.TrimSpace(v["name"]),
		Util:        parseNum(v["utilization.gpu"]),
		VRAMUsedMB:  toUint(parseNum(v["memory.used"])),
		VRAMTotalMB: toUint(parseNum(v["memory.total"])),
		TempC:       parseNum(v["temperature.gpu"]),
		PowerW:      parseNum(v["power.draw"]),
		FanPct:      parseNum(v["fan.speed"]),
		CoreMHz:     parseNum(v["clocks.current.graphics"]),
		MemMHz:      parseNum(v["clocks.current.memory"]),
		Driver:      parseText(v["driver_version"]),
		PState:      parseText(v["pstate"]),
		PowerLimitW: parseNum(v["power.limit"]),
		MemUtil:     parseNum(v["utilization.memory"]),
		EncUtil:     parseNum(v["utilization.encoder"]),
		DecUtil:     parseNum(v["utilization.decoder"]),
		PCIeGen:     int(parseNum(v["pcie.link.gen.current"])),
		PCIeWidth:   int(parseNum(v["pcie.link.width.current"])),
		MaxCoreMHz:  parseNum(v["clocks.max.graphics"]),
		MaxMemMHz:   parseNum(v["clocks.max.memory"]),
		Index:       int(parseNum(v["index"])),
	}
	reasons, ok := v["clocks_event_reasons.active"]
	if !ok {
		reasons, ok = v["clocks_throttle_reasons.active"]
	}
	if ok {
		g.Throttle = decodeClockReasons(reasons)
	}
	return g, nil
}

// clockReasons are nvidia-smi's clock event (throttle) reason bits.
var clockReasons = []struct {
	bit  uint64
	name string
}{
	{0x1, "idle"},
	{0x2, "app clocks"},
	{0x4, "power cap"},
	{0x8, "hw slowdown"},
	{0x10, "sync boost"},
	{0x20, "thermal"},
	{0x40, "hw thermal"},
	{0x80, "power brake"},
	{0x100, "display clocks"},
}

// decodeClockReasons turns a mask such as "0x0000000000000004" into names.
// An empty, unreadable or "[N/A]" value yields nil; a zero mask yields an
// empty (non-nil) list, meaning "running unrestricted".
func decodeClockReasons(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" || strings.HasPrefix(s, "[") {
		return nil
	}
	mask, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(s), "0x"), 16, 64)
	if err != nil {
		return nil
	}
	out := []string{}
	for _, r := range clockReasons {
		if mask&r.bit != 0 {
			out = append(out, r.name)
		}
	}
	return out
}

func parseText(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "[") {
		return ""
	}
	return s
}

func parseNum(s string) float64 {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", ""))
	if s == "" || strings.HasPrefix(s, "[") {
		return 0
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return v
}

func toUint(v float64) uint64 {
	if v <= 0 {
		return 0
	}
	return uint64(v)
}
