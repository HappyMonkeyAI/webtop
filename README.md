# webtop

A self-hosted web panel that streams live system telemetry from one machine (the host) to any browser on your LAN (the notebook). Built as a single Go binary with an embedded UI: no runtime, no database, no frontend build step.

**Status:** MVP implemented (slices 0–5 complete, packaging done). Verified on Windows 11 / RTX 5090 laptop through the HTTP API and SSE, with the dashboard rendered and populated in headless Chrome; a 10-minute notebook soak is still pending. Optional tray launchers were added afterwards: `webtop-tray.exe` on Windows (in-process) and `webtop-tray` on Linux (a StatusNotifierItem that controls `webtop.service`). Core panels, hwmon sensors, amdgpu telemetry and per-volume disk I/O are also verified on Deepin 25 (Linux 6.18, Ryzen 7 3800XT, RX 5700 XT).

## Why this shape

- **glitch** proved the interaction model: browser-first single page with a server push loop and JSON state events.
- **DeskStats** defines the metric and widget catalogue worth having, and the Windows sensor strategy (LibreHardwareMonitor + PawnIO, nvidia-smi-class GPU data) — without its .NET/Electron footprint.

webtop takes the serving pattern from the first and the telemetry catalogue from the second, then shrinks both into one small binary.

## Quick start

Prerequisite: Go 1.27+. If it is not on PATH, `scripts/build.ps1` falls back to `%USERPROFILE%\go-sdk\go\bin\go.exe`.

```powershell
Copy-Item webtop.example.json webtop.json
# edit webtop.json and replace "change-me" with a random token, e.g.:
node -e "console.log(require('crypto').randomBytes(32).toString('hex'))"

powershell -ExecutionPolicy Bypass -File scripts/build.ps1
.\webtop.exe -config webtop.json
```

Open `http://127.0.0.1:8787/?token=<token>` on the host, or `http://<host-lan-ip>:8787/?token=<token>` from the notebook. The first visit sets an HttpOnly cookie and redirects, so the token leaves the address bar.

The server refuses a non-loopback bind with no token, and refuses the example token `change-me` off-loopback.

### Linux

The headless server builds without cgo and needs only Go 1.27+:

```bash
cp webtop.example.json webtop.json   # set a random token and your listen address
CGO_ENABLED=0 go build -trimpath -o webtop ./cmd/webtop
./webtop -config webtop.json
```

Linux reads its own sources instead of the Windows helpers: `/sys/class/hwmon` for temperatures and fans, `amdgpu` sysfs when `nvidia-smi` is absent, `/proc/diskstats` for per-volume I/O, and `/sys/class/power_supply` for a battery. Run it under `systemd --user` (or an XDG autostart entry) for logon start.

The optional Linux tray needs cgo plus the GTK3 and Ayatana AppIndicator development headers. To keep those off the host, build both binaries in a Fedora toolbox:

```bash
./scripts/build-linux-toolbox.sh
```

The script creates or reuses the `webtop-build` toolbox (`WEBTOP_TOOLBOX` / `WEBTOP_TOOLBOX_IMAGE` override the name and image), installs `golang`, `gtk3-devel` and `libayatana-appindicator-gtk3-devel` inside the container only, and installs `webtop` and `webtop-tray` into `~/.local/bin`. It also cross-builds Windows and Darwin as sanity checks. The resulting binaries run on the host and use the host's session bus, display and `/proc`; nothing is installed with root on the host.

### LAN access and autostart

```powershell
# elevated: allow inbound TCP 8787 on the Private profile
powershell -ExecutionPolicy Bypass -File scripts/firewall.ps1 -Port 8787

# current user: start at logon, restart on failure
powershell -ExecutionPolicy Bypass -File scripts/install-task.ps1
```

Find the host address with `Get-NetIPAddress -AddressFamily IPv4`. For access beyond the LAN, prefer Tailscale/WireGuard over an exposed port; alternatively put nginx + Let's Encrypt in front.

### Optional: tray launcher (Windows and Linux)

`scripts/build.ps1` also builds `webtop-tray.exe`, a notification-area launcher for a desktop host that runs the same panel in-process. The headless `webtop.exe` is still the primary entry point — the tray is a convenience, not a requirement ([ADR 0005](docs/adr/0005-tray-launcher.md)).

```powershell
.\webtop-tray.exe -config webtop.json
```

- Left-click the icon to open the dashboard; right-click for **Open dashboard**, **Copy dashboard URL**, **Copy LAN URL**, **Restart**, **Start with Windows** and **Quit**.
- **Start with Windows** writes a per-user `HKCU\…\Run` value with the absolute config path; untick it to remove. `scripts/install-task.ps1` remains the option that adds restart-on-failure supervision.
- Only one copy runs. Launching it again does not start a second server — it opens the dashboard of the running instance.
- It is built with `-H=windowsgui`, so there is no console: startup failures appear as a balloon and in `%LOCALAPPDATA%\webtop\webtop-tray.log`. `-log ""` disables the file; telemetry is never written to disk.
- Do not run it alongside `webtop.exe` on the same port — the second process reports `address already in use` in the tray menu instead of serving.

