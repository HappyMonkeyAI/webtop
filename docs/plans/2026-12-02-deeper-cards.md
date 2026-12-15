# Deeper cards plan — 2026-12-02

## Objective

Bring the per-card depth closer to DeskStats and HWiNFO without breaking webtop's rules: read-only, cheap when idle, expensive collectors opt-in, no outbound calls, no disk writes. Ideas come from the DeskStats README (GPLv3, ideas only; see `research/github-projects/talhazahid-deskstats.md`) plus our own.

Already shipped before this plan (commit `7fb683c`): draggable cards, per-card ⚙ settings, host clock, System card, extended CPU/memory/disk/network/GPU/battery fields, full LHM sensor tree.

## Batches

### Batch 1 — processes and top apps (done, 2026-12-02)

- One process scan every 5 s ranked four ways: processes and apps (grouped by name, case-insensitive) × CPU and memory. `procs` in a sample is now an object (`by_cpu`, `by_mem`, `apps_cpu`, `apps_mem`, `total`) and rides only on the tick that rescanned it.
- Processes card: sort by CPU or memory (⚙ or click the column heading), group by app with a count column, PID column when ungrouped, total process count.
- Process CPU shown as % of the whole machine by default (divided by logical threads, like Task Manager), switchable to % of one core.
- Top three apps inside the CPU card (by CPU) and Memory card (by memory). Needs `panels.processes` on the host; the block hides itself when there is no data.
- Cost check (Ryzen AI 9 HX 370, ~585 processes, all panels, one viewer): 24 MB RSS, 0.41 s CPU over 20 s, unchanged from before the change.

### Batch 2 — free derived stats (done, 2026-12-02)

- Disk operations per second and latency (ms per operation), in total and per volume, from count and time deltas of the counters already read (`read_iops`, `write_iops`, `read_lat_ms`, `write_lat_ms`). On Windows these use gopsutil's millisecond opt-in.
- Min / average / peak over the graph window under the CPU, memory, disk and GPU graphs, computed in the browser (⚙ "Min / avg / peak of the graph"). Two-series graphs show peaks and put averages in the tooltip.
- Network "this session" totals (from when the page first saw the adapter; reset if a counter goes backwards) and peak rates over the graph window.
- Network adapter picker in ⚙: untick adapters to hide them; stored as `network.ifaces` in `webtop.layout`.

### Batch 3 — GPU correctness and depth (done, 2026-12-02)

- Multi-GPU: the query now includes `index` and the collector keeps the latest line per GPU. Samples carry `gpu` (lowest index, for older viewers) and `gpus` when there is more than one; the GPU card's ⚙ has a "Show GPU" picker.
- Throttle reasons decoded from the bitmask into names (power cap, thermal, hw slowdown, idle, ...), shown as "Clock limits". `throttle` is null when unreported and [] when nothing limits the clocks.
- Parsing is by field name, and the query steps down through five tiers when a driver rejects a field: `clocks_event_reasons` (new name), `clocks_throttle_reasons` (old name), extended without reasons, basic plus index, basic.
- VRAM % drawn as a second line on the GPU graph (⚙ "VRAM line on the graph").
- Verified against a fake two-GPU `nvidia-smi` that rejects the new field name; not yet on real NVIDIA hardware.

### Batch 4 — LHM enrichment and a Power card (done, 2026-12-02)

- LHM devices now carry `type` (the SensorId hardware class: `amdcpu`, `gpu-nvidia`, `nvme`, `battery`, ...), so the browser finds readings without guessing from display names.
- CPU card: temperature, package power, average and max core clock, core voltage. GPU card: hot spot, memory junction, core voltage (matched to the NVIDIA device by position only). Disks card: per-drive temperature, wear or life left, data written. Battery card: charge/discharge rate, wear, voltage, capacity. All under ⚙ options and hidden when LHM is not running.
- GPU card falls back to an AMD/Intel GPU from LHM when `nvidia-smi` gives nothing ("via LHM").
- Power card (browser-only; appears when the host enables `sensors`): total of CPU package and NVIDIA GPU power with history and min/avg/peak, plus a breakdown. Other GPUs (usually integrated, already inside the CPU package) and PSUs are listed but not added. Battery rate comes from LHM, so no battery IOCTL was needed.
- Verified against a fake LHM feed with CPU, iGPU, NVIDIA, NVMe and battery devices.

### Batch 5 — Windows counters, critical flags, layout files, kiosk (done, 2026-12-02)

- One `K32GetPerformanceInfo` call (kernel32, no new dependency) per sample: Memory card gets commit peak, system cache, paged and non-paged pool; CPU card gets system-wide processes, threads and handles. A Windows test checks the struct layout against live values (page size, plausible counts).
- Critical flags, visual only and on by default per card: CPU ≥ 90 % (mean of 5 samples), Memory ≥ 90 % (mean of 3), a volume ≥ 95 % full, GPU ≥ 85 °C. The card gets a red outline and the tab title and favicon carry "⚠" and the reason. Thresholds are fixed for now.
- "export layout" / "import layout" in the add card: a JSON file (`webtop_layout: 1`) with order, per-card options, hidden panels and theme. Import keeps only known panel keys and plain option values. This also covers presets.
- `?kiosk=1`: no card tools, add card, theme controls or dragging.
- Verified in the browser on this laptop (memory really was at 90 %, so the flag fired live), import of a file with unknown panels and nested values, export round trip, kiosk render, no console errors. Spot check: 24 MB RSS, 0.30 s CPU over 10 s with one viewer (earlier 0.19 s; the machine was busier, not re-measured idle).

### Later / maybe

- Link speed, Wi-Fi network name and signal.
- Editable thresholds per card.
- Graph range 1 m / 5 m; dense mode; "copy hardware report" from `/api/snapshot`.
- World clock and month calendar on the clock card.

## Rejected

Weather, now-playing, emptying the recycle bin, fan control, and a default public-IP lookup: they need outbound calls or mutate the host, which conflicts with `CONTEXT.md`.

## Acceptance per batch

`go vet ./... && go test ./... && go build ./cmd/webtop`, a browser render with no console errors, and an RSS/CPU spot check with all panels on and one viewer.
