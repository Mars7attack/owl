package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/Mars7attack/owl/internal/scan"
)

// seededModel builds a model with a fixed snapshot, bypassing the real Scanner
// so View() can be exercised without any processes or git repo.
func seededModel() model {
	m := newModel(nil, []string{"/tmp/repo"}, "", 2*time.Second)
	m.width = 100
	m.updated = time.Unix(1_700_000_000, 0)
	m.result = scan.Result{
		Repo: "purple_owl",
		Servers: []scan.Server{
			{
				Worktree: "main", Path: "/r/main", Branch: "main",
				Port: 3000, PID: 111, Command: "node",
				Status: scan.StatusHealthy, Code: 200,
				URL: "http://localhost:3000", Uptime: 72 * time.Minute,
				RAMBytes: 512 * 1024 * 1024, Agent: "claude",
			},
			{
				Worktree: "checkout", Path: "/r/checkout", Branch: "fix/pay",
				Port: 5173, PID: 222, Command: "node",
				Status: scan.StatusResponded, Code: 500,
				URL: "http://localhost:5173", Uptime: 3 * time.Minute, Agent: "codex",
			},
			{
				Worktree: "api", Path: "/r/api", Branch: "feat/api",
				Port: 8000, PID: 333, Command: "python3",
				Status: scan.StatusStarting, Code: 0,
				URL: "http://localhost:8000", Uptime: 45 * time.Second,
			},
			// Idle/down worktree — should be summarized as a count, not listed.
			{
				Worktree: "stale", Path: "/r/stale", Branch: "old/thing",
				Port: 0, Status: scan.StatusDown,
			},
		},
	}
	return m
}

func TestViewRendersServers(t *testing.T) {
	m := seededModel()

	var out string
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("View() panicked: %v", r)
			}
		}()
		out = m.View()
	}()

	wants := []string{
		"OWL",
		"purple_owl",
		"UP",       // chip bar count
		"ERR",      // 5xx error chip + pill
		"idle",     // idle worktree summarized
		"main",     // worktree
		"fix/pay",  // branch
		"500",      // the 5xx code is shown
		"starting", // calm starting status
		"healthy",  // calm healthy status
		":3000",    // port
		"RAM",      // RAM column header
		"512M",     // humanized per-server RAM
		"claude",   // agent tag
		"codex",    // agent tag
		"1h12m",    // humanized uptime
		"45s",      // humanized uptime
		"kill",     // footer hint
		"quit",     // footer hint
	}
	for _, w := range wants {
		if !strings.Contains(out, w) {
			t.Errorf("View() output missing %q\n---\n%s", w, out)
		}
	}

	if strings.Contains(out, "old/thing") {
		t.Errorf("idle worktree should be summarized, not listed:\n%s", out)
	}

	t.Logf("\n%s", out) // visible with `go test -v`
}

func TestViewSelectionMoves(t *testing.T) {
	m := seededModel()
	if got := len(m.visible()); got != 3 {
		t.Fatalf("expected 3 visible servers, got %d", got)
	}

	m2, _ := m.handleKey("down")
	m3, _ := m2.(model).handleKey("down")
	mm := m3.(model)
	if mm.cursor != 2 {
		t.Errorf("cursor = %d, want 2", mm.cursor)
	}
	m4, _ := mm.handleKey("down") // past the end clamps
	if c := m4.(model).cursor; c != 2 {
		t.Errorf("cursor past end = %d, want 2", c)
	}
}

func TestViewWorkspaceColumn(t *testing.T) {
	m := newModel(nil, []string{"/apps/api", "/apps/web"}, "daily", 2*time.Second)
	m.width = 120
	m.updated = time.Unix(1_700_000_000, 0)
	m.result = scan.Result{
		Repo:     "2 projects",
		Projects: []string{"api", "web"},
		Servers: []scan.Server{
			{Project: "api", Worktree: "main", Path: "/apps/api", Branch: "main", Port: 8000, Status: scan.StatusHealthy},
			{Project: "web", Worktree: "main", Path: "/apps/web", Branch: "main", Port: 3000, Status: scan.StatusHealthy},
		},
	}

	out := m.View()
	for _, want := range []string{"daily", "PROJECT", "api", "web", ":8000", ":3000"} {
		if !strings.Contains(out, want) {
			t.Errorf("workspace View() missing %q\n---\n%s", want, out)
		}
	}
}

func TestViewEmptyAndQuit(t *testing.T) {
	m := newModel(nil, []string{"/tmp/repo"}, "", time.Second)
	m.width = 100
	m.updated = time.Unix(1_700_000_000, 0)

	if out := m.View(); !strings.Contains(out, "no worktrees found") {
		t.Errorf("empty View() should note no worktrees:\n%s", out)
	}

	if _, cmd := m.handleKey("q"); cmd == nil {
		t.Errorf("q should return a quit command")
	}
	if _, cmd := m.handleKey("ctrl+c"); cmd == nil {
		t.Errorf("ctrl+c should return a quit command")
	}
}

func TestKillConfirmFlow(t *testing.T) {
	m := seededModel() // cursor 0 = main, PID 111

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
	if _, cmd := mm.handleKey("y"); cmd == nil {
		t.Errorf("y should return a kill command")
	}
}
