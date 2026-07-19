package scan

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Scanner joins four injected sources into a snapshot. The sources are
// interfaces so the join logic can be tested with fakes, without real
// processes or a real git repo.
type Scanner struct {
	Ports     PortLister
	Cwds      CwdResolver
	Worktrees WorktreeLister
	Health    HealthChecker
	Uptimes   UptimeResolver
	RAM       RAMResolver
	Agents    AgentLister
}

// New returns a Scanner wired to the default macOS/Linux implementations
// (lsof for ports and cwd, git for worktrees, HTTP for health, ps for uptime
// and agent detection).
func New() *Scanner {
	return &Scanner{
		Ports:     LsofPortLister{},
		Cwds:      LsofCwdResolver{},
		Worktrees: GitWorktreeLister{},
		Health:    DefaultHealthChecker(),
		Uptimes:   PsUptimeResolver{},
		RAM:       PsRAMResolver{},
		Agents:    PsAgentLister{},
	}
}

// Result is one scan: the repository/workspace name plus the dev servers found
// across its worktrees.
type Result struct {
	Repo     string   // basename of the main worktree, or a workspace label for multi-repo scans
	Projects []string // project names in this result; length > 1 means workspace mode
	Servers  []Server
}

// Snapshot returns the current dev servers for the repository containing
// repoDir, sorted by worktree path then port. Worktrees with no listening
// server appear once with StatusDown.
func (s *Scanner) Snapshot(repoDir string) (Result, error) {
	return s.SnapshotMany([]string{repoDir})
}

// SnapshotMany returns the current dev servers across multiple repositories.
// The expensive process scans (ports, cwd, uptime, RAM, agents) are still done
// once; only git worktree discovery runs per requested repository.
func (s *Scanner) SnapshotMany(repoDirs []string) (Result, error) {
	worktrees, projects, err := s.listWorkspaceWorktrees(repoDirs)
	if err != nil {
		return Result{}, err
	}

	listeners, err := s.Ports.Listeners()
	if err != nil {
		return Result{}, fmt.Errorf("listing ports: %w", err)
	}

	// Discover agent processes (best-effort) so we can tag worktrees.
	agentProcs, _ := s.Agents.Agents()

	// Resolve the cwd of every listening PID and every agent PID in one lsof
	// call. Failure is non-fatal: unattributable ports/agents are dropped.
	listenerPIDs := uniquePIDs(listeners)
	cwds, err := s.Cwds.Cwds(union(listenerPIDs, agentPIDs(agentProcs)))
	if err != nil {
		cwds = map[int]string{}
	}

	servers := attribute(worktrees, listeners, cwds)

	// Uptime (best-effort) for the listening servers.
	if uptimes, err := s.Uptimes.Uptimes(listenerPIDs); err == nil {
		setUptimes(servers, uptimes)
	}

	// Per-server RAM (best-effort): the listener PID's subtree. Guarded so a
	// Scanner built without a RAM resolver (e.g. in tests) simply omits it.
	if s.RAM != nil {
		if ram, err := s.RAM.RAM(listenerPIDs); err == nil {
			setRAM(servers, ram)
		}
	}

	// Tag each server's worktree with the agent running in it.
	setAgents(servers, assignAgents(worktrees, agentProcs, cwds))

	s.checkHealth(servers)

	repo := ""
	switch len(projects) {
	case 0:
	case 1:
		repo = projects[0]
	default:
		repo = fmt.Sprintf("%d projects", len(projects))
	}
	return Result{Repo: repo, Projects: projects, Servers: servers}, nil
}

func (s *Scanner) listWorkspaceWorktrees(repoDirs []string) ([]Worktree, []string, error) {
	if len(repoDirs) == 0 {
		repoDirs = []string{"."}
	}

	var all []Worktree
	var projects []string
	seenRepos := map[string]bool{}

	for _, repoDir := range repoDirs {
		worktrees, err := s.Worktrees.Worktrees(repoDir)
		if err != nil {
			return nil, nil, fmt.Errorf("listing worktrees for %s: %w", repoDir, err)
		}
		if len(worktrees) == 0 {
			continue
		}

		// The main worktree is always the first entry of `git worktree list`;
		// use it as the repository identity so repeated -C values dedupe.
		mainPath := filepath.Clean(worktrees[0].Path)
		if seenRepos[mainPath] {
			continue
		}
		seenRepos[mainPath] = true

		project := filepath.Base(mainPath)
		projects = append(projects, project)
		for i := range worktrees {
			worktrees[i].Project = project
		}
		all = append(all, worktrees...)
	}

	sort.Strings(projects)
	return all, projects, nil
}

// ephemeralPortMin is the start of the IANA dynamic/ephemeral port range. The
// OS hands these out for short-lived sockets (e.g. Chrome's devtools port), so
// a listener at or above it is never an intentional dev server — filtering it
// removes that noise without touching any real server (3000, 5173, 8080, …).
const ephemeralPortMin = 49152

