# 0005 — Optional Windows tray launcher

Date: 2026-11-30
Status: accepted; extended for Linux by ADR 0007

## Context

The owner runs the panel on a Windows 11 laptop and wants it reachable without
keeping a terminal open. In practice the server was started by hand, then
disappeared with the console, and the browser reported the address as
unreachable. `CONTEXT.md` listed "no system-tray UI" as a non-goal, written when
the only expected entry point was a headless server started at logon.

Two constraints shaped the options:

- The usual Go tray libraries (`getlantern/systray`, `fyne.io/systray`,
  `energye/systray`) need cgo and a C toolchain. This host has `CGO_ENABLED=0`
  and no `gcc`, `clang`, or mingw, so those cannot build here at all.
- The core binary must stay headless: it is started at logon, has no console,
  and is normally read from another device on the LAN.

## Decision

- `cmd/webtop` stays the primary entry point: headless, console-friendly,
  cross-platform, and free of any windowing code.
- A second, optional binary `cmd/webtop-tray` (Windows only) runs the same server
  in-process and adds a notification-area icon with **Open dashboard**,
  **Copy dashboard URL**, **Copy LAN URL**, **Restart**, **Start with Windows**
  and **Quit**.
- The serving logic moved into `internal/app` (`Start`, `Instance.Close`,
  `BaseURL`, `LoginURL`, `Run`) so both binaries share exactly one implementation.
  The socket is bound synchronously, so a port clash is reported instead of
  ending in a background log line.
- No cgo and no new module: the tray talks to `user32`, `shell32` and `kernel32`
  through lazy procs from `golang.org/x/sys/windows`, which was already a direct
  dependency. Struct layouts that must match Win32 (`WNDCLASSEX`, `MSG`,
  `NOTIFYICONDATA`) are asserted by a test.
- The icon is a generated 16/32/48 px ICO embedded with `go:embed`; the tray
  never ships files beside the exe.
- Autostart is a per-user `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
  value named `webtop-tray`, toggled from the menu.
  `scripts/install-task.ps1` (Task Scheduler, restart-on-failure) stays available
  for owners who want supervision rather than a logon launch.
- The tray writes lifecycle lines only — start, stop, errors — to
  `%LOCALAPPDATA%\webtop\webtop-tray.log`; `-log ""` disables it. Samples still
  never touch disk.
- A `Local\` named mutex keeps one copy running; launching it again posts a
  broadcast that asks the running copy to open the dashboard.

## Consequences

- The "no tray UI" non-goal is narrowed to "no tray UI in the core binary".
  `CONTEXT.md` is updated in the same change, as the repo rules require.
- The tray is built with `-H=windowsgui`, so it has no console output. Startup
  failures surface as a balloon notification plus the log file, and a bind
  failure keeps the icon alive so **Restart** can be tried after fixing config.
- Windows-only surface: the package is behind a build tag with a stub for other
  platforms, and `scripts/build.ps1` skips it off Windows.
- **Copy URL** puts a token-bearing URL on the clipboard. That is the point for
  the owner's single-user machine, but it is a leak path if the clipboard is
  shared, so the menu labels say exactly what is copied.
- The tray icon does not survive an Explorer restart by itself; the window
  handles `TaskbarCreated` and re-adds the icon.
