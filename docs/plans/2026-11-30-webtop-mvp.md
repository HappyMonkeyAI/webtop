# webtop MVP plan — 2026-11-30

## Objective

A single Go binary on the Windows host that serves a configurable, glass-card telemetry panel over the LAN, viewable from the notebook, with core + GPU panels live and optional panels off by default.

Acceptance for the MVP: leave it running with the notebook viewing it for 10 minutes; RSS ≤ 25 MB, idle CPU ≤ 1% on the host, all enabled panels updating, disabled panels absent, unauthorised requests rejected, and no telemetry written to disk.

## Status (2026-11-30)

Slices 0–5 complete and verified through the API/SSE and a headless-Chrome render on the Windows host. Packaging (slice 6) scripts exist; the notebook V3 soak is the only unrun gate.

Measured with viewer attached, 1 s cadence, default panels: ~17–18 MB RSS, below the 15.6 ms Windows CPU-time resolution over a 6 s session. All panels + process scan every 5 s: ~55 MB, 0.28 s CPU over ~10 s. No viewer: 17 MB and no measurable CPU over 10 s. Binary: 7.8 MB stripped.

Verified: `/healthz` open; `/` 401 without token; `/?token=` 302 + cookie; cookie, query and `X-Webtop-Token` all authorise the API; SSE `hello` + ~1 tick/s with real RTX 5090, 24 cores, C:/D: volumes, battery, processes and network; LAN bind without token (and with the example token) exits 1 with a clear error; missing `nvidia-smi` degrades to CPU-only.

Dashboard render verified 2026-11-30 in headless Chrome (CDP screenshot after 7 s live): header showed host, uptime and `LIVE`; cards CPU (per-core bars, 24 cores / 2700 MHz), Memory ring, Disks (read 2.4 MB/s, write 6.6 MB/s, C:/D: usage), Network (Ethernet 2, Wi-Fi, vEthernet), GPU (RTX 5090 Laptop, VRAM 747/23.9 GB, 33 °C, 14 W) and Clock all populated correctly.

Not yet verified: the 10-minute notebook soak over LAN (V3).

## Architecture

```
host                                 notebook
┌──────────────────────────────┐     ┌──────────────┐
│ webtop.exe                   │     │ browser      │
│  collectors ─► hub ─► SSE    │◄────│ index.html   │
│  (goroutine per enabled      │ HTTP│ app.js       │
│   group, own cadence)        │     │ style.css    │
│  ring buffers (300 samples)  │     └──────────────┘
│  embedded web/ via go:embed  │
└──────────────────────────────┘
   nvidia-smi (persistent)  ◄── only when GPU panel enabled
   LHM :8085/data.json      ◄── only when sensors panel enabled
```

- **No sampling without viewers.** The hub starts a group's ticker on first SSE client; stops it on last disconnect (with one flush grace tick).
- **One goroutine per group.** CPU/mem/disk/net share a 1 s ticker; GPU streams via `nvidia-smi -l 1`; processes 5 s; sensors 5 s; battery/clock piggyback on the 1 s tick.
- **History is in memory.** Fixed arrays per series; sent once in `hello`, appended per `tick`. No DB, no files.

## Repo layout

```
cmd/webtop/main.go            flags, config load, server start
internal/config/config.go     JSON config, defaults, validation, env overrides
internal/collect/{cpu,mem,disk,net,gpu,proc,battery,sensors,clock}.go
internal/collect/collect.go   Sample types + group interface
internal/hub/hub.go           tickers, ring buffers, SSE fan-out, idle stop
internal/server/server.go     routes, auth middleware, gzip, headers
web/index.html, app.js, style.css
scripts/build.ps1             go build + optional version stamp
scripts/install-task.ps1      Task Scheduler entry (owner runs)
scripts/firewall.ps1          inbound rule for 8787 (owner runs elevated)
webtop.example.json
```

## Config (`webtop.json`)

