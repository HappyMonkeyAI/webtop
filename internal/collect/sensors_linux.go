//go:build linux

package collect

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// nativeSensors reads /sys/class/hwmon, which the kernel populates for CPU
// (k10temp/coretemp), GPU (amdgpu/nouveau), NVMe and motherboard chips. It
// replaces the LibreHardwareMonitor scrape on Linux and needs no daemon.
func nativeSensors() (*Sensors, bool) {
	dirs, _ := filepath.Glob("/sys/class/hwmon/hwmon*")
	sort.Strings(dirs)

	out := &Sensors{}
	seen := make(map[string]int, len(dirs))
	for _, dir := range dirs {
		name := readSysfsString(filepath.Join(dir, "name"))
		if name == "" {
			name = filepath.Base(dir)
		}
		dev := SensorDevice{Name: name, Type: hwmonType(name)}
		if n := seen[name]; n > 0 {
			dev.Name = fmt.Sprintf("%s #%d", name, n+1)
		}
		seen[name]++

		for _, file := range globIndexed(dir, "temp", "_input") {
			prefix := strings.TrimSuffix(file, "_input")
			label := readSysfsString(prefix + "_label")
			if label == "" {
				label = strings.TrimSuffix(filepath.Base(file), "_input")
			}
			v, ok := readSysfsFloat(file)
			if !ok || v <= -100000 || v >= 200000 {
				continue
			}
			c := round1(v / 1000)
			reading := Reading{
				Label: label, Kind: "temperature", Value: c, Unit: "°C",
				Min: milliC(prefix + "_min"), Max: milliC(prefix + "_max"),
			}
			dev.Readings = append(dev.Readings, reading)
			out.Temps = append(out.Temps, Sensor{Label: name + " " + label, C: c})
		}

		for _, file := range globIndexed(dir, "fan", "_input") {
			prefix := strings.TrimSuffix(file, "_input")
			label := readSysfsString(prefix + "_label")
			if label == "" {
				label = strings.TrimSuffix(filepath.Base(file), "_input")
			}
			v, ok := readSysfsFloat(file)
			if !ok {
				continue
			}
			reading := Reading{
				Label: label, Kind: "fan", Value: v, Unit: "RPM",
				Min: rawFloat(prefix + "_min"), Max: rawFloat(prefix + "_max"),
			}
			dev.Readings = append(dev.Readings, reading)
			out.Fans = append(out.Fans, Sensor{Label: name + " " + label, RPM: round0(v)})
		}

		// CPU package power (k10temp/coretemp) feeds the Power card. GPU
		// power is already reported by the GPU collector.
		if dev.Type == "cpu" {
			for _, file := range globIndexed(dir, "power", "_average") {
				v, ok := readSysfsUint(file)
				if !ok {
					continue
				}
				prefix := strings.TrimSuffix(file, "_average")
				label := readSysfsString(prefix + "_label")
				if label == "" {
					label = "package"
				}
				dev.Readings = append(dev.Readings, Reading{
					Label: label, Kind: "power", Value: round1(float64(v) / 1e6), Unit: "W",
				})
			}
		}

		if len(dev.Readings) > 0 {
			out.Hardware = append(out.Hardware, dev)
		}
	}
	return out, true
}

// globIndexed returns dir/<prefix>N<input> sorted by N.
func globIndexed(dir, prefix, suffix string) []string {
	files, _ := filepath.Glob(filepath.Join(dir, prefix+"*"+suffix))
	sort.Slice(files, func(i, j int) bool { return sysfsIndex(files[i]) < sysfsIndex(files[j]) })
	return files
}

func sysfsIndex(path string) int {
	base := filepath.Base(path)
	fields := strings.FieldsFunc(base, func(r rune) bool { return r < '0' || r > '9' })
	if len(fields) == 0 {
		return 0
	}
	for _, f := range fields {
		if n, err := strconv.Atoi(f); err == nil {
			return n
		}
	}
	return 0
}

// milliC converts a millidegree sysfs value to Celsius, or 0 when absent.
func milliC(path string) float64 {
	if v, ok := readSysfsFloat(path); ok {
		return round1(v / 1000)
	}
	return 0
}

func rawFloat(path string) float64 {
	if v, ok := readSysfsFloat(path); ok {
		return v
	}
	return 0
}

// hwmonType maps a chip name onto the device classes the viewer groups by.
func hwmonType(name string) string {
	switch l := strings.ToLower(name); {
	case l == "k10temp" || l == "coretemp" || l == "zenpower":
		return "cpu"
	case l == "amdgpu" || l == "radeon":
		return "gpu-amd"
	case l == "nouveau" || l == "nvidia":
		return "gpu-nvidia"
	case strings.HasPrefix(l, "nvme"):
		return "nvme"
	case l == "drivetemp":
		return "hdd"
	default:
		return l
	}
}
