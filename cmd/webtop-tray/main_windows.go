//go:build windows

// Command webtop-tray is an optional desktop launcher for webtop: it runs the
// panel in-process and exposes a notification-area icon with open, copy, restart,
// start-with-Windows and quit actions. The headless cmd/webtop binary remains the
// primary way to run webtop; this is a convenience wrapper for a desktop host.
package main

import (
	_ "embed"
	"flag"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/HappyMonkeyAI/webtop/internal/app"
)

//go:embed icon.ico
var iconICO []byte

var version = "dev"

const (
	appTitle    = "webtop"
	tipID       = 1
	menuOpen    = 1
	menuCopyURL = 2
	menuCopyLAN = 3
	menuRestart = 4
	menuStartup = 5
	menuQuit    = 6

	autostartValue = "webtop-tray"
	runKeyPath     = `Software\Microsoft\Windows\CurrentVersion\Run`
)

type tray struct {
	hwnd    windows.HWND
	hIcon   uintptr
	cfgPath string
	listen  string
	version string

	mu     sync.Mutex
	inst   *app.Instance
	status string

	taskbarCreated uint32
	showMessage    uint32
	logFile        *os.File
}

func main() {
	cfgPath := flag.String("config", "webtop.json", "config file (missing file uses defaults)")
	listen := flag.String("listen", "", "override listen address, e.g. 127.0.0.1:8787")
	logPath := flag.String("log", "", "diagnostic log file (empty disables logging)")
	flag.Parse()

	// The window, its message loop and the window proc must stay on one OS
	// thread, so pin this goroutine before creating anything.
	runtime.LockOSThread()

	abs, err := filepath.Abs(*cfgPath)
	if err == nil {
		*cfgPath = abs
	}

	t := &tray{cfgPath: *cfgPath, listen: *listen, version: version}
	t.openLog(*logPath)
	defer t.closeLog()

	if first, err := singleInstance(`Local\webtop-tray`); err != nil {
		messageBox(appTitle, "could not create the single-instance mutex: "+err.Error(), mbIconError)
		return
	} else if !first {
		return // the running copy was asked to open its dashboard
	}

	t.run()
}

func (t *tray) openLog(path string) {
	if path == "" {
		path = defaultLogPath()
	}
	if path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	t.logFile = f
	log.SetOutput(f)
	log.SetFlags(log.LstdFlags)
	log.Printf("webtop-tray %s starting (log: %s)", t.version, path)
}

func (t *tray) closeLog() {
	if t.logFile != nil {
		log.Print("webtop-tray stopped")
		_ = t.logFile.Close()
	}
}

func defaultLogPath() string {
	dir, err := os.UserCacheDir() // %LOCALAPPDATA%
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "webtop", "webtop-tray.log")
}

func (t *tray) run() {
	t.hIcon = iconFromICO(iconICO, 32)
	if t.hIcon == 0 {
		log.Print("tray: embedded icon unusable; falling back to the stock application icon")
		t.hIcon = loadStockIcon()
	}

	className := mustUTF16("WebtopTrayWindow")
	hwnd, err := createWindow(t.hIcon, className, windows.NewCallback(t.wndProc))
	if err != nil {
		log.Printf("tray: create window: %v", err)
		messageBox(appTitle, "could not create the tray window: "+err.Error(), mbIconError)
		return
	}
	t.hwnd = hwnd

	t.taskbarCreated = registerWindowMessage(mustUTF16("TaskbarCreated"))
	t.showMessage = registerWindowMessage(mustUTF16("webtop-tray-show"))

	if err := t.addIcon(); err != nil {
		log.Printf("tray: add icon: %v", err)
		messageBox(appTitle, "could not add the notification-area icon: "+err.Error(), mbIconError)
	}

	t.startServer()
	messageLoop()
	t.removeIcon()
}

func (t *tray) wndProc(hwnd, message, wparam, lparam uintptr) uintptr {
	switch uint32(message) {
	case wmTray:
		switch uint32(lparam) & 0xFFFF {
		case wmLButtonUp, wmLButtonDbl:
			go t.openDashboard()
		case wmRButtonUp:
			t.showMenu()
		}
		return 0
	case wmClose:
		procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		t.removeIcon()
		procPostQuitMessage.Call(0)
		return 0
	}
	if t.taskbarCreated != 0 && uint32(message) == t.taskbarCreated {
		// Explorer restarted and dropped every tray icon.
		_ = t.addIcon()
		return 0
	}
	if t.showMessage != 0 && uint32(message) == t.showMessage {
		go t.openDashboard()
		return 0
	}
	return defWindowProc(windows.HWND(hwnd), uint32(message), wparam, lparam)
}

