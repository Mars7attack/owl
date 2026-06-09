package scan

import (
	"reflect"
	"testing"
	"time"
)

func TestParseWorktrees(t *testing.T) {
	in := "worktree /r\n" +
		"HEAD abc1234567890\n" +
		"branch refs/heads/main\n" +
		"\n" +
		"worktree /r/.worktrees/feat\n" +
		"HEAD def4567890123\n" +
		"branch refs/heads/fix/login\n" +
		"\n" +
		"worktree /r/.worktrees/loose\n" +
		"HEAD 0123456789abcdef\n" +
		"detached\n" +
		"\n" +
		"worktree /bare\n" +
		"bare\n"

	got := parseWorktrees(in)
	want := []Worktree{
		{Path: "/r", Branch: "main"},
		{Path: "/r/.worktrees/feat", Branch: "fix/login"},
		{Path: "/r/.worktrees/loose", Branch: "(detached 01234567)"},
		{Path: "/bare", Branch: "(bare)"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseWorktrees:\n got %+v\nwant %+v", got, want)
	}
}

func TestParsePort(t *testing.T) {
	cases := map[string]int{
		"*:3000":         3000,
		"127.0.0.1:5432": 5432,
		"[::1]:8080":     8080,
		"*:*":            0,
		"garbage":        0,
	}
	for in, want := range cases {
		if got := parsePort(in); got != want {
			t.Errorf("parsePort(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestParseEtime(t *testing.T) {
	cases := map[string]time.Duration{
		"07":         7 * time.Second,
		"12:07":      12*time.Minute + 7*time.Second,
		"01:12:07":   time.Hour + 12*time.Minute + 7*time.Second,
		"2-03:04:05": 2*24*time.Hour + 3*time.Hour + 4*time.Minute + 5*time.Second,
	}
	for in, want := range cases {
		if got := parseEtime(in); got != want {
			t.Errorf("parseEtime(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestDetectAgent(t *testing.T) {
	cases := map[string]string{
		"claude":                     "claude",
		"/Users/x/.local/bin/claude": "claude",
		"/Users/x/.local/share/claude/versions/2.1.169": "claude",
		"codex":                "codex",
		"/opt/codex/bin/codex": "codex",
		"/r/.claude/worktrees/a/backend/.venv/bin/python3": "", // path contains "claude" but the binary is python
		"node": "",
	}
	for in, want := range cases {
		if got := detectAgent(in); got != want {
			t.Errorf("detectAgent(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseAgents(t *testing.T) {
	in := "  17099 claude\n" +
		" 55029 /Users/x/.claude/worktrees/a/backend/.venv/bin/python3\n" +
		" 18580 /Users/x/.local/share/claude/versions/2.1.169\n" +
		"   900 node\n"
	got := parseAgents(in)
	want := []AgentProc{{PID: 17099, Label: "claude"}, {PID: 18580, Label: "claude"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseAgents:\n got %+v\nwant %+v", got, want)
	}
}

func TestAssignAgents(t *testing.T) {
	wts := []Worktree{{Path: "/r", Branch: "main"}, {Path: "/r/.wt/a", Branch: "feat"}}
	procs := []AgentProc{{PID: 1, Label: "claude"}, {PID: 2, Label: "codex"}}
	cwds := map[int]string{1: "/r", 2: "/r/.wt/a/frontend"} // pid 2 nested → longest-prefix /r/.wt/a

	got := assignAgents(wts, procs, cwds)
	if got["/r"] != "claude" {
		t.Errorf("/r should be claude, got %q", got["/r"])
	}
	if got["/r/.wt/a"] != "codex" {
		t.Errorf("/r/.wt/a should be codex (nested match), got %q", got["/r/.wt/a"])
	}
}

func TestParseListeners(t *testing.T) {
	// Two file descriptors (IPv4 + IPv6) for the same node socket, then another
	// process. lsof emits both fds; deduplication happens later in attribute.
	in := "p412\ncnode\nf16\nn*:3000\nf17\nn*:3000\n" +
		"p880\ncControlCenter\nf8\nn*:7000\n"

	got := parseListeners(in)
	want := []Listener{
		{Port: 3000, PID: 412, Command: "node"},
		{Port: 3000, PID: 412, Command: "node"},
		{Port: 7000, PID: 880, Command: "ControlCenter"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseListeners:\n got %+v\nwant %+v", got, want)
	}
}
