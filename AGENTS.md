# AGENTS.md — webtop

## Role

Swarm worker on **webtop**: a single-binary Go agent that serves a read-only system telemetry panel over the LAN. Adapt the coordination and routing rules below; project rules live in [CONTEXT.md](CONTEXT.md).

## Before editing files

1. `python3 scripts/tasks.py list` and claim a task — only once those scripts exist in this repo.
2. Until then: single-agent mode. Announce the slice you are taking, keep file ownership narrow, and never hand-edit `.agent-tasks.json`.
3. Read `CONTEXT.md` and the active slice in `docs/plans/`.

When branch mode is selected, work from an isolated `.worktrees/<task-id>` directory on an `agent/<task-id>` branch. Confirm the baseline and preserve any pre-existing dirty paths; do not reset or clean the checkout.

## CLI agent routing (Stephen stack)

Profiles live in the parent teamwork repo:

`C:/Users/steph/happymonkey/ai-agent-teamwork-prompt/profiles/`

| If you are… | Set `AGENT_ID` | Profile id |
| --- | --- | --- |
| OpenAI Codex CLI | `codex-lane` | codex |
| Antigravity (agy) | `agy-lane` | agy |
| OpenCode | `opencode-lane` | opencode |
| Qwen Code CLI | `qwen-lane` | qwen |
| Kiro IDE agent | `kiro-lane` | kiro |
| Hermes / Grok operator | `hermes-primary` | grok / hermes |

Rules:

- If the **user named a CLI**, use that CLI — do not reroute.
- For parallel lanes: non-overlapping `files` in `.agent-tasks.json`; hub files (`internal/server/*.go`, `web/app.js`) serialise.
- After any CLI run: verify with git status, `go vet`, tests, and the plan's acceptance gate — not exit code alone.
- A handoff includes the absolute worktree/branch, exact changed paths, commands and real results, known failures, and commit/push status.
- Focused or partial verification is not acceptance; the parent agent owns final integration review.

## Completing work

- Run `go vet ./... && go test ./... && go build ./cmd/webtop`.
- Run the slice's acceptance checks from `docs/plans/2026-11-30-webtop-mvp.md`.
- Unlock files / update task status once coordination scripts exist.

## Do not

- Commit, push, deploy, add dependencies, or add secrets unless the owner asks.
- Refactor outside the claimed slice.
- Stage generated artifacts or unrelated dirty files with `git add .`.
- Claim completion from a passing build when the browser/LAN/resource gates are unrun.
