# HappyMonkeyAI/glitch

- URL: https://github.com/HappyMonkeyAI/glitch
- Licence: see repo LICENSE (verify before reuse)
- Stack: Python 3 / FastAPI, WebSocket, single static `src/index.html`
- Date reviewed: 2026-11-30

## What it is

A browser-first AI cyber pet: FastAPI serves one page and owns a `/ws` session that pushes JSON state events (`pet_update`, `response_text`, `sound_cue`). Persistence is SQLite WAL; the UI is one HTML file with mood-driven full-page colour states.

## What we borrow (ideas only)

- One embedded page + a server push loop; no frontend build.
- Named JSON events with a state snapshot people can read in DevTools.
- Aggressive colour states as a signal language — restrained in webtop to threshold accents.

## What we reject

- WebSocket (one-way telemetry → SSE, see ADR 0002).
- Python runtime for a resident monitor (ADR 0001).
- Pet/mood product model; webtop is read-only telemetry.

## Risks

- glitch is still an MVP scaffold; its auth/security posture is not a model.
