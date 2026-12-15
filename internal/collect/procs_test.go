package collect

import "testing"

func TestRankProcs(t *testing.T) {
	rows := []Proc{
		{Name: "chrome.exe", PID: 1, CPU: 10, RSS: 300},
		{Name: "Chrome.exe", PID: 2, CPU: 20, RSS: 200},
		{Name: "chrome.exe", PID: 3, CPU: 5, RSS: 100},
		{Name: "game.exe", PID: 4, CPU: 30.04, RSS: 500},
		{Name: "idle.exe", PID: 5, CPU: 0, RSS: 10},
	}
	l := RankProcs(rows, 2)
	if l.Total != 5 {
		t.Errorf("total = %d, want 5", l.Total)
	}
	if len(l.ByCPU) != 2 || l.ByCPU[0].PID != 4 || l.ByCPU[1].PID != 2 {
		t.Errorf("by cpu wrong: %+v", l.ByCPU)
	}
	if l.ByCPU[0].CPU != 30 {
		t.Errorf("cpu not rounded: %v", l.ByCPU[0].CPU)
	}
	if l.ByMem[0].PID != 4 || l.ByMem[1].PID != 1 {
		t.Errorf("by mem wrong: %+v", l.ByMem)
	}
	app := l.AppsCPU[0]
	if app.Name != "chrome.exe" || app.Count != 3 || app.CPU != 35 || app.RSS != 600 || app.PID != 0 {
		t.Errorf("chrome group wrong: %+v", app)
	}
	if l.AppsMem[0].Name != "chrome.exe" || l.AppsMem[1].Name != "game.exe" {
		t.Errorf("apps by mem wrong: %+v", l.AppsMem)
	}
}

func TestRankProcsEmpty(t *testing.T) {
	l := RankProcs(nil, 8)
	if l.Total != 0 || len(l.ByCPU) != 0 || len(l.AppsMem) != 0 {
		t.Errorf("empty input gave %+v", l)
	}
}
