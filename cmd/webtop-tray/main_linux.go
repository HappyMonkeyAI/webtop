//go:build linux

// Command webtop-tray is an optional desktop launcher for webtop. On Linux it
// places a StatusNotifierItem in the desktop tray and controls the per-user
// systemd unit that owns the server, so the tray itself never samples the host.
package main

import (
	"context"
	_ "embed"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/getlantern/systray"

	"github.com/HappyMonkeyAI/webtop/internal/config"
)

//go:embed icon.png
var iconPNG []byte

var version = "dev"

type linuxTray struct {
	cfg     config.Config
	cfgErr  error
	service string
	logFile *os.File

	statusItem  *systray.MenuItem
	urlItem     *systray.MenuItem
	openItem    *systray.MenuItem
	copyItem    *systray.MenuItem
	copyLANItem *systray.MenuItem
	actionItem  *systray.MenuItem
	restartItem *systray.MenuItem
	quitItem    *systray.MenuItem

	refresh chan struct{}
}

func main() {
	cfgPath := flag.String("config", "webtop.json", "config file (missing file uses defaults)")
	listen := flag.String("listen", "", "override listen address, e.g. 127.0.0.1:8787")
	logPath := flag.String("log", "", "diagnostic log file (empty logs to stderr)")
	service := flag.String("service", "webtop", "systemd --user unit that serves the panel")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println("webtop-tray", version)
		return
	}

	abs, err := filepath.Abs(*cfgPath)
	if err == nil {
		*cfgPath = abs
	}

	t := &linuxTray{service: *service, refresh: make(chan struct{}, 1)}
	t.openLog(*logPath)
	defer t.closeLog()

	t.cfg, t.cfgErr = config.Load(*cfgPath, *listen)
	if t.cfgErr != nil {
		log.Printf("tray: config: %v", t.cfgErr)
	}

	systray.Run(t.onReady, func() {})
}

func (t *linuxTray) openLog(path string) {
	if path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		log.Printf("tray: log directory: %v", err)
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		log.Printf("tray: log file: %v", err)
		return
	}
	t.logFile = f
	log.SetOutput(f)
	log.SetFlags(log.LstdFlags)
	log.Printf("webtop-tray %s starting (service %s)", version, t.service)
}

func (t *linuxTray) closeLog() {
	if t.logFile != nil {
		log.Print("webtop-tray stopped")
		_ = t.logFile.Close()
	}
}

func (t *linuxTray) onReady() {
	systray.SetIcon(iconPNG)
	systray.SetTooltip("webtop")

	t.statusItem = systray.AddMenuItem("webtop: checking service…", "systemd user service state")
	t.statusItem.Disable()
	t.urlItem = systray.AddMenuItem("", "dashboard address")
	t.urlItem.Disable()
	systray.AddSeparator()
	t.openItem = systray.AddMenuItem("Open dashboard", "open the dashboard in your browser")
	t.copyItem = systray.AddMenuItem("Copy dashboard URL", "copy the URL including the token")
	t.copyLANItem = systray.AddMenuItem("Copy LAN URL", "copy the URL for another device")
	systray.AddSeparator()
	t.actionItem = systray.AddMenuItem("Start service", "start the webtop systemd user service")
	t.restartItem = systray.AddMenuItem("Restart service", "restart the webtop systemd user service")
	systray.AddSeparator()
	t.quitItem = systray.AddMenuItem("Quit", "close this tray icon; the service keeps running")

	if t.cfgErr != nil {
		t.setStatus("config error: " + t.cfgErr.Error())
	}

	go t.clickLoop(t.openItem, t.openDashboard)
	go t.clickLoop(t.copyItem, func() { t.copyURL(t.loginURL()) })
	go t.clickLoop(t.copyLANItem, func() { t.copyURL(t.lanURL()) })
	go t.clickLoop(t.actionItem, t.toggleService)
	go t.clickLoop(t.restartItem, func() { t.serviceCommand("restart") })
	go t.clickLoop(t.quitItem, systray.Quit)

	go t.monitor()
}

func (t *linuxTray) clickLoop(item *systray.MenuItem, fn func()) {
	for range item.ClickedCh {
		go fn()
	}
}

func (t *linuxTray) monitor() {
	t.refreshStatus()
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			t.refreshStatus()
		case <-t.refresh:
			t.refreshStatus()
		}
	}
}

func (t *linuxTray) requestRefresh() {
	select {
	case t.refresh <- struct{}{}:
	default:
	}
}

func (t *linuxTray) setStatus(text string) {
	if t.statusItem != nil {
		t.statusItem.SetTitle(text)
	}
}

