// Package scan discovers dev servers running across the git worktrees of a
// repository. It is the single source of truth that both the TUI and the
// `owl ls` markdown output build on.
//
// The model is deliberately read-only: scan observes what is already running
// (it never launches, assigns, or kills anything). Discovery is hybrid — it
// joins the set of listening sockets with the set of git worktrees, so a
// worktree whose server has crashed still shows up as "down".
package scan

// Status is the health of a worktree's dev server.
type Status string

const (
	// StatusHealthy means the server responded to an HTTP request (any status
	// code — the server is alive and serving).
	StatusHealthy Status = "healthy"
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
	Worktree string // display name (basename of the worktree directory)
	Path     string // absolute worktree path
	Branch   string // e.g. "main", "fix/login", "(detached a1b2c3d)"
	Port     int    // 0 when down
	PID      int    // 0 when down
	Command  string // listening process name (node, python3.1, …); "" when down
	Status   Status
	URL      string // http://localhost:<port>; "" when down
}

// Listener is a process listening on a local TCP port.
type Listener struct {
	Port    int
	PID     int
	Command string
}

// Worktree is one entry of `git worktree list`.
type Worktree struct {
	Path   string
	Branch string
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

// HealthChecker probes a server URL and reports StatusHealthy or
// StatusStarting. It is only ever called for ports that are already listening.
type HealthChecker interface {
	Check(url string) Status
}
