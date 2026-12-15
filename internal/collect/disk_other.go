//go:build !linux

package collect

// countIODevice is a no-op filter off Linux: gopsutil already reports one
// entry per physical disk on Windows and macOS.
func countIODevice(string) bool { return true }