```json
{
  "listen": "0.0.0.0:8787",
  "token": "change-me",
  "interval_ms": 1000,
  "history": 300,
  "panels": {
    "cpu": true, "memory": true, "disk": true, "network": true,
    "gpu": true, "processes": false, "sensors": false, "battery": false, "clock": true
  },
  "processes": { "top": 8 },
  "gpu": { "provider": "nvidia-smi" },
  "sensors": { "url": "http://127.0.0.1:8085/data.json" }
}
```

Validation: `interval_ms` 250–10000, `history` 30–3600, token required for non-loopback listen, and the example token `change-me` rejected off-loopback. `-listen` and `WEBTOP_LISTEN` override the file; the flag wins and is applied before validation. Missing file = defaults; unknown keys warn on stderr.

## HTTP surface

| Route | Purpose |
| --- | --- |
| `GET /` | Embedded UI (sets cookie when `?token=` present, then 302 to `/`) |
| `GET /healthz` | Liveness, no auth |
| `GET /api/config` | Sanitised config (no token), panel list and cadences |
| `GET /api/snapshot` | Latest sample only (`null` while nobody is viewing; history goes in `hello`) |
| `GET /events` | SSE: `hello` with the last 60 samples, then `tick` at the configured interval |

Sample shape (one `tick` payload, groups omitted when disabled):

```json
{
  "t": 1796040184,
  "host": {"name":"...", "os":"Microsoft Windows 11 Home 26H2", "uptime_s":1234},
  "cpu": {"total":12.4, "per_core":[3,15], "cores":24, "mhz":4200},
  "mem": {"total":..., "used":..., "available":..., "used_pct":..., "swap_used":..., "swap_pct":...},
  "disk": {"volumes":[{"mount":"C:","total":...,"free":...,"used_pct":...}], "read_bps":..., "write_bps":...},
  "net": {"interfaces":[{"name":"Wi-Fi","rx_bps":...,"tx_bps":...,"rx_total":...,"tx_total":...}]},
  "gpu": {"name":"RTX 5090 Laptop","util":31,"vram_used_mb":768,"vram_total_mb":24463,
          "temp_c":61,"power_w":84,"fan_pct":40,"core_mhz":...,"mem_mhz":...},
  "procs": [{"name":"...","pid":1,"cpu":2.1,"rss":...}],
  "battery": {"pct":97,"ac":true,"state":"..."},
  "sensors": {"temps":[{"label":"CPU Package","c":...}], "fans":[{"label":"CPU Fan","rpm":1200}]}
}
```

## UI

- Fixed responsive CSS grid of glass cards on a dark backdrop; accent colour shifts green→amber→red at per-metric thresholds.
- Canvas sparklines, 300-point client ring clipped to the server history cap.
- Panels come from `/api/config`; disabled groups never render.
- Header: host name, uptime, clock, connection badge (live / reconnecting / stale when the last tick is >3 × interval old / offline / paused).
- `visibilitychange` closes the EventSource when the tab is hidden and reopens on return.

## Slices

### Slice 0 — Toolchain and scaffold — done 2026-11-30
- Install Go (winget), `go mod init`, embed placeholder UI, protocol docs committed to disk (not git).
- Acceptance: `go build` runs; `git status` shows only intended files.

### Slice 1 — Core server and auth — done 2026-11-30
- Config load/validate, embedded static server, token cookie flow, `/healthz`, `/api/config`, gzip, security headers.
- Acceptance: unauthorised `curl` gets 401; `/?token=` sets cookie; `curl -N /events` returns a heartbeat `hello`.

### Slice 2 — Core collectors and UI — done 2026-11-30 (API + headless Chrome render verified)
- CPU (total + per-core), memory, per-volume disk capacity/I/O, per-adapter network, uptime; ring buffers and `hello` history; glass cards with sparklines.
- Acceptance: values match Task Manager within a few percent over 60 s; no sampling with no viewers (verify via process CPU).

### Slice 3 — GPU — done 2026-11-30
- Persistent `nvidia-smi -l 1` reader with reconnect, parse CSV, GPU card; auto-disable when binary missing.
- Acceptance: RTX 5090 values plausible under load; killing `nvidia-smi` mid-run recovers.

