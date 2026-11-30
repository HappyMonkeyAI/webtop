# 0002 — Use Server-Sent Events, not WebSocket

Date: 2026-11-30
Status: accepted

## Context

Telemetry is one-way at ~1 Hz. glitch uses WebSockets, but its traffic is bidirectional voice/state. The viewer never needs to send commands.

## Decision

Serve `GET /events` as `text/event-stream`. First event is `hello` (sanitised config plus the current ring-buffer history); subsequent `tick` events carry one sample. No WebSocket library.

## Consequences

- Stdlib only; automatic browser reconnect with `Last-Event-ID`; trivial through nginx/Tailscale.
- Fewer moving parts and no ping/pong or framing code.
- No client→server channel. If runtime config changes are added later, they use a normal `POST /api/...` with the token — not a second transport.
- EventSource cannot set headers; auth therefore rides a cookie set by `/?token=…` or the `token` query on `/events` (see ADR 0004).
