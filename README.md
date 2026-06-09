# 🦉 owl

A tiny, read-only CLI that shows you **which dev servers are running across the git worktrees of your project, and on which ports.**

When you run several agents (Claude Code, Codex, …) in parallel — each in its own
git worktree, each spinning up its own dev server — it gets hard to track who is
listening on what. `owl` answers that, for you and for the agents.

```
🦉 PygmalionV2  ·  6 up  ·  27 idle  ·  updated 14:21:09

  STATUS      WORKTREE   BRANCH                  PORT   URL
▸ ● healthy   qa-vc-590  fix/vc-590-role-naming  :3000  http://localhost:3000
  ◐ starting                                     :8000  http://localhost:8000
  ● healthy   qa-vc-495  qa/vc-495               :3020  http://localhost:3020
```

The dashboard lists **only worktrees with a running server**; idle ones are
summarized as a count (`27 idle`). Use `owl ls -a` when you want the full list.

It is **observe-only**: `owl` never launches, assigns, or kills anything. It just
tells you the truth about what's already running.

## Install

Requires Go 1.24+ and `lsof` (preinstalled on macOS; `apt install lsof` on Linux).

```sh
go build -o owl ./cmd/owl      # build a local ./owl binary
# or install onto your PATH:
go install github.com/originlabs/owl/cmd/owl@latest
```

## Usage

Run it from anywhere inside your project (it finds every worktree of the repo):

```sh
owl                 # live TUI dashboard — keep it in a corner of your screen
owl -i 1s           # refresh faster
owl -C ~/code/app   # point it at another repo
```

TUI keys: `↑/↓` move · `o` open the selected server in your browser · `r` refresh now · `q` quit.

For agents and scripts, a one-shot markdown snapshot (markdown, not JSON, to keep
it token-cheap):

```sh
owl ls              # only running servers + a count of idle worktrees
owl ls -a           # list every worktree, including idle ones
```

```
# PygmalionV2 dev servers (6 running)

- fix/vc-590-role-naming :3000 healthy http://localhost:3000 (node)
- fix/vc-590-role-naming :8000 healthy http://localhost:8000 (python3.12)
- qa/vc-495 :3020 healthy http://localhost:3020 (node)

_27 worktrees idle (no server) — `owl ls -a` to list_
```

### Letting agents use it

Add a line to your agent instructions (e.g. `CLAUDE.md` / `AGENTS.md`):

> Before starting a dev server, run `owl ls` to see which ports are already taken,
> and pick a free one.

## How it works

One scan joins two sources:

1. **Listening ports** — `lsof` enumerates listening TCP sockets (`port`, `pid`, `command`).
2. **Worktrees** — `git worktree list` enumerates the repo's worktrees.

Each listening process is mapped to its working directory (also via `lsof`) and
attributed to the worktree whose path is the **longest prefix** of that directory.
Longest-prefix matters because worktrees are usually nested inside the main
worktree (e.g. `.worktrees/feature/`) and dev servers run from a subfolder
(e.g. `<worktree>/frontend`), so a directory legitimately matches several
worktrees — the deepest one wins. Worktrees with nothing listening show as `down`.

**Status** (cheap HTTP probe of each listening port):

| status     | meaning                                                            |
|------------|--------------------------------------------------------------------|
| `healthy`  | the server answered an HTTP request (any status code)              |
| `starting` | the port is listening but HTTP isn't answering yet (Vite/Next compiling, or a non-HTTP server) |
| `down`     | the worktree exists but nothing is listening for it                |

Ports in the OS ephemeral range (≥ 49152) are ignored — they're never intentional
dev servers (this filters out e.g. Chrome's devtools port).

## Architecture

One core, two façades, no daemon:

```
internal/scan     the scan: lsof ports + git worktrees, joined; HTTP health (the tested core)
internal/render   the `owl ls` markdown output
internal/tui      the live dashboard (Bubble Tea)
cmd/owl           flag parsing + dispatch
```

The scan's four inputs (ports, cwd, worktrees, health) are interfaces, so the
join logic is unit-tested with fakes — no real processes or repo needed.

## Limitations

- macOS and Linux only (relies on `lsof`).
- Health is HTTP-only: a listening non-HTTP server reads as `starting`.
- Attribution needs a process's cwd to live inside a worktree (the normal case
  for a dev server started in that worktree).
