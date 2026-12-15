//go:build !linux

package collect

import "context"

// newPlatformGPU has no sysfs equivalent on other platforms; nvidia-smi is
// the only supported GPU source there.
func newPlatformGPU(context.Context) (*GPUCollector, bool) { return nil, false }
