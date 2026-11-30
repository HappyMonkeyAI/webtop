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
