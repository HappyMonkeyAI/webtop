# 0001 — Ship as a single Go binary

Date: 2026-11-30
Status: accepted

## Context

The agent runs continuously on the monitored Windows host, which also runs GPU workloads. Idle footprint matters more than developer convenience. Candidates were Go, Node 24 (already installed), and Python 3.13 (glitch's stack). Required access to CPU/memory/disk/network counters, process lists, and `nvidia-smi`.

## Decision

Ship one Go binary (`webtop.exe`) with the frontend embedded via `go:embed`. Use `net/http` and a single functional dependency, `github.com/shirou/gopsutil/v4`. Frontend is vanilla JS with no build step.

## Consequences

- ~20 MB RSS and negligible idle CPU; no runtime, no `node_modules`, no venv.
- Toolchain must be installed once (Go via winget); it is not a runtime dependency.
- Cross-compiles to Linux/macOS later without a second implementation.
- One third-party library to track for security updates.
- Node/Python alternatives rejected: both carry a 30–70 MB baseline and a runtime to keep updated for a workload this small.
