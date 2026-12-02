package collect

import (
	"bufio"
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// GPUCollector keeps one nvidia-smi process alive and caches its latest line.
type GPUCollector struct {
	provider string
	// basic is set when the driver rejected the extended query; from then
	// on only the original nine fields are requested.
	basic bool

	mu     sync.RWMutex
	latest *GPU
}

const (
	gpuBasicFields = "name,utilization.gpu,memory.used,memory.total,temperature.gpu,power.draw,fan.speed,clocks.current.graphics,clocks.current.memory"
	// Appended in this order; ParseGPUCSV reads them by position.
	gpuExtraFields = "driver_version,pstate,power.limit,utilization.memory,utilization.encoder,utilization.decoder,pcie.link.gen.current,pcie.link.width.current,clocks.max.graphics,clocks.max.memory"
)

func NewGPU(ctx context.Context, provider string) (*GPUCollector, bool) {
	if provider == "" {
		provider = "nvidia-smi"
	}
	if _, err := exec.LookPath(provider); err != nil {
		return nil, false
	}
	g := &GPUCollector{provider: provider}
	go g.loop(ctx)
	return g, true
}

func (g *GPUCollector) Latest() *GPU {
	g.mu.RLock()
	defer g.mu.RUnlock()
	if g.latest == nil {
		return nil
	}
	copy := *g.latest
	return &copy
}

func (g *GPUCollector) loop(ctx context.Context) {
	backoff := time.Second
	for ctx.Err() == nil {
		started := time.Now()
		parsed := g.runOnce(ctx)
		if ctx.Err() != nil {
			return
		}
		if parsed == 0 && !g.basic {
			// Older drivers fail the whole query on one unknown field.
			g.basic = true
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
	fields := gpuBasicFields
	if !g.basic {
		fields += "," + gpuExtraFields
	}
	cmd := exec.CommandContext(ctx, g.provider,
		"--query-gpu="+fields,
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
		if gpu, err := ParseGPUCSV(line); err == nil {
			parsed++
			g.mu.Lock()
			g.latest = gpu
			g.mu.Unlock()
		}
	}
	return parsed
}

// ParseGPUCSV parses one nvidia-smi query line: the nine basic fields,
// optionally followed by the extended ones. Values may be "[N/A]" on hardware
// that does not expose a sensor; those become zero or empty.
func ParseGPUCSV(line string) (*GPU, error) {
	f := strings.Split(line, ",")
	if len(f) < 9 {
		return nil, fmt.Errorf("gpu csv: got %d fields, want 9", len(f))
	}
	g := &GPU{
		Name:        strings.TrimSpace(f[0]),
		Util:        parseNum(f[1]),
		VRAMUsedMB:  toUint(parseNum(f[2])),
		VRAMTotalMB: toUint(parseNum(f[3])),
		TempC:       parseNum(f[4]),
		PowerW:      parseNum(f[5]),
		FanPct:      parseNum(f[6]),
		CoreMHz:     parseNum(f[7]),
		MemMHz:      parseNum(f[8]),
	}
	if len(f) >= 19 {
		g.Driver = parseText(f[9])
		g.PState = parseText(f[10])
		g.PowerLimitW = parseNum(f[11])
		g.MemUtil = parseNum(f[12])
		g.EncUtil = parseNum(f[13])
		g.DecUtil = parseNum(f[14])
		g.PCIeGen = int(parseNum(f[15]))
		g.PCIeWidth = int(parseNum(f[16]))
		g.MaxCoreMHz = parseNum(f[17])
		g.MaxMemMHz = parseNum(f[18])
	}
	return g, nil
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