func (t *tray) showMenu() {
	m := newPopupMenu()
	defer m.destroy()

	status := t.statusText()
	m.append(0, status, mfString|mfGrayed)
	m.separator()
	m.append(menuOpen, "Open dashboard", mfString)
	m.append(menuCopyURL, "Copy dashboard URL", mfString)
	if lan := t.lanURL(); lan != "" {
		m.append(menuCopyLAN, "Copy LAN URL", mfString)
	}
	m.separator()
	m.append(menuRestart, "Restart", mfString)
	flags := uint32(mfString)
	if autostartEnabled() {
		flags |= mfChecked
	}
	m.append(menuStartup, "Start with Windows", flags)
	m.separator()
	m.append(menuQuit, "Quit", mfString)

	switch m.track(t.hwnd) {
	case menuOpen:
		go t.openDashboard()
	case menuCopyURL:
		t.copyURL(t.dashboardURL())
	case menuCopyLAN:
		t.copyURL(t.lanURL())
	case menuRestart:
		go t.restart()
	case menuStartup:
		t.toggleAutostart()
	case menuQuit:
		t.quit()
	}
}

func (t *tray) startServer() {
	inst, err := app.Start(app.Options{
		ConfigPath: t.cfgPath,
		Listen:     t.listen,
		Version:    t.version,
		Logf:       log.Printf,
	})

	t.mu.Lock()
	t.inst = inst
	if err != nil {
		t.status = "not running: " + err.Error()
	} else {
		t.status = "running on " + inst.BaseURL()
	}
	status := t.status
	t.mu.Unlock()

	if err != nil {
		log.Printf("tray: start: %v", err)
		t.updateIcon()
		t.balloon("webtop failed to start", err.Error(), niifError)
		return
	}
	t.updateIcon()
	t.balloon("webtop is running", status, niifInfo)

	go func(inst *app.Instance) {
		waitErr := inst.Wait()
		t.mu.Lock()
		current := t.inst == inst
		t.mu.Unlock()
		if !current {
			return // deliberate restart or quit
		}
		if waitErr == nil {
			return
		}
		log.Printf("tray: server stopped: %v", waitErr)
		t.mu.Lock()
		t.status = "stopped: " + waitErr.Error()
		t.mu.Unlock()
		t.updateIcon()
		t.balloon("webtop stopped", waitErr.Error(), niifError)
	}(inst)
}

func (t *tray) restart() {
	t.mu.Lock()
	old := t.inst
	t.inst = nil
	t.mu.Unlock()

	if old != nil {
		if err := old.Close(); err != nil {
			log.Printf("tray: close during restart: %v", err)
		}
	}
	log.Print("tray: restarting")
	t.startServer()
}

func (t *tray) quit() {
	t.mu.Lock()
	inst := t.inst
	t.inst = nil
	t.mu.Unlock()

	if inst != nil {
		_ = inst.Close()
	}
	postMessage(uintptr(t.hwnd), wmClose, 0, 0)
}

func (t *tray) statusText() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.status == "" {
		return appTitle
	}
	return appTitle + " — " + t.status
}

func (t *tray) dashboardURL() string {
	t.mu.Lock()
	inst := t.inst
	t.mu.Unlock()
	if inst == nil {
		return ""
	}
	return inst.LoginURL()
}

// lanURL is the same login URL with the first usable LAN address substituted,
// so it can be pasted into another device's browser.
func (t *tray) lanURL() string {
	t.mu.Lock()
	inst := t.inst
	t.mu.Unlock()
	if inst == nil {
		return ""
	}
	_, port, err := net.SplitHostPort(inst.Addr())
	if err != nil {
		return ""
	}
	ip := primaryIPv4()
	if ip == "" {
		return ""
	}
	u := "http://" + net.JoinHostPort(ip, port)
	if tok := inst.Token(); tok != "" {
		u += "/?token=" + url.QueryEscape(tok)
	}
	return u
}

