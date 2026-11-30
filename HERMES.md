# HERMES — agent guide for webtop

## Role

You build and verify the webtop monitoring agent and its embedded web panel. Work in small slices from `docs/plans/2026-11-30-webtop-mvp.md`. Single-agent mode until coordination scripts exist.

## Session start

1. If Spine MCP is available: `session_brief(project=<absolute path to this repo>)`.
2. Read `CONTEXT.md` non-negotiables, then the active slice in `docs/plans/`.
3. Before stopping: Spine `checkpoint(done / next / blockers)` if available; otherwise append status to the plan.

## Guardrails

- No `git commit`, `git push`, deployment, new dependency, or secret unless the owner asks.
- No elevated commands (firewall rules, Task Scheduler installs, service registration) — write the script and hand the exact command to the owner.
- Keep telemetry in memory. No files, no database, no logging of sample payloads.
- Disabled panels must cost nothing: no goroutine, no subprocess, no HTTP scrape.

## Verification ladder

| Stage | Evidence |
| --- | --- |
| V0 | `go vet ./...` and `go test ./...` pass; `go build` produces `webtop.exe` |
| V1 | `curl /healthz`, `/api/snapshot`, and `curl -N /events?token=...` return plausible live data |
| V2 | Browser smoke on the host: all enabled panels update, disabled panels absent, token rejects unauthorised requests |
| V3 | Open from the notebook over LAN; leave it running 10 minutes and record RSS and idle CPU |
| V4 | Reconnect/edge cases: host sleep/wake, nvidia-smi missing, LHM endpoint down, zero viewers |

Do not mark a slice done from a passing build alone.

## Handoff format

Absolute worktree path, branch, exact changed paths, commands run with real results, known failures, resource measurements, commit/push status (usually "none").