### Slice 4 — Optional panels (off by default) — done 2026-11-30
- Top-N processes (5 s, CPU baseline warm-up), battery, clock/uptime card. Enabled only via config.
- Acceptance: with all off, no extra goroutines/subprocesses (goroutine count and CPU check).

### Slice 5 — Optional LHM sensors — done 2026-11-30
- Scrape and map LHM `data.json`, backoff when down, "unavailable" UI state.
- Acceptance: with LHM running, CPU package temp and fan RPM appear; with LHM stopped, panel degrades without failing ticks.

### Slice 6 — Packaging and LAN verification — scripts done; notebook soak pending
- `scripts/build.ps1`, Task Scheduler install script, firewall script (owner runs elevated), README quick start, example config.
- Acceptance: V3 ladder from HERMES.md — notebook session for 10 minutes, RSS/CPU recorded; reconnect after host sleep tested.

### Slice 7 — Themes and layout control — done 2026-11-30

- Header picker with fourteen palettes in two groups — Webtop's five (Orbit, Daylight, Amber CRT, Phosphor, Nord) plus nine adapted from ZeroGTerm (Tokyo Night, Light, Dracula, Nord, Solarized Dark, Monokai, One Dark, Synthwave, High contrast) — and a sun/moon quick toggle; first visit follows `prefers-color-scheme`. All colours are CSS variables, so adding a palette is one `[data-theme=…]` block.
- Each card has a hide button; a trailing dashed "+ Add panel" card lists panels enabled on the host but hidden in this browser.
- Theme and hidden set persist in `localStorage`; nothing new is stored server-side.
- Verified in headless Chrome: all five palettes rendered with live data, hide → chooser → restore round-trip worked, zero console errors.

### Slice 8 — Optional Windows tray launcher — done 2026-11-30

- Extracted the run path into `internal/app` (`Start` / `Instance` / `Run`) so `cmd/webtop` (headless, unchanged behaviour) and the new `cmd/webtop-tray` share one implementation. The socket is now bound synchronously, so a port clash is reported instead of appearing only as a background log line.
- `cmd/webtop-tray`: pure-syscall notification-area icon via `golang.org/x/sys/windows` — no cgo and no new module, because the usual tray libraries need a C toolchain this host does not have. Menu: open dashboard, copy dashboard/LAN URL, restart, start with Windows (`HKCU` Run key), quit. Single instance via a `Local\` mutex; `TaskbarCreated` re-adds the icon after an Explorer restart.
- `scripts/build.ps1` builds both binaries (tray with `-H=windowsgui`); the 16/32/48 px icon is generated and embedded with `go:embed`.
- Acceptance: V0 green (`go vet ./...`, `go test ./...`, both binaries build). The tray started, bound 8787, `/healthz` returned 200, a second launch exited without creating a second listener, and the headless binary still served on a scratch port. Menu clicks, the autostart toggle, and a notebook session were not exercised here — owner to confirm.
- Decision recorded in [ADR 0005](../adr/0005-tray-launcher.md); the CONTEXT.md non-goal was narrowed accordingly.

## Verification ladder

V0 `go vet` + `go test` + `go build` → V1 curl routes → V2 host browser smoke → V3 notebook over LAN with resource measurement → V4 edge cases (no GPU, LHM down, host sleep, zero viewers).

## Risks and mitigations

| Risk | Mitigation |
| --- | --- |
| Windows CPU temperature needs a driver | Sensors optional via LHM; GPU temps native |
| `nvidia-smi` spawn cost | One long-lived process, not per tick |
| Process CPU percentages need a baseline | Warm up two ticks before publishing; 5 s cadence |
| Token in URL history | Cookie redirect; `Referrer-Policy: no-referrer` |
| Notebook on a different subnet | Document Tailscale fallback; no port forwarding by default |
| DeskStats GPLv3 | Ideas only; no code copied |
