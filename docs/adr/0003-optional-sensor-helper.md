# 0003 — Optional sensors via LibreHardwareMonitor

Date: 2026-11-30
Status: accepted

## Context

Real CPU/motherboard temperatures and fan speeds on Windows need a kernel driver. DeskStats bundles LibreHardwareMonitor with the PawnIO driver. webtop must stay a user-mode binary and must not ship drivers.

## Decision

Treat sensors as an optional panel, off by default. When enabled, scrape LibreHardwareMonitor's local web endpoint (`http://127.0.0.1:8085/data.json` by default) every 5 s, mapping known sensor paths (CPU package/core, GPU, fans) into the sample. If the endpoint is unreachable, the panel renders "sensors unavailable" and the scrape backs off; the rest of the panel is unaffected.

GPU temperature, power, fan and clocks come from `nvidia-smi` directly and need no driver.

## Consequences

- No driver install, no elevation, no vendor-specific code in the binary.
- Users who want board sensors install LHM themselves; README documents the two-click setup.
- Sensor data is best-effort; a stale/missing reading never fails a tick.
- Future option: read LHM's WMI namespace instead of HTTP if the web server proves awkward; same mapping layer.
