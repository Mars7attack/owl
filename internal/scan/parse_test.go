package scan

import (
	"reflect"
	"testing"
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