// attribute is the pure core of the scan: it maps each listening socket to the
// worktree that owns it and emits "down" rows for worktrees with no server.
//
// Worktrees are matched by longest path prefix. This matters because worktrees
// are often nested inside the main worktree (e.g. .worktrees/feature lives
// under the repo root) and dev servers usually run from a subdirectory
// (e.g. <worktree>/frontend), so a cwd legitimately matches several worktree
// paths — the deepest one wins.
func attribute(worktrees []Worktree, listeners []Listener, cwds map[int]string) []Server {
	// Match longest paths first.
	wts := append([]Worktree(nil), worktrees...)
	sortByPathLenDesc(wts)

	var servers []Server
	seen := map[[2]int]bool{}      // dedup (pid, port): IPv4+IPv6 of one socket
	hasServer := map[string]bool{} // worktree path -> any server attributed

	for _, l := range listeners {
		if l.Port >= ephemeralPortMin {
			continue
		}
		key := [2]int{l.PID, l.Port}
		if seen[key] {
			continue
		}
		seen[key] = true

		cwd, ok := cwds[l.PID]
		if !ok || cwd == "" {
			continue
		}
		wt, ok := matchWorktree(wts, cwd)
		if !ok {
			continue // a listening process outside any worktree (postgres, etc.)
		}

		hasServer[wt.Path] = true
		servers = append(servers, Server{
			Project:  wt.Project,
			Worktree: filepath.Base(wt.Path),
			Path:     wt.Path,
			Branch:   wt.Branch,
			Port:     l.Port,
			PID:      l.PID,
			Command:  l.Command,
			URL:      fmt.Sprintf("http://localhost:%d", l.Port),
			// Status is filled in by the health check stage.
		})
	}

	// Worktrees with nothing listening: one "down" row each.
	for _, wt := range worktrees {
		if hasServer[wt.Path] {
			continue
		}
		servers = append(servers, Server{
			Project:  wt.Project,
			Worktree: filepath.Base(wt.Path),
			Path:     wt.Path,
			Branch:   wt.Branch,
			Status:   StatusDown,
		})
	}

	sort.Slice(servers, func(i, j int) bool {
		if servers[i].Path != servers[j].Path {
			return servers[i].Path < servers[j].Path
		}
		return servers[i].Port < servers[j].Port
	})
	return servers
}

// matchWorktree returns the worktree whose path is the longest prefix of cwd.
// wts must already be sorted by descending path length.
func matchWorktree(wts []Worktree, cwd string) (Worktree, bool) {
	cwd = filepath.Clean(cwd)
	for _, wt := range wts {
		if pathContains(filepath.Clean(wt.Path), cwd) {
			return wt, true
		}
	}
	return Worktree{}, false
}

// pathContains reports whether parent == child or child is nested under parent,
// matching on path-segment boundaries (so /a/b does not "contain" /a/bc).
func pathContains(parent, child string) bool {
	if parent == child {
		return true
	}
	return strings.HasPrefix(child, parent+string(filepath.Separator))
}

// checkHealth probes every listening server concurrently and sets its Status.
func (s *Scanner) checkHealth(servers []Server) {
	var wg sync.WaitGroup
	for i := range servers {
		if servers[i].Port == 0 {
			continue // a down row, nothing to probe
		}
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			servers[i].Status, servers[i].Code = s.Health.Check(servers[i].URL)
		}(i)
	}
	wg.Wait()
}

func uniquePIDs(listeners []Listener) []int {
	seen := map[int]bool{}
	var pids []int
	for _, l := range listeners {
		if !seen[l.PID] {
			seen[l.PID] = true
			pids = append(pids, l.PID)
		}
	}
	return pids
}

func sortByPathLenDesc(wts []Worktree) {
	sort.Slice(wts, func(i, j int) bool { return len(wts[i].Path) > len(wts[j].Path) })
}

func union(a, b []int) []int {
	seen := map[int]bool{}
	out := make([]int, 0, len(a)+len(b))
	for _, group := range [][]int{a, b} {
		for _, x := range group {
			if !seen[x] {
				seen[x] = true
				out = append(out, x)
			}
		}
	}
	return out
}

func agentPIDs(procs []AgentProc) []int {
	pids := make([]int, len(procs))
	for i, p := range procs {
		pids[i] = p.PID
	}
	return pids
}

func setUptimes(servers []Server, uptimes map[int]time.Duration) {
	for i := range servers {
		if servers[i].PID != 0 {
			servers[i].Uptime = uptimes[servers[i].PID]
		}
	}
}

func setRAM(servers []Server, ram map[int]uint64) {
	for i := range servers {
		if servers[i].PID != 0 {
			servers[i].RAMBytes = ram[servers[i].PID]
		}
	}
}

func setAgents(servers []Server, agents map[string]string) {
	for i := range servers {
		servers[i].Agent = agents[servers[i].Path]
	}
}
