//go:build windows

package collect

import (
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

type systemPowerStatus struct {
	ACLineStatus        uint8
	BatteryFlag         uint8
	BatteryLifePercent  uint8
	SystemStatusFlag    uint8
	BatteryLifeTime     uint32
	BatteryFullLifeTime uint32
}

var procGetSystemPowerStatus = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetSystemPowerStatus")

func ReadBattery() *Battery {
	var st systemPowerStatus
	r1, _, _ := procGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&st)))
	runtime.KeepAlive(&st)
	if r1 == 0 {
		return nil
	}
	// 128 = no system battery; 255 = unknown percentage.
	if st.BatteryFlag == 128 || st.BatteryLifePercent == 255 {
		return nil
	}
	b := &Battery{
		Pct:   int(st.BatteryLifePercent),
		AC:    st.ACLineStatus == 1,
		State: "discharging",
	}
	if b.AC {
		b.State = "ac"
	}
	// 0xFFFFFFFF means unknown (on AC, or Windows has no estimate yet).
	if !b.AC && st.BatteryLifeTime != 0xFFFFFFFF {
		b.RemainingS = int(st.BatteryLifeTime)
	}
	if st.BatteryFlag&8 != 0 {
		b.State = "charging"
	}
	return b
}
