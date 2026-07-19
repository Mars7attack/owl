package scan

import (
	"testing"
	"time"
)

func TestAttributeLongestPrefix(t *testing.T) {
	worktrees := []Worktree{
		{Path: "/r", Branch: "main"},
		{Path: "/r/.wt/a", Branch: "feat/a"},
		{Path: "/r2", Branch: "other"},
	}
	listeners := []Listener{
		{Port: 3000, PID: 1, Command: "node"},
		{Port: 3000, PID: 1, Command: "node"}, // duplicate socket (IPv4 + IPv6)
		{Port: 8000, PID: 2, Command: "python3"},
		{Port: 5432, PID: 9, Command: "postgres"},
	}
	cwds := map[int]string{
		1: "/r/.wt/a/frontend", // nested: must bind to /r/.wt/a, not /r
		2: "/r",
		9: "/opt/pg", // belongs to no worktree
	}

	got := attribute(worktrees, listeners, cwds)

	byPort := map[int]Server{}
	for _, s := range got {
		byPort[s.Port] = s
	}

	if len(got) != 3 {
		t.Fatalf("want 3 rows (2 servers + 1 down), got %d: %+v", len(got), got)
	}
	if s := byPort[3000]; s.Path != "/r/.wt/a" || s.Branch != "feat/a" {
		t.Errorf(":3000 should bind to the nested worktree, got %+v", s)
	}
	if s := byPort[8000]; s.Path != "/r" {
		t.Errorf(":8000 should bind to the main worktree, got %+v", s)
	}
	if _, ok := byPort[5432]; ok {
		t.Errorf("postgres (no worktree) should be excluded")
	}
	if s := byPort[0]; s.Path != "/r2" || s.Status != StatusDown {
		t.Errorf("/r2 should be a single down row, got %+v", s)
	}
	if got := byPort[3000].URL; got != "http://localhost:3000" {
		t.Errorf("url = %q", got)
	}
}

func TestAttributeIgnoresEphemeralPorts(t *testing.T) {
	worktrees := []Worktree{{Path: "/r", Branch: "main"}}
	listeners := []Listener{
		{Port: 3000, PID: 1, Command: "node"},
		{Port: 51072, PID: 2, Command: "Google Chrome"}, // devtools, cwd inside the worktree
	}
	cwds := map[int]string{1: "/r", 2: "/r/sub"}

	got := attribute(worktrees, listeners, cwds)

	if len(got) != 1 || got[0].Port != 3000 {
		t.Fatalf("ephemeral Chrome port should be filtered, leaving only :3000; got %+v", got)
	}
}

func TestPathContains(t *testing.T) {
	cases := []struct {
		parent, child string
		want          bool
	}{
		{"/a/b", "/a/b", true},
		{"/a/b", "/a/b/c", true},
		{"/a/b", "/a/bc", false}, // segment boundary, not raw prefix
		{"/a/b", "/a", false},
	}
	for _, c := range cases {
		if got := pathContains(c.parent, c.child); got != c.want {
			t.Errorf("pathContains(%q, %q) = %v, want %v", c.parent, c.child, got, c.want)
		}
	}
}

// --- fakes for the full pipeline ---

type fakePorts struct{ ls []Listener }

func (f fakePorts) Listeners() ([]Listener, error) { return f.ls, nil }

type fakeCwds struct{ m map[int]string }

func (f fakeCwds) Cwds([]int) (map[int]string, error) { return f.m, nil }

type fakeWts struct{ w []Worktree }

func (f fakeWts) Worktrees(string) ([]Worktree, error) { return f.w, nil }

type fakeHealth struct {
	status Status
	code   int
}

func (f fakeHealth) Check(string) (Status, int) { return f.status, f.code }

type fakeUptimes struct{ m map[int]time.Duration }

func (f fakeUptimes) Uptimes([]int) (map[int]time.Duration, error) { return f.m, nil }

type fakeAgents struct{ procs []AgentProc }

func (f fakeAgents) Agents() ([]AgentProc, error) { return f.procs, nil }

func TestSnapshot(t *testing.T) {
	s := &Scanner{
		Ports:     fakePorts{ls: []Listener{{Port: 3000, PID: 1, Command: "node"}}},
		Cwds:      fakeCwds{m: map[int]string{1: "/r/frontend", 7: "/r/sub"}},
		Worktrees: fakeWts{w: []Worktree{{Path: "/r", Branch: "main"}}},
		Health:    fakeHealth{status: StatusHealthy, code: 200},
		Uptimes:   fakeUptimes{m: map[int]time.Duration{1: 2 * time.Hour}},
		Agents:    fakeAgents{procs: []AgentProc{{PID: 7, Label: "claude"}}},
	}

	res, err := s.Snapshot("/r")
	if err != nil {
		t.Fatal(err)
	}
	if res.Repo != "r" {
		t.Errorf("repo = %q, want r", res.Repo)
	}
	if len(res.Servers) != 1 {
		t.Fatalf("want 1 server, got %d", len(res.Servers))
	}
	got := res.Servers[0]
	if got.Status != StatusHealthy || got.Code != 200 {
		t.Errorf("health not applied: status=%q code=%d", got.Status, got.Code)
	}
	if got.Uptime != 2*time.Hour {
		t.Errorf("uptime not applied: %v", got.Uptime)
	}
	if got.Agent != "claude" {
		t.Errorf("agent not applied: %q (agent process cwd /r/sub should tag worktree /r)", got.Agent)
	}
}

type fakeWtsByDir struct{ m map[string][]Worktree }

func (f fakeWtsByDir) Worktrees(dir string) ([]Worktree, error) { return f.m[dir], nil }

func TestSnapshotMany(t *testing.T) {
	s := &Scanner{
		Ports: fakePorts{ls: []Listener{
			{Port: 3000, PID: 1, Command: "node"},
			{Port: 8000, PID: 2, Command: "python3"},
		}},
		Cwds: fakeCwds{m: map[int]string{
			1: "/apps/a/frontend",
			2: "/apps/b/api",
		}},
		Worktrees: fakeWtsByDir{m: map[string][]Worktree{
			"/apps/a": {{Path: "/apps/a", Branch: "main"}},
			"/apps/b": {{Path: "/apps/b", Branch: "main"}},
		}},
		Health:  fakeHealth{status: StatusHealthy, code: 200},
		Uptimes: fakeUptimes{m: map[int]time.Duration{}},
		Agents:  fakeAgents{},
	}

	res, err := s.SnapshotMany([]string{"/apps/a", "/apps/b"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Repo != "2 projects" {
		t.Errorf("repo label = %q, want 2 projects", res.Repo)
	}
	if len(res.Projects) != 2 || res.Projects[0] != "a" || res.Projects[1] != "b" {
		t.Errorf("projects = %+v, want [a b]", res.Projects)
	}
	if len(res.Servers) != 2 {
		t.Fatalf("want 2 servers, got %+v", res.Servers)
	}
	byPort := map[int]Server{}
	for _, srv := range res.Servers {
		byPort[srv.Port] = srv
	}
	if byPort[3000].Project != "a" || byPort[8000].Project != "b" {
		t.Errorf("project attribution failed: %+v", res.Servers)
	}
}
