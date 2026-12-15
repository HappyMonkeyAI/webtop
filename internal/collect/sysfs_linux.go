//go:build linux

package collect

import (
	"os"
	"strconv"
	"strings"
)

// readSysfsString returns a trimmed sysfs value, or "" when it is missing.
func readSysfsString(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// readSysfsUint parses a decimal sysfs counter. Some vendor files use hex
// (0x...); both forms are accepted.
func readSysfsUint(path string) (uint64, bool) {
	s := readSysfsString(path)
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseUint(s, 0, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func readSysfsFloat(path string) (float64, bool) {
	s := readSysfsString(path)
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}
