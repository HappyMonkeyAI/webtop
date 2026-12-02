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
  exists only as the optional Windows launcher `cmd/webtop-tray` (ADR 0005).
- No mutation of host state.

## Stack and runtime assumptions

- **Go 1.27+**, one binary, `net/http` + `go:embed`, functional dependencies: `github.com/shirou/gopsutil/v4` and `golang.org/x/sys` (Windows battery via `GetSystemPowerStatus`).
- **Entry points**: `cmd/webtop` is the headless server and the only entry point that matters for serving; `cmd/webtop-tray` is an optional Windows-only launcher with a notification-area icon (ADR 0005). Both call `internal/app`, which owns config loading, binding and shutdown.
- **Frontend**: vanilla HTML/CSS/JS in `web/`, embedded at build time. No framework, no bundler, no npm in the shipped path.
- **Config**: `webtop.json` (path via `-config`), env overrides `WEBTOP_LISTEN`, `WEBTOP_TOKEN`.
- **Windows host is the primary target.** gopsutil keeps Linux/macOS viable. LibreHardwareMonitor sensors and battery are Windows-relevant; sensors are off by default.
- **GPU**: NVIDIA via a long-lived `nvidia-smi --query-gpu ... -l 1` child process; panel is disabled automatically when the binary is absent.
- **SSE**: `hello` carries the sanitised config and the most recent 60 samples; each `tick` carries one sample. Ring history stays in memory (default 300).
- **Battery** is read on Windows only (`GetSystemPowerStatus`); other platforms omit it.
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

## What not to do

- Do not add a JS framework, ORM, message broker, or metrics database "for later".
- Do not sample sensors to populate a panel that is disabled in config.
- Do not assume the viewer is trusted: token check applies to every route and event stream.
- Do not claim the app works from the notebook until it has been opened from the notebook.
