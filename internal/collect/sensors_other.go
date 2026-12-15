//go:build !linux

package collect

// nativeSensors is Linux-only; other platforms use the optional LHM scrape.
func nativeSensors() (*Sensors, bool) { return nil, false }
