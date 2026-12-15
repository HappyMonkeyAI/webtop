//go:build !windows && !linux

package collect

func ReadBattery() *Battery { return nil }