On Linux, `scripts/build-linux-toolbox.sh` builds `webtop-tray` with cgo. It is a
controller, not a server: it never binds the dashboard port, it watches the
`systemd --user` unit (default `webtop`) and probes the unit's `/healthz` route.

```bash
webtop-tray -config ~/.config/webtop/webtop.json -log ~/.cache/webtop-tray.log
```

- The menu shows the unit state and dashboard URL, then **Open dashboard**,
  **Copy dashboard URL**, **Copy LAN URL**, **Start/Stop service**,
  **Restart service** and **Quit**. URLs include the token from the config.
- `-service` changes the unit name; `-log ""` logs to stderr; **Quit** closes the
  tray icon only, leaving the service running.
- It needs a session bus and a StatusNotifier host, plus the GTK3 and
  libayatana-appindicator3 runtime libraries. See
  [ADR 0007](docs/adr/0007-linux-tray-and-toolbox-build.md).
- **Deepin 25 caveat:** the item registers on `org.kde.StatusNotifierWatcher`
  with a working D-Bus menu, but `dde-shell` 25 does not draw it in the dock
  (`TrayManager1.TrayIcons` stays empty). Use the systemd unit plus a browser
  bookmark or desktop launcher there. StatusNotifier hosts such as KDE render it
  normally.

## Panels

| Group | Panels | Default |
| --- | --- | --- |
| Core | CPU total, per-core and user/system split, system-wide processes, threads and handles (Windows); memory, swap, Windows commit charge and peak, system cache, paged and non-paged pool; disk throughput, operations per second and latency, per-volume usage, file system and activity; per-adapter rates, totals, session totals and peaks, packets, errors, addresses; min/avg/peak over each graph | on |
| System | OS, kernel, architecture, CPU model, cores/threads, cache, installed RAM, boot time, process count | on |
| GPU | NVIDIA utilisation, VRAM (with a graph line), temperature, power and limit, fan, current/max clocks, clock limits (throttle reasons), memory-controller and encoder/decoder load, P-state, PCIe link, driver; a picker when there are several GPUs (one long-lived `nvidia-smi`, stepping down to fewer fields on old drivers). On Linux without NVIDIA, an AMD GPU from `amdgpu` sysfs (busy, VRAM, temperature, power, fan, DPM clocks). Without either, an AMD/Intel GPU from LHM on Windows | on |
| Optional | Processes (5 s): sort by CPU or memory, group by app, CPU as % of the machine or of one core; also feeds the "top apps" rows in the CPU and Memory cards. Battery (with time remaining; Windows and Linux), clock/uptime | off |
| Sensors | Every LibreHardwareMonitor reading (temperatures, fans, power, loads, clocks, voltages, data), grouped by device, with min/max (5 s). On Linux, the same shape from `/sys/class/hwmon`, including CPU package power where exposed. Also feeds the CPU (temperature, package power, clocks, voltage), GPU (hot spot, memory junction), Disks (drive temperature, wear, data written) and Battery (rate, wear) cards | off |
| Power | Browser-only card that appears with Sensors: CPU package + NVIDIA GPU watts with history, plus a breakdown and battery rate | with sensors |

Cards show a sensible subset by default; the rest is switched on per card from its ⚙ menu.

Disabled groups start no goroutine, no subprocess and no HTTP scrape. Sampling stops entirely when the last viewer disconnects.

## Themes and layout

