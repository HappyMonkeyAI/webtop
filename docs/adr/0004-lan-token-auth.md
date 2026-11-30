# 0004 — LAN bind with shared token

Date: 2026-11-30
Status: accepted

## Context

The panel exposes hostnames, interface addresses, process names and hardware detail. It will be opened from a notebook on the same LAN. The owner prefers not to expose ports to the internet, and runs nginx/certbot personally when public HTTPS is wanted.

## Decision

- Bind `0.0.0.0:8787` by default, but refuse to start on a non-loopback address when no token is configured.
- One shared token in `webtop.json` (or `WEBTOP_TOKEN`). Every route except `/healthz` requires it.
- Browser flow: open `/?token=…` once; the server sets an `HttpOnly`, `SameSite=Strict` cookie and redirects to `/` so the token leaves the address bar. `EventSource` then authenticates by cookie. API clients may send `X-Webtop-Token`.
- Constant-time comparison; `Referrer-Policy: no-referrer`; `Cache-Control: no-store` on all telemetry.
- No CORS headers: same-origin only.
- Remote access beyond the LAN is delegated to Tailscale/WireGuard (preferred) or an nginx TLS reverse proxy installed by the owner.

## Consequences

- Safe default for a home LAN with one secret to rotate.
- Token leakage via browser history is mitigated by the redirect; query-string auth on `/events` remains for curl/API use.
- No per-user accounts, audit log, or rate limiting beyond a small per-IP failure delay; acceptable for a single-user LAN tool, documented as such.
