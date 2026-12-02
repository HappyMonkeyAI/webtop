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

### Batch 3 — GPU correctness and depth

- Multi-GPU: `nvidia-smi` emits one line per GPU and today the last line wins. Add `index` to the query and send a list; the card gets a GPU picker or stacks them.
- Throttle reasons (`clocks_event_reasons.active`), decoded to power / thermal / idle / app clocks.
- VRAM history sparkline.

### Batch 4 — LHM enrichment and a Power card

- When the sensors panel is on, pull CPU package temperature, package power and live clock into the CPU card, GPU hot-spot and memory-junction temperatures into the GPU card, and drive temperature and wear into the Disks card.
- Power card: CPU, GPU and total power from LHM; battery charge or discharge rate in watts (needs the battery IOCTL, not `GetSystemPowerStatus`).
- AMD and Intel GPUs via LHM where `nvidia-smi` is absent.

### Later / maybe

- `GetPerformanceInfo` (Windows): system cache, kernel paged/non-paged, commit peak, handle and thread counts.
- Link speed, Wi-Fi network name and signal.
- Per-card warn/critical thresholds with tab-title and favicon badges (visual only; no alerting service).
- Layout presets and layout export/import; graph range 1 m / 5 m; kiosk/dense mode; "copy hardware report" from `/api/snapshot`.
- World clock and month calendar on the clock card.

## Rejected

Weather, now-playing, emptying the recycle bin, fan control, and a default public-IP lookup: they need outbound calls or mutate the host, which conflicts with `CONTEXT.md`.

## Acceptance per batch

`go vet ./... && go test ./... && go build ./cmd/webtop`, a browser render with no console errors, and an RSS/CPU spot check with all panels on and one viewer.
