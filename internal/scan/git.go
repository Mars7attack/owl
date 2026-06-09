package scan

import (
	"fmt"
	"strings"
	"time"
)

// GitWorktreeLister lists the worktrees of the repository containing repoDir.
// `git worktree list` returns every worktree of the repo regardless of which
// one you run it from, so the caller can point owl at any subdirectory.
type GitWorktreeLister struct{}

func (GitWorktreeLister) Worktrees(repoDir string) ([]Worktree, error) {
	out, err := run(5*time.Second, "git", "-C", repoDir, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, fmt.Errorf("not inside a git repository (%w)", err)
	}
	return parseWorktrees(string(out)), nil
}

// parseWorktrees parses `git worktree list --porcelain`. Each worktree is a
// block of "worktree <path>", "HEAD <sha>", and one of "branch
// refs/heads/<name>", "detached", or "bare", separated by blank lines.
func parseWorktrees(porcelain string) []Worktree {
	var out []Worktree
	var cur *Worktree
	var head string

	flush := func() {
		if cur == nil {
			return
		}
		if cur.Branch == "" {
			cur.Branch = "(detached " + shortSHA(head) + ")"
		}
		out = append(out, *cur)
		cur = nil
	}

	for _, line := range strings.Split(porcelain, "\n") {
		switch {
		case strings.HasPrefix(line, "worktree "):
			flush()
			cur = &Worktree{Path: strings.TrimPrefix(line, "worktree ")}
			head = ""
		case cur == nil:
			continue
		case strings.HasPrefix(line, "HEAD "):
			head = strings.TrimPrefix(line, "HEAD ")
		case strings.HasPrefix(line, "branch "):
			cur.Branch = strings.TrimPrefix(strings.TrimPrefix(line, "branch "), "refs/heads/")
		case line == "bare":
			cur.Branch = "(bare)"
		}
	}
	flush()
	return out
}

func shortSHA(sha string) string {
	if len(sha) > 8 {
		return sha[:8]
	}
	if sha == "" {
		return "?"
	}
	return sha
}
