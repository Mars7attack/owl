// Package scan discovers dev servers running across the git worktrees of a
// repository. It is the single source of truth that both the TUI and the
// `owl ls` markdown output build on.
//
// The model is deliberately read-only: scan observes what is already running
// (it never launches, assigns, or kills anything). Discovery is hybrid — it
// joins the set of listening sockets with the set of git worktrees, so a
// worktree whose server has crashed still shows up as "down".
package scan

import "time"

// Status is the health of a worktree's dev server.
type Status string

const (
	// StatusHealthy means the server answered with a status below 500 — it is
	// reachable and serving (redirects and 404s on "/" are normal and count).
	StatusHealthy Status = "healthy"
	// StatusResponded means the server answered with a 5xx server error (the
	// code is carried in Server.Code) — up, but genuinely broken.
	StatusResponded Status = "responded"
	// StatusStarting means a process is listening on the port but it did not
	// answer HTTP yet — typically Vite/Next still compiling, or a non-HTTP
	// server.
	StatusStarting Status = "starting"
	// StatusDown means the worktree exists but nothing is listening for it.
	StatusDown Status = "down"
)

// Server is one row of the snapshot: either a listening dev server attributed
// to a worktree, or a worktree with no server at all (Port/PID zero, Status
// down). A single worktree can produce several Server rows (e.g. a frontend on
// :3000 and a backend on :8000).
type Server struct {
	Project  string        // repository/project display name; empty for legacy single-repo snapshots
	Worktree string        // display name (basename of the worktree directory)
	Path     string        // absolute worktree path
	Branch   string        // e.g. "main", "fix/login", "(detached a1b2c3d)"
	Port     int           // 0 when down
	PID      int           // 0 when down
	Command  string        // listening process name (node, python3.1, …); "" when down
	Status   Status        //
	Code     int           // HTTP status code; 0 when down or no HTTP response
	URL      string        // http://localhost:<port>; "" when down
	Uptime   time.Duration // how long the process has been running; 0 if unknown/down
	RAMBytes uint64        // phys_footprint (Activity Monitor's "Memory") of the listener PID + its descendants; 0 if unknown/down
	Agent    string        // coding agent active in this worktree: "claude", "codex", or ""
}

// Listener is a process listening on a local TCP port.
type Listener struct {
	Port    int
	PID     int
	Command string
}

// Worktree is one entry of `git worktree list`.
type Worktree struct {
	Project string // repository/project display name; filled by Scanner
	Path    string
	Branch  string
}

// PortLister enumerates processes listening on local TCP ports.
type PortLister interface {
	Listeners() ([]Listener, error)
}

// CwdResolver maps process IDs to their current working directory. The result
// is best-effort: a PID missing from the map simply cannot be attributed to a
// worktree.
type CwdResolver interface {
	Cwds(pids []int) (map[int]string, error)
}

// WorktreeLister lists the git worktrees of the repository containing repoDir.
type WorktreeLister interface {
	Worktrees(repoDir string) ([]Worktree, error)
}

// HealthChecker probes a server URL and reports its status plus the HTTP code
// it answered with (0 if it did not answer). It is only ever called for ports
// that are already listening.
type HealthChecker interface {
	Check(url string) (Status, int)
}

// UptimeResolver maps process IDs to how long they have been running.
// Best-effort: a missing PID just leaves the uptime unknown.
type UptimeResolver interface {
	Uptimes(pids []int) (map[int]time.Duration, error)
}

// RAMResolver maps each given PID to the resident memory of that process plus
// all of its descendants, in bytes — a dev server is a process tree (a Next or
// Vite parent forks workers), so the honest figure is the whole subtree.
// Best-effort: a missing PID just leaves the RAM unknown.
type RAMResolver interface {
	RAM(pids []int) (map[int]uint64, error)
}

// AgentProc is a running coding-agent process (Claude Code or Codex).
type AgentProc struct {
	PID   int
	Label string // "claude" or "codex"
}

// AgentLister discovers running coding-agent processes. Their working
// directories are resolved separately (via CwdResolver) and matched to
// worktrees, so this only needs to identify the processes.
type AgentLister interface {
	Agents() ([]AgentProc, error)
}
