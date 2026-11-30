//go:build windows

package main

// Minimal Win32 bindings for a notification-area icon: just the calls a tray
// menu needs. Everything goes through syscall so there is no cgo and no
// third-party GUI dependency; golang.org/x/sys/windows was already a direct
// dependency of the server.

import (
	"encoding/binary"
	"errors"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procRegisterClassExW         = user32.NewProc("RegisterClassExW")
	procCreateWindowExW          = user32.NewProc("CreateWindowExW")
	procDefWindowProcW           = user32.NewProc("DefWindowProcW")
	procDestroyWindow            = user32.NewProc("DestroyWindow")
	procGetMessageW              = user32.NewProc("GetMessageW")
	procTranslateMessage         = user32.NewProc("TranslateMessage")
	procDispatchMessageW         = user32.NewProc("DispatchMessageW")
	procPostQuitMessage          = user32.NewProc("PostQuitMessage")
	procPostMessageW             = user32.NewProc("PostMessageW")
	procLoadIconW                = user32.NewProc("LoadIconW")
	procCreateIconFromResourceEx = user32.NewProc("CreateIconFromResourceEx")
	procCreatePopupMenu          = user32.NewProc("CreatePopupMenu")
	procAppendMenuW              = user32.NewProc("AppendMenuW")
	procTrackPopupMenu           = user32.NewProc("TrackPopupMenu")
	procDestroyMenu              = user32.NewProc("DestroyMenu")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procGetCursorPos             = user32.NewProc("GetCursorPos")
	procMessageBoxW              = user32.NewProc("MessageBoxW")
	procRegisterWindowMessageW   = user32.NewProc("RegisterWindowMessageW")

	procShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")

	procCreateMutexW = kernel32.NewProc("CreateMutexW")
)

const (
	wmNull        = 0x0000
	wmDestroy     = 0x0002
	wmClose       = 0x0010
	wmLButtonUp   = 0x0202
	wmRButtonUp   = 0x0205
	wmLButtonDbl  = 0x0203
	wmApp         = 0x8000
	wmTray        = wmApp + 1
	hwndBroadcast = 0xFFFF

	nimAdd    = 0x0
	nimModify = 0x1
	nimDelete = 0x2

	nifMessage = 0x1
	nifIcon    = 0x2
	nifTip     = 0x4
	nifInfo    = 0x10

	niifInfo  = 0x1
	niifError = 0x3

	mfString    = 0x0
	mfGrayed    = 0x1
	mfChecked   = 0x8
	mfSeparator = 0x800

	tpmRightButton = 0x2
	tpmReturnCmd   = 0x100

	mbIconError    = 0x10
	mbIconInfo     = 0x40
	idiApplication = 32512

	// NOTIFYICONDATAW_V2_SIZE is the documented size that makes the shell use
	// hWnd/uID instead of the guidItem union member.
	notifyIconDataV2Size = 952
)

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     windows.Handle
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type msg struct {
	hwnd    windows.HWND
	message uint32
	_       uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type point struct{ x, y int32 }

// notifyIconData mirrors NOTIFYICONDATAW. The trailing GUID and balloon-icon
// fields keep the Go layout at the 976-byte v3 size; cbSize is set to the v2
// size so the shell ignores them.
type notifyIconData struct {
	cbSize           uint32
	_                uint32
	hWnd             windows.HWND
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	_                uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         windows.GUID
	hBalloonIcon     uintptr
}

func notifyIconDataSize() uint32 { return notifyIconDataV2Size }

func shellNotifyIcon(action uint32, data *notifyIconData) error {
	r, _, err := procShellNotifyIconW.Call(uintptr(action), uintptr(unsafe.Pointer(data)))
	if r == 0 {
		if err != nil && !errors.Is(err, syscall.Errno(0)) {
			return err
		}
		return errors.New("Shell_NotifyIcon failed")
	}
	return nil
}

func loadStockIcon() uintptr {
	h, _, _ := procLoadIconW.Call(0, uintptr(idiApplication))
	return h
}

// iconFromICO picks the image in an .ico container closest to size and turns it
// into an HICON. The resource payload of an ICO entry is exactly what
// CreateIconFromResourceEx expects, so no file needs to ship beside the exe.
func iconFromICO(data []byte, size int) uintptr {
	if len(data) < 6 || binary.LittleEndian.Uint16(data[2:]) != 1 {
		return 0
	}
	count := int(binary.LittleEndian.Uint16(data[4:]))
	bestOffset, bestLen, bestDiff, bestW, bestH := 0, 0, 1<<30, 0, 0
	for i := 0; i < count; i++ {
		off := 6 + 16*i
		if off+16 > len(data) {
			return 0
		}
		e := data[off:]
		w, h := int(e[0]), int(e[1])
		if w == 0 {
			w = 256
		}
		if h == 0 {
			h = 256
		}
		cb := int(binary.LittleEndian.Uint32(e[8:]))
		imgOff := int(binary.LittleEndian.Uint32(e[12:]))
		if imgOff < 0 || cb <= 0 || imgOff+cb > len(data) {
			continue
		}
		diff := w - size
		if diff < 0 {
			diff = -diff
		}
		if diff < bestDiff {
			bestDiff, bestOffset, bestLen, bestW, bestH = diff, imgOff, cb, w, h
		}
	}
	if bestLen == 0 {
		return 0
	}
	h, _, _ := procCreateIconFromResourceEx.Call(
		uintptr(unsafe.Pointer(&data[bestOffset])),
		uintptr(bestLen),
		1,          // fIcon
		0x00030000, // version
		uintptr(bestW),
		uintptr(bestH),
		0, // LR_DEFAULTCOLOR
	)
	return h
}

func createWindow(hIcon uintptr, className *uint16, wndProc uintptr) (windows.HWND, error) {
	var hInst windows.Handle
	if err := windows.GetModuleHandleEx(0, nil, &hInst); err != nil {
		return 0, err
	}
	wc := wndClassEx{
		cbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		lpfnWndProc:   wndProc,
		hInstance:     hInst,
		hIcon:         hIcon,
		hIconSm:       hIcon,
		lpszClassName: className,
	}
	if atom, _, callErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		return 0, callErr
	}
	hwnd, _, callErr := procCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(className)), 0, 0,
		0, 0, 0, 0, 0, 0, uintptr(hInst), 0,
	)
	if hwnd == 0 {
		return 0, callErr
	}
	return windows.HWND(hwnd), nil
}

