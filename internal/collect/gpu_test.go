package collect

import "testing"

func TestParseGPUCSV(t *testing.T) {
	g, err := ParseGPUCSV("NVIDIA GeForce RTX 5090 Laptop GPU, 31, 2048, 24463, 61, 84.5, 40, 2100, 8100")
	if err != nil {
		t.Fatal(err)
	}
	if g.Name != "NVIDIA GeForce RTX 5090 Laptop GPU" {
		t.Errorf("name = %q", g.Name)
	}
	if g.Util != 31 || g.VRAMUsedMB != 2048 || g.VRAMTotalMB != 24463 {
		t.Errorf("memory fields wrong: %+v", g)
	}
	if g.TempC != 61 || g.PowerW != 84.5 || g.FanPct != 40 || g.CoreMHz != 2100 || g.MemMHz != 8100 {
		t.Errorf("sensor fields wrong: %+v", g)
	}
}

func TestParseGPUCSVNA(t *testing.T) {
	g, err := ParseGPUCSV("GPU, [N/A], [N/A], 8192, 45, [N/A], [N/A], 1000, 5000")
	if err != nil {
		t.Fatal(err)
	}
	if g.PowerW != 0 || g.FanPct != 0 || g.VRAMUsedMB != 0 {
		t.Errorf("N/A values should be zero: %+v", g)
	}
	if g.VRAMTotalMB != 8192 {
		t.Errorf("valid fields lost: %+v", g)
	}
}

func TestParseGPUCSVTooShort(t *testing.T) {
	if _, err := ParseGPUCSV("GPU, 1, 2"); err == nil {
		t.Fatal("expected error for short line")
	}
}

func TestParseGPUCSVExtended(t *testing.T) {
	line := "RTX, 31, 2048, 24463, 61, 84.5, 40, 2100, 8100, 581.42, P2, 175.00, 12, 3, [N/A], 4, 16, 3090, 12001"
	g, err := ParseGPUCSV(line)
	if err != nil {
		t.Fatal(err)
	}
	if g.Driver != "581.42" || g.PState != "P2" || g.PowerLimitW != 175 {
		t.Errorf("driver/pstate/limit wrong: %+v", g)
	}
	if g.MemUtil != 12 || g.EncUtil != 3 || g.DecUtil != 0 {
		t.Errorf("utilisation fields wrong: %+v", g)
	}
	if g.PCIeGen != 4 || g.PCIeWidth != 16 || g.MaxCoreMHz != 3090 || g.MaxMemMHz != 12001 {
		t.Errorf("link/clock fields wrong: %+v", g)
	}
}

func TestParseGPULineIndexAndReasons(t *testing.T) {
	layout := gpuTiers[1] // throttle_reasons spelling
	line := "RTX, 90, 1, 2, 80, 300, 70, 2500, 10000, 581.42, P0, 320, 40, 0, 0, 4, 16, 3000, 10500, 1, 0x0000000000000024"
	g, err := ParseGPULine(layout, line)
	if err != nil {
		t.Fatal(err)
	}
	if g.Index != 1 {
		t.Errorf("index = %d, want 1", g.Index)
	}
	if len(g.Throttle) != 2 || g.Throttle[0] != "power cap" || g.Throttle[1] != "thermal" {
		t.Errorf("throttle = %v, want [power cap thermal]", g.Throttle)
	}
}

func TestParseGPULineBasicIndex(t *testing.T) {
	g, err := ParseGPULine(gpuTiers[3], "GPU, 5, 1, 2, 40, 10, 0, 300, 400, 2")
	if err != nil {
		t.Fatal(err)
	}
	if g.Index != 2 || g.Driver != "" || g.Throttle != nil {
		t.Errorf("basic+index tier wrong: %+v", g)
	}
}

func TestDecodeClockReasons(t *testing.T) {
	if r := decodeClockReasons("0x0000000000000000"); r == nil || len(r) != 0 {
		t.Errorf("zero mask should be empty non-nil, got %#v", r)
	}
	if r := decodeClockReasons("[N/A]"); r != nil {
		t.Errorf("N/A should be nil, got %#v", r)
	}
	if r := decodeClockReasons("0x1"); len(r) != 1 || r[0] != "idle" {
		t.Errorf("0x1 = %v", r)
	}
}