- Fourteen presets in two groups. **Webtop:** Orbit (default dark glass), Daylight (light glass), Amber CRT, Phosphor (green), Nord. **ZeroG Terminal** (palettes adapted from [HappyMonkeyAI/ZeroGTerm](https://github.com/HappyMonkeyAI/ZeroGTerm), MIT): Tokyo Night, Light, Dracula, Nord, Solarized Dark, Monokai, One Dark, Synthwave, High contrast.
- The sun/moon button toggles light/dark without losing your last dark palette; the first visit follows the OS colour scheme.
- The Network ⚙ menu lists every adapter; untick one to hide it in this browser.
- Drag a card by its header to reorder the grid (mouse, pen or touch). The ⚙ menu also has ← / → buttons for keyboard users.
- Every card has a **⚙** menu to choose which stats it shows, switch it to double width, reset it, or hide it; **×** hides it directly. A dashed **+ Add panel** card at the end lists anything enabled on the host but hidden in this browser, plus **reset layout**, **export layout** (downloads a JSON file with order, settings, hidden panels and theme) and **import layout** (loads one; unknown panels and settings are ignored). Use export/import to copy a layout to another browser or keep presets.
- **Critical flags** (visual only, nothing is sent anywhere): the CPU card at 90 % or more averaged over five samples, Memory at 90 % over three, Disks when a volume is 95 % full, and GPU at 85 °C or hotter get a red outline, and the browser tab title and icon show "⚠" with the reason. Each card's ⚙ has "Flag in the tab title" to turn it off.
- **Kiosk view:** open `/?kiosk=1` for a wall display with no ⚙/× buttons, add card, theme controls or dragging. It uses the layout saved in that browser.
- The clock (card and header) shows the **monitored host's** time and zone by default, corrected for any difference between the host's and the viewer's clocks. Its ⚙ menu switches to this device's time, 12/24-hour, seconds, and can show the measured clock difference.
- Theme, order, per-card settings and hidden panels are stored in `localStorage` per browser (`webtop.theme`, `webtop.themeDark`, `webtop.layout`, `webtop.hidden`). The host config still decides which panels exist at all; preferences never leave the viewer.

## Configuration

`webtop.json`; every field is optional and merges with the defaults. `listen`, `token`, `interval_ms` (250–10000), `history` (30–3600), `panels.*`, `processes.top`, `gpu.provider`, `sensors.url`. Environment overrides: `WEBTOP_LISTEN`, `WEBTOP_TOKEN`. Unknown keys are logged and ignored. `sensors.url` is used on Windows only; Linux ignores it and reads hwmon.

See [webtop.example.json](webtop.example.json).

## Optional real sensors

1. Install [LibreHardwareMonitor](https://github.com/LibreHardwareMonitor/LibreHardwareMonitor) (accept its PawnIO driver prompt).
2. Options → Remote Web Server → enable, port `8085`.
3. Set `"panels": { "sensors": true }` and keep `sensors.url` at `http://127.0.0.1:8085/data.json`.

If LHM is stopped, the Sensors card shows "unavailable" and the scrape backs off; every other panel keeps updating. Sensor data rides only on the tick that refreshed it (every 5 s), so a large sensor tree does not inflate every SSE tick; at most 400 readings are forwarded.

On Linux this section does not apply: with `"panels": { "sensors": true }` the server reads `/sys/class/hwmon` directly each 5 s. Coverage depends on the loaded kernel drivers (`k10temp`/`coretemp`, `amdgpu`/`nouveau`, `nvme`, motherboard chips); no user daemon or LHM is needed.

## Measured footprint

Windows 11 26H2, 24-core RTX 5090 laptop, 1 s cadence, 2026-11-30:

| Configuration | RSS | CPU |
| --- | --- | --- |
| All panels + viewer (process scan every 5 s) | ~55 MB | 0.28 s CPU over ~10 s |
| Default panels + viewer | 17–18 MB | below 15 ms over a 6 s session |
| Default panels, no viewer, 10 s idle | ~17 MB | 0 s (below Windows 15.6 ms CPU-time resolution) |

Spot check after the extended-telemetry change (2026-12-02, Ryzen AI 9 HX 370 laptop, all panels incl. processes, one viewer): 24 MB RSS, 0.19 s CPU over 10 s.
| Binary | 7.8 MB stripped | |

## HTTP surface

| Route | Purpose |
| --- | --- |
| `GET /` | Embedded dashboard (token query sets the cookie, then 302) |
| `GET /healthz` | Liveness, no auth |
| `GET /api/config` | Sanitised panel config |
| `GET /api/snapshot` | Latest sample (null while nobody is viewing) |
| `GET /events` | SSE: `hello` with the last 60 samples, then one `tick` per interval |

## Security

The panel exposes host information. Default posture is LAN-only with a shared token; all routes except `/healthz` require it. History is in memory only; nothing is written to disk. See [docs/adr/0004-lan-token-auth.md](docs/adr/0004-lan-token-auth.md).

## Documentation map

- [CONTEXT.md](CONTEXT.md) — operating manual, rules, resolved decisions
- [HERMES.md](HERMES.md) — agent workflow and verification
- [AGENTS.md](AGENTS.md) — swarm/CLI routing rules
- [docs/adr/](docs/adr/README.md) — durable architecture decisions
- [docs/plans/2026-11-30-webtop-mvp.md](docs/plans/2026-11-30-webtop-mvp.md) — MVP slice plan and status
- [research/](research/README.md) — external references

## License

[MIT](LICENSE) © 2026 HappyMonkeyAI and Stephen Phillips.

The ZeroG Terminal palettes are adapted with permission from [HappyMonkeyAI/ZeroGTerm](https://github.com/HappyMonkeyAI/ZeroGTerm) (MIT). DeskStats is GPLv3: only ideas are borrowed, no code is copied.