func messageLoop() {
	var m msg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 { // 0 = WM_QUIT, -1 = error
			return
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func defWindowProc(hwnd windows.HWND, message uint32, wparam, lparam uintptr) uintptr {
	r, _, _ := procDefWindowProcW.Call(uintptr(hwnd), uintptr(message), wparam, lparam)
	return r
}

func setForegroundWindow(hwnd windows.HWND) {
	procSetForegroundWindow.Call(uintptr(hwnd))
}

func postMessage(hwnd uintptr, message uint32, wparam, lparam uintptr) {
	procPostMessageW.Call(hwnd, uintptr(message), wparam, lparam)
}

func cursorPos() point {
	var p point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return p
}

func registerWindowMessage(name *uint16) uint32 {
	r, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(name)))
	return uint32(r)
}

// --- menu -----------------------------------------------------------------

type menu uintptr

func newPopupMenu() menu {
	h, _, _ := procCreatePopupMenu.Call()
	return menu(h)
}

func (m menu) append(id uintptr, label string, flags uint32) {
	p, err := windows.UTF16PtrFromString(label)
	if err != nil {
		return
	}
	procAppendMenuW.Call(uintptr(m), uintptr(flags), id, uintptr(unsafe.Pointer(p)))
}

func (m menu) separator() {
	procAppendMenuW.Call(uintptr(m), uintptr(mfSeparator), 0, 0)
}

// track shows the menu at the cursor and returns the chosen command id, or 0.
func (m menu) track(hwnd windows.HWND) uintptr {
	p := cursorPos()
	setForegroundWindow(hwnd)
	r, _, _ := procTrackPopupMenu.Call(
		uintptr(m),
		uintptr(tpmRightButton|tpmReturnCmd),
		uintptr(p.x), uintptr(p.y), 0,
		uintptr(hwnd), 0,
	)
	// Documented workaround so the menu closes when clicking elsewhere.
	postMessage(uintptr(hwnd), wmNull, 0, 0)
	return r
}

func (m menu) destroy() { procDestroyMenu.Call(uintptr(m)) }

// --- clipboard ------------------------------------------------------------

func messageBox(title, text string, flags uint32) {
	t, _ := windows.UTF16PtrFromString(text)
	c, _ := windows.UTF16PtrFromString(title)
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), uintptr(flags))
}

// singleInstance reports whether this is the first copy and, when it is not,
// asks the running copy to show its dashboard.
func singleInstance(name string) (bool, error) {
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return false, err
	}
	h, _, callErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(p)))
	if h == 0 {
		return false, callErr
	}
	if callErr == syscall.ERROR_ALREADY_EXISTS {
		// A second launch is a request to surface the panel.
		show := registerWindowMessage(mustUTF16("webtop-tray-show"))
		postMessage(hwndBroadcast, show, 0, 0)
		return false, nil
	}
	return true, nil
}

func mustUTF16(s string) *uint16 {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		panic(err)
	}
	return p
}
