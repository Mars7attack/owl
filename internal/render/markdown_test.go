package render

import (
	"strings"
	"testing"

	"github.com/originlabs/owl/internal/scan"
)

func sample() scan.Result {
	return scan.Result{
		Repo: "myapp",
		Servers: []scan.Server{
			{Worktree: "myapp", Branch: "main", Port: 3000, Command: "node", Status: scan.StatusHealthy, URL: "http://localhost:3000"},
			{Worktree: "feat", Branch: "fix/login", Port: 8000, Command: "python3", Status: scan.StatusStarting, URL: "http://localhost:8000"},
			{Worktree: "old", Branch: "refactor", Status: scan.StatusDown},
		},
	}
}

func TestMarkdownRunningServers(t *testing.T) {
	out := Markdown(sample(), false)
	for _, line := range []string{
		"# myapp dev servers (2 running)",
		"- main :3000 healthy http://localhost:3000 (node)",
		"- fix/login :8000 starting http://localhost:8000 (python3)",
	} {
		if !strings.Contains(out, line) {
			t.Errorf("output missing %q\n---\n%s", line, out)
		}
	}
	if strings.Contains(out, "(down)") {
		t.Errorf("idle worktrees should be summarized, not listed, by default:\n%s", out)
	}
	if !strings.Contains(out, "1 worktrees idle") {
		t.Errorf("expected an idle summary line:\n%s", out)
	}
}

func TestMarkdownAll(t *testing.T) {
	out := Markdown(sample(), true)
	if !strings.Contains(out, "- refactor (down)") {
		t.Errorf("with all=true, idle worktrees should be listed:\n%s", out)
	}
	if strings.Contains(out, "idle (no server)") {
		t.Errorf("with all=true, there should be no idle summary:\n%s", out)
	}
}

func TestMarkdownEmpty(t *testing.T) {
	out := Markdown(scan.Result{Repo: "x"}, false)
	if !strings.Contains(out, "no worktrees found") {
		t.Errorf("empty result should say so, got:\n%s", out)
	}
}
