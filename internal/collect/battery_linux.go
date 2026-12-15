//go:build linux

package collect

import (
	"path/filepath"
	"strings"
)

// ReadBattery reads the first /sys/class/power_supply/BAT* device. Desktops
// have none, which is not an error: the Battery panel then stays off.
func ReadBattery() *Battery {
	dirs, _ := filepath.Glob("/sys/class/power_supply/BAT*")
	for _, dir := range dirs {
		capacity, ok := readSysfsUint(filepath.Join(dir, "capacity"))
		if !ok {
			continue
		}
		status := strings.ToLower(readSysfsString(filepath.Join(dir, "status")))
		b := &Battery{Pct: int(capacity), State: status}
		switch status {
		case "charging", "full":
			b.AC = true
		}
		if status == "discharging" {
			b.RemainingS = remainingSeconds(dir)
		}
		return b
	}
	return nil
}

// remainingSeconds uses the simpler energy_now/power_now pair, falling back
// to charge_now * voltage_now for batteries that report charge instead.
func remainingSeconds(dir string) int {
	power, ok := readSysfsUint(filepath.Join(dir, "power_now"))
	if !ok || power == 0 {
		return 0
	}
	if energy, ok := readSysfsUint(filepath.Join(dir, "energy_now")); ok {
		return int(float64(energy) / float64(power) * 3600)
	}
	charge, ok := readSysfsUint(filepath.Join(dir, "charge_now"))
	if !ok {
		return 0
	}
	voltage, ok := readSysfsUint(filepath.Join(dir, "voltage_now"))
	if !ok {
		return 0
	}
	microWh := float64(charge) * float64(voltage) / 1e6
	return int(microWh / float64(power) * 3600)
}