// refreshStatus asks systemd for the unit state, then probes the panel's
// unauthenticated health endpoint so a started-but-broken server is visible.
func (t *linuxTray) refreshStatus() {
	load, active, err := t.serviceState()
	switch {
	case err != nil && load == "":
		t.setStatus("webtop: service state unavailable")
		t.setInstalled(false)
	case load == "not-found":
		t.setStatus("webtop: service not installed")
		t.setInstalled(false)
	case active == "active":
		if t.healthy() {
			t.setStatus("webtop: active, dashboard ready")
		} else {
			t.setStatus("webtop: active, dashboard not answering")
		}
		t.setInstalled(true)
		t.actionItem.SetTitle("Stop service")
	default:
		state := active
		if state == "" {
			state = load
		}
		if state == "" {
			state = "unknown"
		}
		t.setStatus("webtop: " + state)
		t.setInstalled(true)
		t.actionItem.SetTitle("Start service")
	}
	t.updateURLs()
}

func (t *linuxTray) setInstalled(installed bool) {
	if installed {
		t.actionItem.Enable()
		t.restartItem.Enable()
		return
	}
	t.actionItem.Disable()
	t.restartItem.Disable()
}

func (t *linuxTray) updateURLs() {
	if t.urlItem == nil {
		return
	}
	display := t.baseURL()
	if t.cfgErr != nil || display == "" {
		t.urlItem.SetTitle("no dashboard address")
		return
	}
	t.urlItem.SetTitle(display)
	if t.lanURL() == "" {
		t.copyLANItem.Hide()
	} else {
		t.copyLANItem.Show()
	}
}

func (t *linuxTray) serviceState() (load, active string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, cmdErr := exec.CommandContext(ctx, "systemctl", "--user", "show",
		"-p", "LoadState", "-p", "ActiveState", "--value", t.service).Output()
	if cmdErr != nil && len(out) == 0 {
		return "", "", cmdErr
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) > 0 {
		load = strings.TrimSpace(lines[0])
	}
	if len(lines) > 1 {
		active = strings.TrimSpace(lines[1])
	}
	return load, active, cmdErr
}

func (t *linuxTray) healthy() bool {
	base := t.baseURL()
	if base == "" {
		return false
	}
	client := &http.Client{Timeout: 900 * time.Millisecond}
	resp, err := client.Get(base + "/healthz")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func (t *linuxTray) toggleService() {
	_, active, _ := t.serviceState()
	if active == "active" {
		t.serviceCommand("stop")
		return
	}
	t.serviceCommand("start")
}

func (t *linuxTray) serviceCommand(verb string) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	log.Printf("tray: systemctl --user %s %s", verb, t.service)
	out, err := exec.CommandContext(ctx, "systemctl", "--user", verb, t.service).CombinedOutput()
	if err != nil {
		log.Printf("tray: %s: %v: %s", verb, err, strings.TrimSpace(string(out)))
		t.setStatus("webtop: " + verb + " failed")
		return
	}
	t.requestRefresh()
}

func (t *linuxTray) openDashboard() {
	u := t.loginURL()
	if u == "" {
		t.setStatus("webtop: no dashboard address")
		return
	}
	for _, candidate := range [][]string{
		{"xdg-open", u},
		{"gio", "open", u},
		{"sensible-browser", u},
	} {
		if _, err := exec.LookPath(candidate[0]); err != nil {
			continue
		}
		if err := exec.Command(candidate[0], candidate[1:]...).Start(); err != nil {
			log.Printf("tray: open dashboard with %s: %v", candidate[0], err)
			continue
		}
		return
	}
	t.setStatus("webtop: no browser opener (xdg-open/gio)")
}

func (t *linuxTray) copyURL(u string) {
	if u == "" {
		t.setStatus("webtop: nothing to copy")
		return
	}
	if err := copyToClipboard(u); err != nil {
		log.Printf("tray: copy: %v", err)
		t.setStatus("webtop: copy failed")
		return
	}
	t.setStatus("webtop: URL copied")
	t.requestRefresh()
}

func (t *linuxTray) baseURL() string {
	if t.cfgErr != nil {
		return ""
	}
	host, port, err := net.SplitHostPort(t.cfg.Listen)
	if err != nil || port == "" {
		return ""
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}

func (t *linuxTray) loginURL() string {
	base := t.baseURL()
	if base == "" {
		return ""
	}
	if t.cfg.Token == "" {
		return base + "/"
	}
	return base + "/?token=" + url.QueryEscape(t.cfg.Token)
}

// lanURL builds a URL for another device. It is empty when the server binds
// loopback only; for a wildcard bind it substitutes the first usable LAN IPv4.
func (t *linuxTray) lanURL() string {
	if t.cfgErr != nil {
		return ""
	}
	host, port, err := net.SplitHostPort(t.cfg.Listen)
	if err != nil || port == "" {
		return ""
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = primaryIPv4()
	} else if isLoopbackHost(host) {
		return ""
	}
	if host == "" {
		return ""
	}
	u := "http://" + net.JoinHostPort(host, port) + "/"
	if t.cfg.Token != "" {
		u += "?token=" + url.QueryEscape(t.cfg.Token)
	}
	return u
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func primaryIPv4() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, addr := range addrs {
		ipnet, ok := addr.(*net.IPNet)
		if !ok || ipnet.IP.IsLoopback() || ipnet.IP.To4() == nil {
			continue
		}
		if ipnet.IP.IsLinkLocalUnicast() {
			continue
		}
		return ipnet.IP.String()
	}
	return ""
}
