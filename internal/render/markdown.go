// Package render turns a scan result into the compact markdown that `owl ls`
// prints for AI agents. Markdown over JSON is a deliberate choice: JSON repeats
// every key on every row, which wastes tokens when an agent reads the output.
package render

import (
	"fmt"
	"strings"

	"github.com/originlabs/owl/internal/scan"
)

// Markdown renders a scan result as a terse markdown list — one line per
// server, headers stated once. Up/starting servers carry their port, status,
// url and process command.
//
// By default only running servers are listed and idle worktrees are collapsed
// into a one-line count (to keep the output token-cheap for agents). When all
// is true, every idle worktree is listed too.
//
//	# myapp dev servers (2 running)
//
//	- main :3000 healthy http://localhost:3000 (node)
//	- fix/login :8000 starting http://localhost:8000 (python3.11)
//
//	_3 worktrees idle (no server) — `owl ls -a` to list_
func Markdown(r scan.Result, all bool) string {
	repo := r.Repo
	if repo == "" {
		repo = "repo"
	}

	up := 0
	for _, s := range r.Servers {
		if s.Port != 0 {
			up++
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# %s dev servers (%d running)\n", repo, up)

	if len(r.Servers) == 0 {
		b.WriteString("\n_no worktrees found_\n")
		return b.String()
	}

	b.WriteByte('\n')
	idle := 0
	for _, s := range r.Servers {
		if s.Port == 0 {
			if all {
				fmt.Fprintf(&b, "- %s (down)\n", s.Branch)
			} else {
				idle++
			}
			continue
		}
		fmt.Fprintf(&b, "- %s :%d %s %s (%s)\n", s.Branch, s.Port, s.Status, s.URL, s.Command)
	}
	if idle > 0 {
		fmt.Fprintf(&b, "\n_%d worktrees idle (no server) — `owl ls -a` to list_\n", idle)
	}
	return b.String()
}
