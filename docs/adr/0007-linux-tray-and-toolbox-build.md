# 0007 — Linux tray and toolbox build

Date: 2026-12-11
Status: accepted

## Context

ADR 0005 made the tray a Windows-only launcher. On Linux the panel is served by
`webtop.service` under `systemd --user`, and its entry point was a browser
bookmark. The owner wanted the same convenience as Windows: see whether the
dashboard is up, open it, copy the URL, and start or stop the service.

The obstacles were packaging, not design:

- A Linux tray needs cgo plus the GTK3 and Ayatana AppIndicator development
  headers. Installing those on the host would be a host-wide package change,
  and the host is intentionally kept clean.
- The tray must run on the host, not in a container: it needs the host session
  bus, the X11 display, and `systemctl --user`. The telemetry server also reads
  host `/sys` and `/proc`.
- Deepin 25 runs `dde-shell`, whose tray surface may not render every
  StatusNotifierItem even when it registers correctly.

## Decision

- Keep `cmd/webtop` headless and `CGO_ENABLED=0`. It remains the only process
  that serves the dashboard.
- `cmd/webtop-tray` gets a Linux implementation (`main_linux.go`,
  `clipboard_linux.go`) behind the same package. It does **not** serve
  in-process, unlike Windows: it controls the existing `webtop.service` unit
  through `systemctl --user` and probes `/healthz` for readiness.
- Use `github.com/getlantern/systray` for the Linux StatusNotifierItem. It
  exposes the menu over D-Bus, and its cgo GTK clipboard path lets **Copy
  dashboard URL** work. This adds the first cgo dependency, confined to the
  tray package and to Linux builds.
- Build both binaries with `scripts/build-linux-toolbox.sh` in a dedicated
  Fedora toolbox (`webtop-build`). The script installs `golang`, `gtk3-devel`
  and `libayatana-appindicator-gtk3-devel` inside the container only, builds
  with `GOTOOLCHAIN=go1.27.5` and `-p=2`, and installs the core and tray into
  `~/.local/bin`. Windows and Darwin cross-builds remain sanity checks; they run
  in the same container with `CGO_ENABLED=0`.
- The tray reuses `internal/config`, so `-config` points at the same JSON as the
  service. Menu entries: service state and URL (display only), **Open
  dashboard**, **Copy dashboard URL**, **Copy LAN URL**, **Start/Stop service**,
  **Restart service**, **Quit**. `-service` changes the unit name; `-log`
  enables a diagnostic log.

## Consequences

- The core binary stays static and cgo-free. Only `webtop-tray` links against
  GTK3/AppIndicator at runtime; a host that never runs the tray needs no
  development headers.
- The Linux tray is a controller, not a server. Quitting it leaves the dashboard
  running, and the unit's restart policy still owns supervision.
- `getlantern/systray` writes a temporary icon file and registers
  `org/ayatana/NotificationItem/systray` on the session bus. On the tested
  Deepin 25 X11 session the item appeared in `RegisteredStatusNotifierItems`,
  reported `Status=Active` with a working D-Bus menu, but `dde-shell` did not
  draw it in the dock (`TrayManager1.TrayIcons` stayed empty). The menu's
  **Restart service** action was verified to change the unit's `MainPID`.
- Therefore the tray is useful on StatusNotifier hosts that render AppIndicator
  items (for example KDE), but it is not a reliable Deepin 25 dock icon. The
  fallback is the supported path: `systemctl --user enable --now webtop` plus a
  browser bookmark or desktop launcher pointing at the token URL.
- The toolbox script is Linux-build tooling only. `scripts/build.ps1` still owns
  the Windows build and continues to skip the tray when not on Windows.
