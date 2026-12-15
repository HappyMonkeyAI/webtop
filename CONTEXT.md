# webtop context

## Source-of-truth hierarchy

1. Live code and tests once implemented.
2. This file for rules, stack, and architecture intent.
3. `docs/adr/` for durable decisions.
4. `docs/plans/` for work breakdowns; plans are guidance once code diverges.
5. `research/` for external references only.

If docs and code conflict, inspect the code, update the docs, and add or adjust an ADR.

## Product

webtop is a read-only remote telemetry panel: a small agent runs on the monitored host and serves a configurable dashboard to a browser on another device over the LAN. It is a monitoring tool, not a control surface — no remote shell, no process killing, no file access.

Non-goals:

- No accounts, database, alerting service, or cloud dependency.
- No Electron/WPF desktop widgets, and no tray UI inside the core binary. A tray
  exists only as the optional launcher `cmd/webtop-tray`: Win32 on Windows
  (ADR 0005), StatusNotifierItem plus `systemctl --user` control on Linux
  (ADR 0007).
- No mutation of host state.

## Stack and runtime assumptions

- **Go 1.27+**, one binary, `net/http` + `go:embed`, functional dependencies: `github.com/shirou/gopsutil/v4` and `golang.org/x/sys` (Windows battery via `GetSystemPowerStatus`).
- **Entry points**: `cmd/webtop` is the headless server and the only entry point that matters for serving. `cmd/webtop-tray` is optional: on Windows it runs the server in-process behind a notification-area icon (ADR 0005); on Linux it controls the `webtop.service` user unit through `systemctl --user` and does not bind a port (ADR 0007). Both reuse `internal/config`; the Windows tray also calls `internal/app`.
- **Frontend**: vanilla HTML/CSS/JS in `web/`, embedded at build time. No framework, no bundler, no npm in the shipped path.
- **Config**: `webtop.json` (path via `-config`), env overrides `WEBTOP_LISTEN`, `WEBTOP_TOKEN`.
- **Windows is the primary desktop target; Linux is a supported host.** gopsutil supplies the portable counters on both. Build-tagged collectors add native Linux sources: hwmon sensors, `amdgpu` sysfs, diskstats per-volume I/O and `/sys/class/power_supply` battery (ADR 0006). macOS gets the portable counters only.
- **cgo is confined to the Linux tray.** The core stays `CGO_ENABLED=0`; `cmd/webtop-tray` on Linux needs GTK3/AppIndicator and is built by `scripts/build-linux-toolbox.sh` inside a Fedora toolbox, then installed on the host (ADR 0007).
- **GPU**: NVIDIA via a long-lived `nvidia-smi --query-gpu ... -l 1` child process. On Linux, when `nvidia-smi` is absent, AMD GPUs are read from `amdgpu` sysfs (busy, VRAM, hwmon temperature/power/fan, DPM clocks) and marked `via: "amdgpu"`. The panel is disabled automatically when neither source exists.
- **Sensors** are off by default. Windows optionally scrapes LibreHardwareMonitor; Linux reads `/sys/class/hwmon` directly (no daemon, `sensors.url` ignored).
- **SSE**: `hello` carries the sanitised config and the most recent 60 samples; each `tick` carries one sample. Ring history stays in memory (default 300).
- **Battery** is read on Windows (`GetSystemPowerStatus`) and Linux (`/sys/class/power_supply/BAT*`); platforms with neither omit it.
- **Theming and layout are client-side.** All colours are CSS variables in `web/style.css` under `[data-theme=…]` blocks; the theme, card order, per-card ⚙ settings and show/hide state live in `localStorage`, never on the server. Export/import moves them between browsers as a file the viewer downloads or picks; critical flags are visual only (card outline, tab title, favicon) and `?kiosk=1` hides the editing controls. Sparkline colours read the variables at draw time so new palettes need no JS changes.
- **Panels are a registry.** `PANELS` in `web/app.js` declares each card's title, markup, `opts` (its ⚙ settings) and `render`; elements tagged `data-opt` are shown or hidden by those settings. A new stat is a sample field plus a `kv(...)` row tied to an option.
- **Host time.** Each sample's `host` carries `time_ms`, `tz_offset_s` and `tz`; the browser measures skew from live ticks only (never replayed history) and renders host time by shifting into UTC.
- **System** is a core panel (on by default) carrying static inventory; its pointer is reused between ticks, process count refreshes every 10 s.

## Non-negotiables

- No database and no disk writes for telemetry; history lives in fixed-size in-memory ring buffers.
- Collectors must not sample while zero SSE clients are connected. Enabled-by-default means cheap; expensive panels (processes, sensors, battery) ship off.
- Never bind a non-loopback address without a configured token.
- No new dependencies, commits, pushes, or secrets unless the owner asks.
- Do not copy DeskStats code (GPLv3); borrow metric and UX ideas only.
- No elevated operations from agents; the owner runs firewall and Task Scheduler installs.

## Workflow protocols

- **Manifest mode** is the default for this prototype. Coordination scripts (`scripts/tasks.py`, `scripts/lock.py`) are not initialised on this Windows host yet, so a single agent owns the working tree; do not hand-edit `.agent-tasks.json` if it appears.
- **Branch mode** when parallel lanes are opened later: work in `.worktrees/<task-id>` on `agent/<task-id>` branches with non-overlapping file ownership.
- Update docs in the same change as code. Record architecture changes as ADRs, not prose.

## Resolved architecture decisions

- [0001 — Single Go binary](docs/adr/0001-single-binary-go.md)
- [0002 — SSE instead of WebSocket](docs/adr/0002-sse-over-websocket.md)
- [0003 — Optional LibreHardwareMonitor sensors](docs/adr/0003-optional-sensor-helper.md)
- [0004 — LAN bind with shared token](docs/adr/0004-lan-token-auth.md)
- [0005 — Optional Windows tray launcher](docs/adr/0005-tray-launcher.md)
- [0006 — Native Linux collectors](docs/adr/0006-linux-collectors.md)
- [0007 — Linux tray and toolbox build](docs/adr/0007-linux-tray-and-toolbox-build.md)

## What not to do

- Do not add a JS framework, ORM, message broker, or metrics database "for later".
- Do not sample sensors to populate a panel that is disabled in config.
- Do not assume the viewer is trusted: token check applies to every route and event stream.
- Do not claim the app works from the notebook until it has been opened from the notebook.
