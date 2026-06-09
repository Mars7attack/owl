package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/originlabs/owl/internal/scan"
)

func populated() model {
	return model{
		interval: 2 * time.Second,
		updated:  time.Unix(0, 0),
		result: scan.Result{
			Repo: "myapp",
			Servers: []scan.Server{
				{Worktree: "myapp", Path: "/r", Branch: "main", Port: 3000, Command: "node", Status: scan.StatusHealthy, URL: "http://localhost:3000"},
				{Worktree: "myapp", Path: "/r", Branch: "main", Port: 8000, Command: "python", Status: scan.StatusStarting, URL: "http://localhost:8000"},
				{Worktree: "old", Path: "/r/.wt/old", Branch: "refactor", Status: scan.StatusDown},
			},
		},
	}
}

func TestViewRenders(t *testing.T) {
	out := populated().View()
	for _, want := range []string{"myapp", ":3000", ":8000", "healthy", "starting", "http://localhost:3000"} {
		if !strings.Contains(out, want) {
			t.Errorf("View() missing %q\n%s", want, out)
		}
	}
	t.Logf("\n%s", out) // visible with `go test -v`
}

func TestViewHidesIdleWorktrees(t *testing.T) {
	out := populated().View()
	// The "refactor" worktree is down — it must not be listed, only counted.
	if strings.Contains(out, "refactor") {
		t.Errorf("down worktrees should not be shown in the dashboard:\n%s", out)
	}
	if !strings.Contains(out, "1 idle") {
		t.Errorf("idle worktrees should be summarized as a count:\n%s", out)
	}
}

func TestViewGroupsSameWorktree(t *testing.T) {
	out := populated().View()
	// The branch "main" backs two servers but should be printed once (the
	// second row is grouped under the first).
	if n := strings.Count(out, "main"); n != 1 {
		t.Errorf("expected the worktree/branch to be printed once for its two servers, saw %d", n)
	}
}

func TestViewLoadingAndEmpty(t *testing.T) {
	if out := (model{}).View(); !strings.Contains(out, "scanning") {
		t.Errorf("initial view should show scanning, got:\n%s", out)
	}
	if out := (model{updated: time.Unix(0, 0)}).View(); !strings.Contains(out, "no worktrees found") {
		t.Errorf("empty view should say no worktrees, got:\n%s", out)
	}
}
