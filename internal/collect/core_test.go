package collect

import (
	"testing"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
)

func TestZoneLabel(t *testing.T) {
	cases := []struct {
		zone   string
		offset int
		want   string
	}{
		{"GMT", 0, "GMT"},
		{"BST", 3600, "BST"},
		{"", 3600, "UTC+1"},
		{"+0530", 19800, "UTC+5:30"},
		{"-03", -10800, "UTC-3"},
		{"Coordinated Universal Time", 0, "UTC+0"},
	}
	for _, c := range cases {
		if got := zoneLabel(c.zone, c.offset); got != c.want {
			t.Errorf("zoneLabel(%q, %d) = %q, want %q", c.zone, c.offset, got, c.want)
		}
	}
}

func TestCPUSplit(t *testing.T) {
	prev := cpu.TimesStat{User: 100, System: 50, Idle: 850}
	cur := cpu.TimesStat{User: 130, System: 60, Idle: 905, Irq: 5}
	user, system, irq := cpuSplit(prev, cur)
	if user != 30 || system != 10 || irq != 5 {
		t.Errorf("split = %v/%v/%v, want 30/10/5", user, system, irq)
	}
	if u, s, i := cpuSplit(cur, cur); u != 0 || s != 0 || i != 0 {
		t.Errorf("zero interval should be zero, got %v/%v/%v", u, s, i)
	}
}

func TestIODeltaRates(t *testing.T) {
	var d ioDelta
	d.add(
		disk.IOCountersStat{ReadCount: 150, WriteCount: 40, ReadTime: 75, WriteTime: 80},
		disk.IOCountersStat{ReadCount: 50, WriteCount: 40, ReadTime: 25, WriteTime: 80},
	)
	ri, wi, rl, wl := d.rates(2)
	if ri != 50 || wi != 0 || rl != 0.5 || wl != 0 {
		t.Errorf("rates = %v %v %v %v, want 50 0 0.5 0", ri, wi, rl, wl)
	}
}
