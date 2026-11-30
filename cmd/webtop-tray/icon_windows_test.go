//go:build windows

package main

import (
	"testing"
	"unsafe"
)

// The shell reads cbSize and the following fields positionally, so the Go
// layout has to match NOTIFYICONDATAW exactly. 976 is the documented 64-bit v3
// size; the tray only claims the v2 prefix (952) of it.
func TestNotifyIconDataLayout(t *testing.T) {
	if got := unsafe.Sizeof(notifyIconData{}); got != 976 {
		t.Fatalf("notifyIconData size = %d, want 976 on amd64", got)
	}
	if got := uintptr(unsafe.Offsetof(notifyIconData{}.szTip)); got != 40 {
		t.Fatalf("szTip offset = %d, want 40", got)
	}
	if got := uintptr(unsafe.Offsetof(notifyIconData{}.szInfo)); got != 304 {
		t.Fatalf("szInfo offset = %d, want 304", got)
	}
	if got := uintptr(unsafe.Offsetof(notifyIconData{}.guidItem)); got != 952 {
		t.Fatalf("guidItem offset = %d, want 952", got)
	}
	if got := unsafe.Sizeof(wndClassEx{}); got != 80 {
		t.Fatalf("wndClassEx size = %d, want 80", got)
	}
}

// CreateIconFromResourceEx is the only validation that the generated DIB inside
// icon.ico is well formed; a zero handle means the tray would silently fall back
// to the stock icon.
func TestEmbeddedIconLoads(t *testing.T) {
	if len(iconICO) == 0 {
		t.Fatal("icon.ico was not embedded")
	}
	for _, size := range []int{16, 32, 48} {
		if h := iconFromICO(iconICO, size); h == 0 {
			t.Fatalf("CreateIconFromResourceEx rejected the %dpx entry", size)
		}
	}
}
