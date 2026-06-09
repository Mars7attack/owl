package scan

import "testing"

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

type fakeHealth struct{ status Status }

func (f fakeHealth) Check(string) Status { return f.status }

func TestSnapshot(t *testing.T) {
	s := &Scanner{
		Ports:     fakePorts{ls: []Listener{{Port: 3000, PID: 1, Command: "node"}}},
		Cwds:      fakeCwds{m: map[int]string{1: "/r/frontend"}},
		Worktrees: fakeWts{w: []Worktree{{Path: "/r", Branch: "main"}}},
		Health:    fakeHealth{status: StatusHealthy},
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
	if res.Servers[0].Status != StatusHealthy {
		t.Errorf("status = %q, want healthy (health check should run)", res.Servers[0].Status)
	}
}
