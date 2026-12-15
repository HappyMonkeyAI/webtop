# talhazahid/deskstats

- URL: https://github.com/talhazahid/deskstats
- Licence: GPLv3 (copyleft — **no code reuse**)
- Stack: .NET 8 WPF (Windows), Electron (macOS Apple Silicon); LibreHardwareMonitor + PawnIO on Windows; macmon on macOS
- Date reviewed: 2026-11-30

## What it is

Desktop widgets/sidebar for CPU, GPU, memory, sensors, network, storage, power, clock, weather, now-playing. Per-thread load, real temperatures, fan speeds, VRAM, per-drive rings, adapter picker, top apps by memory.

## What we borrow (ideas only)

- Widget catalogue: CPU (total + per-core + clocks), GPU (util/VRAM/temp/power/fan/clocks), memory breakdown, per-drive capacity + I/O, per-adapter throughput, sensor list.
- Glass-card visual language, dark/light themes, responsive column flow.
- Sensor strategy: LHM + PawnIO for real Windows sensors; no driver in our binary (ADR 0003).
- "Fanless / unavailable" graceful states.

## Re-reviewed 2026-12-02

Fuller README pass (licence unchanged: GPL-3.0, derived from Sidebar Diagnostics). Additional ideas noted, all metric/UX level:

- Memory widget lists top apps by memory (up to 30); webtop now ranks apps by CPU and memory, grouped by name.
- CPU widget shows package power, core voltage and fan alongside load; GPU shows hot-spot temperature and picks the right GPU on hybrid laptops.
- Storage shows a capacity ring per drive; network has an adapter picker, local IP and session totals; a hardware power widget sums CPU/GPU/PSU power.
- Layout presets (Minimal, Gaming, Work, Streaming) and user-saved layouts; hardware report export for bug reports; world clock and month calendar.
- Not in DeskStats: alerts/thresholds, per-process network/disk, disk latency, battery, system info.

The batches we took from this are in `docs/plans/2026-12-02-deeper-cards.md`.

## What we reject

- WPF/Electron footprint and desktop-widget model.
- Weather, now-playing, recycle bin — out of scope for a telemetry panel.
- Public-IP lookup via a third-party service — an outbound call that leaks the host's address; not by default.
- GPLv3 code reuse; ideas and public metric names only.

## Risks

- GPLv3 contamination if code is copied; keep this repo's implementation independent.
- Sensor paths in LHM `data.json` vary by board; mapping must be tolerant.
