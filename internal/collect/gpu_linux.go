//go:build linux

package collect

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// amdgpuCard reads one AMD GPU through the amdgpu driver's sysfs interface.
// It is the Linux fallback when nvidia-smi is not installed.
type amdgpuCard struct {
	dir   string // /sys/class/drm/cardN/device
	hwmon string // .../device/hwmon/hwmonN, when the driver exposes one
	name  string
	index int
}

func newPlatformGPU(ctx context.Context) (*GPUCollector, bool) {
	dirs, _ := filepath.Glob("/sys/class/drm/card[0-9]*/device")
	var cards []*amdgpuCard
	for _, dir := range dirs {
		uevent, err := os.ReadFile(filepath.Join(dir, "uevent"))
		if err != nil || !strings.Contains(string(uevent), "DRIVER=amdgpu") {
			continue
		}
		card := filepath.Base(filepath.Dir(dir)) // /sys/class/drm/card0
		index, err := strconv.Atoi(strings.TrimPrefix(card, "card"))
		if err != nil {
			continue // connectors such as card0-DP-1 share the symlink
		}
		c := &amdgpuCard{dir: dir, index: index, name: amdgpuName(dir)}
		if hw, _ := filepath.Glob(filepath.Join(dir, "hwmon", "hwmon*")); len(hw) > 0 {
			c.hwmon = hw[0]
		}
		cards = append(cards, c)
	}
	if len(cards) == 0 {
		return nil, false
	}
	sort.Slice(cards, func(i, j int) bool { return cards[i].index < cards[j].index })

	g := &GPUCollector{provider: "amdgpu-sysfs", latest: make(map[int]GPU)}
	sample := func() {
		for _, c := range cards {
			if gpu, ok := c.read(); ok {
				g.mu.Lock()
				g.latest[gpu.Index] = gpu
				g.mu.Unlock()
			}
		}
	}
	go func() {
		sample()
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				sample()
			}
		}
	}()
	return g, true
}

func (c *amdgpuCard) read() (GPU, bool) {
	busy, busyOK := readSysfsUint(filepath.Join(c.dir, "gpu_busy_percent"))
	used, usedOK := readSysfsUint(filepath.Join(c.dir, "mem_info_vram_used"))
	total, totalOK := readSysfsUint(filepath.Join(c.dir, "mem_info_vram_total"))
	if !busyOK && !usedOK && !totalOK {
		return GPU{}, false // not the amdgpu interface we expected
	}
	g := GPU{Name: c.name, Index: c.index, Via: "amdgpu"}
	if busyOK {
		g.Util = round1(float64(busy))
	}
	if usedOK {
		g.VRAMUsedMB = used >> 20
	}
	if totalOK {
		g.VRAMTotalMB = total >> 20
	}
	if c.hwmon != "" {
		if v, ok := readSysfsUint(filepath.Join(c.hwmon, "power1_average")); ok {
			g.PowerW = round1(float64(v) / 1e6) // microwatts
		}
		if v, ok := readSysfsUint(filepath.Join(c.hwmon, "power1_cap")); ok {
			g.PowerLimitW = round1(float64(v) / 1e6)
		}
		if v, ok := readSysfsUint(filepath.Join(c.hwmon, "pwm1")); ok {
			if max, ok := readSysfsUint(filepath.Join(c.hwmon, "pwm1_max")); ok && max > 0 {
				g.FanPct = round1(float64(v) / float64(max) * 100)
			}
		}
		if v, ok := readSysfsFloat(filepath.Join(c.hwmon, "temp1_input")); ok {
			g.TempC = round1(v / 1000) // millidegrees
		}
	}
	g.CoreMHz, _ = dpmClock(filepath.Join(c.dir, "pp_dpm_sclk"), false)
	g.MaxCoreMHz, _ = dpmClock(filepath.Join(c.dir, "pp_dpm_sclk"), true)
	g.MemMHz, _ = dpmClock(filepath.Join(c.dir, "pp_dpm_mclk"), false)
	g.MaxMemMHz, _ = dpmClock(filepath.Join(c.dir, "pp_dpm_mclk"), true)
	return g, true
}

// dpmClock reads an AMD DPM clock table. Each line is "N: 2100Mhz" and the
// active state carries a trailing "*"; max selects the highest listed state.
func dpmClock(path string, max bool) (float64, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	best := 0.0
	found := false
	for _, line := range strings.Split(string(b), "\n") {
		active := strings.Contains(line, "*")
		if !max && !active {
			continue
		}
		mhz := ""
		for _, field := range strings.Fields(line) {
			if strings.HasSuffix(strings.ToLower(field), "mhz") {
				mhz = strings.TrimSuffix(strings.ToLower(field), "mhz")
				break
			}
		}
		if mhz == "" {
			continue
		}
		v, err := strconv.ParseFloat(mhz, 64)
		if err != nil {
			continue
		}
		if !found || v > best {
			best = v
		}
		found = true
	}
	return best, found
}

// amdgpuName tries the driver's product name, then lspci for the slot. Both
// can be absent on minimal systems; the generic fallback is still useful.
func amdgpuName(dir string) string {
	if s := readSysfsString(filepath.Join(dir, "product_name")); s != "" {
		return s
	}
	slot := ""
	for _, line := range strings.Split(readSysfsString(filepath.Join(dir, "uevent")), "\n") {
		if strings.HasPrefix(line, "PCI_SLOT_NAME=") {
			slot = strings.TrimPrefix(line, "PCI_SLOT_NAME=")
		}
	}
	if slot != "" {
		if out, err := exec.Command("lspci", "-s", slot).Output(); err == nil {
			s := strings.TrimSpace(string(out))
			if i := strings.Index(s, ": "); i >= 0 {
				s = s[i+2:]
			}
			if s != "" {
				return s
			}
		}
	}
	return "AMD GPU"
}
