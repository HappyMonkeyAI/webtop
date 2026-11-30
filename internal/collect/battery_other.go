//go:build !windows

package collect

func ReadBattery() *Battery { return nil }
