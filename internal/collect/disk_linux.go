//go:build linux

package collect

import (
	"os"
	"strings"
)

// countIODevice reports whether a /proc/diskstats entry is a whole disk.
// Partitions are counted by their parent, and loop/ram/optical devices carry
// no host workload worth adding.
func countIODevice(name string) bool {
	l := strings.ToLower(name)
	for _, prefix := range []string{"loop", "ram", "zram", "fd", "sr"} {
		if strings.HasPrefix(l, prefix) {
			return false
		}
	}
	_, err := os.Stat("/sys/class/block/" + name + "/partition")
	return err != nil
}
