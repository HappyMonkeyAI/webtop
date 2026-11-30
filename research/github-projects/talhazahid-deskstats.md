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

## What we reject

- WPF/Electron footprint and desktop-widget model.
- Weather, now-playing, recycle bin — out of scope for a telemetry panel.
- GPLv3 code reuse; ideas and public metric names only.

## Risks

- GPLv3 contamination if code is copied; keep this repo's implementation independent.
- Sensor paths in LHM `data.json` vary by board; mapping must be tolerant.
