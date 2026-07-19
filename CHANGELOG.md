# Changelog

All notable changes to **owl** are documented here.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and the project aims to follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added
- **Workspace mode**: repeat `-C` to monitor several repos in one TUI/JSON
  snapshot (`owl -C repo-a -C repo-b`), or save named workspaces with
  `owl workspace save/list/show/rm` and run them via `owl -w <name>` /
  `owl ls -w <name>`. Workspace scans keep one shared process pass (`lsof`,
  `ps`, health/RAM) and add project context in the TUI and JSON.
- **Per-server RAM**: each dev server now shows its memory — a `RAM` column in
  the TUI and a `ram_mb` field in `owl ls`. It is the **phys_footprint** (the
  figure Activity Monitor's "Memory" column shows), summed over the listener PID
  **and all its descendants**, because a dev server is a process tree (a Next /
  Vite parent forks workers). Computed from one `top -l 1 -stats pid,mem` (the
  footprints) joined with one `ps -axo pid=,ppid=` (the tree), so the cost is two
  process reads regardless of how many servers are running.
  - **Footprint, not RSS**: `ps` RSS collapses under memory pressure (compressed
    pages leave the resident set), reading a 2 GB Next server as ~300 MB. The
    footprint stays true — verified to match the `footprint` command to the MB.
- **Agent integration** docs: how to make agents run `owl ls` before managing a
  dev server — a persistent line in `CLAUDE.md` / `AGENTS.md`, or an on-demand
  `/owl` slash command for Claude Code. Both state that `owl` is **monitor-only**
  (it never starts / restarts / kills servers, and only `owl ls` runs
  non-interactively) so agents stop probing for nonexistent `owl up` / `start` /
  `run` subcommands or launching the TUI in a headless job.

### Changed
- **The TUI `RAM` column replaces `URL`** (the board has a fixed width; RAM is
  the more actionable value). `o` / `c` still open and copy the server's URL.
- **`owl ls` now emits JSON** instead of the terse markdown list. The markdown
  rows were positional and unlabeled, which forced agents to guess each column;
  JSON names every field. It also adds the previously missing `worktree` and
  `uptime` fields, and is laid out one server object per line to stay readable
  and token-light. `status` is `healthy` / `starting` / `down`, or `error` with
  the HTTP `code` for a 5xx; `-a` lists idle worktrees as `down` entries.
- The uptime humanizer (`45s`, `1h12m`, `3d4h`) moved into the `scan` package so
  the TUI and `owl ls` render uptime identically.

## [0.1.0] — 2026-06-09

### Added
- **`owl` live dashboard** (TUI, "cockpit" style): a summary chip bar plus dense
  rows showing status · worktree · branch · uptime · port · url · agent. Only
  worktrees with a running server are listed; idle ones are summarized as a
  count. Auto-refreshes (default every 10s, `-i` to change).
- **Status** from a cheap HTTP probe: `healthy` (any response < 500), a red pill
  carrying the code for a `5xx`, `starting` (port open but no HTTP yet), `down`.
- **TUI keys**: `↑/↓` move · `o` open in browser · `c` copy URL · `k` kill the
  selected server (with confirmation; SIGTERM then SIGKILL) · `r` refresh ·
  `q` quit.
- **`owl ls`**: one-shot Markdown snapshot for AI agents (Markdown over JSON to
  save tokens); `owl ls -a` also lists idle worktrees.
- **Hybrid discovery**: listening TCP ports (`lsof`) joined with git worktrees
  (`git worktree list`), each server attributed to its worktree by longest-path
  prefix (handles nested worktrees and servers run from a subfolder).
- **Per-server uptime** (`ps`) and **agent detection** — tags a worktree with the
  `claude` / `codex` session running in it.
- **Noise filtering**: ephemeral ports (≥ 49152, e.g. Chrome devtools) are
  ignored so only real dev servers show.
- macOS and Linux support (requires `lsof` and `ps`).