func (t *tray) openDashboard() {
	url := t.dashboardURL()
	if url == "" {
		messageBox(appTitle, "The panel is not running. Use Restart in the tray menu.", mbIconInfo)
		return
	}
	if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start(); err != nil {
		log.Printf("tray: open dashboard: %v", err)
		messageBox(appTitle, "Could not open the dashboard: "+err.Error(), mbIconError)
	}
}

func (t *tray) copyURL(url string) {
	if url == "" {
		return
	}
	if err := copyToClipboard(url); err != nil {
		log.Printf("tray: copy url: %v", err)
		return
	}
	t.balloon(appTitle, "Copied "+url, niifInfo)
}

// copyToClipboard shells out to the OS clip tool. The Win32 clipboard API needs
// GlobalAlloc + a uintptr-to-pointer round trip, which go vet (rightly) flags;
// clip.exe keeps the code vet-clean at the cost of one short-lived process.
func copyToClipboard(text string) error {
	cmd := exec.Command("clip")
	cmd.Stdin = strings.NewReader(text)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("clip.exe: %w", err)
	}
	return nil
}

func (t *tray) toggleAutostart() {
	on := !autostartEnabled()
	if err := setAutostart(on, t.cfgPath, t.listen); err != nil {
		log.Printf("tray: autostart: %v", err)
		messageBox(appTitle, "Could not update the start-with-Windows entry: "+err.Error(), mbIconError)
		return
	}
	if on {
		t.balloon(appTitle, "webtop will start when you sign in", niifInfo)
	} else {
		t.balloon(appTitle, "webtop will no longer start automatically", niifInfo)
	}
}

func autostartEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(autostartValue)
	return err == nil
}

func setAutostart(on bool, cfgPath, listen string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()

	if !on {
		if err := k.DeleteValue(autostartValue); err != nil && err != registry.ErrNotExist {
			return err
		}
		return nil
	}

	self, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := fmt.Sprintf("%q -config %q", self, cfgPath)
	if listen != "" {
		cmd += fmt.Sprintf(" -listen %q", listen)
	}
	// The log path is intentionally left at its default so a sign-in launch is
	// still diagnosable.
	return k.SetStringValue(autostartValue, cmd)
}

// primaryIPv4 returns the first plausible LAN address, preferring private
// ranges and skipping loopback, link-local and virtual adapters.
func primaryIPv4() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	var fallback string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipNet.IP.To4()
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			if ip[0] == 10 || (ip[0] == 192 && ip[1] == 168) || (ip[0] == 172 && ip[1] >= 16 && ip[1] <= 31) {
				return ip.String()
			}
			if fallback == "" {
				fallback = ip.String()
			}
		}
	}
	return fallback
}

func (t *tray) baseNotifyData(flags uint32, tip string) notifyIconData {
	d := notifyIconData{
		cbSize:           notifyIconDataSize(),
		hWnd:             t.hwnd,
		uID:              tipID,
		uFlags:           flags,
		uCallbackMessage: wmTray,
		hIcon:            t.hIcon,
	}
	if tip != "" {
		u, err := windows.UTF16FromString(tip)
		if err == nil {
			copy(d.szTip[:], u)
		}
	}
	return d
}

func (t *tray) addIcon() error {
	d := t.baseNotifyData(nifMessage|nifIcon|nifTip, t.statusText())
	return shellNotifyIcon(nimAdd, &d)
}

func (t *tray) updateIcon() {
	d := t.baseNotifyData(nifMessage|nifIcon|nifTip, t.statusText())
	if err := shellNotifyIcon(nimModify, &d); err != nil {
		log.Printf("tray: update icon: %v", err)
	}
}

func (t *tray) balloon(title, text string, flags uint32) {
	d := t.baseNotifyData(nifInfo, "")
	d.dwInfoFlags = flags
	if u, err := windows.UTF16FromString(title); err == nil {
		copy(d.szInfoTitle[:], u)
	}
	if u, err := windows.UTF16FromString(text); err == nil {
		copy(d.szInfo[:], u)
	}
	if err := shellNotifyIcon(nimModify, &d); err != nil {
		log.Printf("tray: balloon: %v", err)
	}
}

func (t *tray) removeIcon() {
	d := t.baseNotifyData(0, "")
	_ = shellNotifyIcon(nimDelete, &d)
}
