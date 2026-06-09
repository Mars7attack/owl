package scan

import (
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// PsAgentLister discovers running Claude Code / Codex processes via `ps`.
type PsAgentLister struct{}

func (PsAgentLister) Agents() ([]AgentProc, error) {
	out, err := run(5*time.Second, "ps", "-axo", "pid=,comm=")
	if len(out) == 0 {
		if err != nil {
			return nil, err
		}
		return nil, nil
	}
	return parseAgents(string(out)), nil
}

// parseAgents reads `ps -axo pid=,comm=` and keeps only agent processes.
func parseAgents(psOut string) []AgentProc {
	var out []AgentProc
	for _, line := range strings.Split(psOut, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		i := strings.IndexByte(line, ' ')
		if i < 0 {
			continue
		}
		pid, err := strconv.Atoi(line[:i])
		if err != nil {
			continue
		}
		if label := detectAgent(strings.TrimSpace(line[i+1:])); label != "" {
			out = append(out, AgentProc{PID: pid, Label: label})
		}
	}
	return out
}

// detectAgent classifies a process command as a coding agent. It matches on the
// executable name (and the Claude versioned-binary path), NOT on the full path,
// so e.g. a python under a ".claude/worktrees/" directory is not a false match.
func detectAgent(comm string) string {
	base := filepath.Base(comm)
	switch {
	case base == "claude" || strings.Contains(comm, "/claude/versions/"):
		return "claude"
	case base == "codex" || strings.Contains(comm, "/codex/"):
		return "codex"
	default:
		return ""
	}
}

// assignAgents maps each worktree to the agent running in it, by matching each
// agent process's working directory to the longest-prefix worktree (the same
// rule used to attribute dev servers). First match wins per worktree.
func assignAgents(worktrees []Worktree, procs []AgentProc, cwds map[int]string) map[string]string {
	wts := append([]Worktree(nil), worktrees...)
	sortByPathLenDesc(wts)

	res := map[string]string{}
	for _, p := range procs {
		cwd := cwds[p.PID]
		if cwd == "" {
			continue
		}
		if wt, ok := matchWorktree(wts, cwd); ok {
			if _, exists := res[wt.Path]; !exists {
				res[wt.Path] = p.Label
			}
		}
	}
	return res
}
