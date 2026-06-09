package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/originlabs/owl/internal/scan"
)

func populated() model {
	return model{
		interval: 10 * time.Second,
		updated:  time.Unix(0, 0),
		result: scan.Result{
			Repo: "myapp",
			Servers: []scan.Server{
				{Worktree: "myapp", Path: "/r", Branch: "main", Port: 3000, PID: 111, Command: "node", Status: scan.StatusHealthy, Code: 200, URL: "http://localhost:3000", Uptime: 75 * time.Minute, Agent: "claude"},
				{Worktree: "myapp", Path: "/r", Branch: "main", Port: 8000, PID: 222, Command: "python", Status: scan.StatusStarting, URL: "http://localhost:8000", Uptime: 75 * time.Minute},
				{Worktree: "old", Path: "/r/.wt/old", Branch: "refactor", Status: scan.StatusDown},
			},
		},
	}
}

func TestViewRenders(t *testing.T) {
	out := populated().View()
	for _, want := range []string{"myapp", ":3000", ":8000", "healthy", "starting", "http://localhost:3000", "claude", "1h15m"} {
		if !strings.Contains(out, want) {
			t.Errorf("View() missing %q\n%s", want, out)
		}
	}
	t.Logf("\n%s", out) // visible with `go test -v`
}

func TestViewHidesIdleWorktrees(t *testing.T) {
	out := populated().View()
	if strings.Contains(out, "refactor") {
		t.Errorf("down worktrees should not be shown in the dashboard:\n%s", out)
	}
	if !strings.Contains(out, "1 idle") {
		t.Errorf("idle worktrees should be summarized as a count:\n%s", out)
	}
}

func TestViewGroupsSameWorktree(t *testing.T) {
	out := populated().View()
	if n := strings.Count(out, "main"); n != 1 {
		t.Errorf("the worktree/branch should be printed once for its two servers, saw %d", n)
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

func TestKillConfirmFlow(t *testing.T) {
	m := populated() // cursor 0 = the :3000 node, PID 111

	armed, _ := m.handleKey("k")
	mm := armed.(model)
	if mm.pendingKill == nil || mm.pendingKill.pid != 111 {
		t.Fatalf("k should arm a kill of the selected PID, got %+v", mm.pendingKill)
	}
	if !strings.Contains(mm.View(), "kill") {
		t.Errorf("confirm bar should be shown while a kill is pending:\n%s", mm.View())
	}

	// Any non-y key cancels.
	cancelled, _ := mm.handleKey("n")
	cm := cancelled.(model)
	if cm.pendingKill != nil || !strings.Contains(cm.flash, "cancel") {
		t.Errorf("non-y should cancel: pending=%+v flash=%q", cm.pendingKill, cm.flash)
	}

	// y confirms and returns a (kill) command — not executed here.
	_, cmd := mm.handleKey("y")
	if cmd == nil {
		t.Errorf("y should return a kill command")
	}
}
