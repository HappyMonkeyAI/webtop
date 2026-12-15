# 0006 — Native Linux collectors

Date: 2026-12-11
Status: accepted

## Context

webtop was written and measured on Windows 11. Core counters already came from
gopsutil, but several panels depended on Windows-only sources: sensors scraped
LibreHardwareMonitor, battery used `GetSystemPowerStatus`, CPU process/thread
counts used `GetPerformanceInfo`, and GPU data came only from `nvidia-smi`.
On Linux that left the GPU card unavailable, sensors and battery empty, and
per-volume disk I/O at zero because `/proc/diskstats` keys devices, not mount
points. The whole-disk totals also added partitions on top of their parent
disk, roughly doubling the figures.

## Decision

Keep gopsutil for the portable counters and add small, build-tagged platform
hooks instead of a second abstraction layer:

- **GPU**: try `nvidia-smi` first; on Linux, when it is absent, read the
  `amdgpu` sysfs interface (busy percent, VRAM, hwmon temperature/power/fan,
  DPM clocks). Samples carry `via: "amdgpu"` so the viewer knows the
  NVIDIA-only fields do not apply. Other platforms keep the nvidia-smi path.
- **Sensors**: Windows keeps the optional LibreHardwareMonitor scrape. Linux
  reads `/sys/class/hwmon` directly for temperatures, fans and CPU package
  power; no daemon is required, and `sensors.url` is ignored there.
- **Battery**: Linux reads `/sys/class/power_supply/BAT*` (capacity, status,
  time remaining). Windows is unchanged; platforms with neither omit it.
- **Disk**: resolve a volume's partition device (including mapper symlinks) to
  its `/proc/diskstats` key, and sum whole disks only, excluding partitions and
  loop/ram/optical devices. The loopback interface is filtered by name (`lo`).
- **Hub**: keep the last process list on intervening ticks so snapshots and new
  viewers always receive it.
- No new module dependencies; `CGO_ENABLED=0` still produces the binary.

## Consequences

- Linux hosts get the System, CPU, memory, disk, network, GPU, sensors and
  process panels without Windows-only helpers. Sensor coverage is whatever the
  kernel's hwmon drivers expose.
- CPU process/thread/handle counts and LHM-only detail remain Windows-only;
  the viewer already labels those rows.
- The tray launcher was Windows-only at the time because it is written against
  Win32. Linux therefore ran the headless server under `systemd --user` or XDG
  autostart. ADR 0007 later added a Linux tray, built with cgo plus GTK3 and
  libayatana-appindicator3 headers in a toolbox.
- Windows behaviour is preserved: the same binaries still build and the
  existing Windows-specific files are untouched.
