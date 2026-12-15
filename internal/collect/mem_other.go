//go:build !windows

package collect

func fillMemPlatform(*Mem) {}

func fillCPUPlatform(*CPU) {}
