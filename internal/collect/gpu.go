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

	mu     sync.RWMutex
	latest *GPU
}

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
		g.runOnce(ctx)
		if ctx.Err() != nil {
			return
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

func (g *GPUCollector) runOnce(ctx context.Context) {
	cmd := exec.CommandContext(ctx, g.provider,
		"--query-gpu=name,utilization.gpu,memory.used,memory.total,temperature.gpu,power.draw,fan.speed,clocks.current.graphics,clocks.current.memory",
		"--format=csv,noheader,nounits",
		"-l", "1",
	)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return
	}
	if err := cmd.Start(); err != nil {
		return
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
			g.mu.Lock()
			g.latest = gpu
			g.mu.Unlock()
		}
	}
}

// ParseGPUCSV parses one nvidia-smi query line. Values may be "[N/A]" on
// hardware that does not expose a sensor; those become zero.
func ParseGPUCSV(line string) (*GPU, error) {
	f := strings.Split(line, ",")
	if len(f) < 9 {
		return nil, fmt.Errorf("gpu csv: got %d fields, want 9", len(f))
	}
	return &GPU{
		Name:        strings.TrimSpace(f[0]),
		Util:        parseNum(f[1]),
		VRAMUsedMB:  toUint(parseNum(f[2])),
		VRAMTotalMB: toUint(parseNum(f[3])),
		TempC:       parseNum(f[4]),
		PowerW:      parseNum(f[5]),
		FanPct:      parseNum(f[6]),
		CoreMHz:     parseNum(f[7]),
		MemMHz:      parseNum(f[8]),
	}, nil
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
