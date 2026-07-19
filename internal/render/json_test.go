package render

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Mars7attack/owl/internal/scan"
)

func sample() scan.Result {
	return scan.Result{
		Repo: "myapp",
		Servers: []scan.Server{
			{Worktree: "myapp", Branch: "main", Port: 3000, Command: "node", Status: scan.StatusHealthy, Code: 200, URL: "http://localhost:3000", Uptime: 72 * time.Minute, Agent: "claude"},
			{Worktree: "feat", Branch: "fix/login", Port: 8000, Command: "python3", Status: scan.StatusResponded, Code: 500, URL: "http://localhost:8000", Uptime: 3 * time.Minute, Agent: "codex"},
			{Worktree: "old", Branch: "refactor", Status: scan.StatusDown},
		},
	}
}

// decode parses the rendered output back into a generic structure, asserting it
// is always valid JSON, and returns the top-level map plus the servers slice.
func decode(t *testing.T, out string) (map[string]any, []map[string]any) {
	t.Helper()
	var top map[string]any
	if err := json.Unmarshal([]byte(out), &top); err != nil {
		t.Fatalf("output is not valid JSON: %v\n---\n%s", err, out)
	}
	raw, _ := top["servers"].([]any)
	servers := make([]map[string]any, len(raw))
	for i, s := range raw {
		servers[i], _ = s.(map[string]any)
	}
	return top, servers
}

func TestJSONRunningServers(t *testing.T) {
	out := JSON(sample(), false)
	top, servers := decode(t, out)

	if top["repo"] != "myapp" {
		t.Errorf("repo = %v, want myapp", top["repo"])
	}
	if top["up"].(float64) != 2 {
		t.Errorf("up = %v, want 2", top["up"])
	}
	if top["idle"].(float64) != 1 { // the down worktree is summarized, not listed
		t.Errorf("idle = %v, want 1", top["idle"])
	}
	if len(servers) != 2 {
		t.Fatalf("expected 2 listed servers, got %d\n%s", len(servers), out)
	}

	main := servers[0]
	if main["worktree"] != "myapp" || main["branch"] != "main" || main["port"].(float64) != 3000 {
		t.Errorf("unexpected first server: %+v", main)
	}
	if main["status"] != "healthy" {
		t.Errorf("status = %v, want healthy", main["status"])
	}
	if main["uptime"] != "1h12m" {
		t.Errorf("uptime = %v, want 1h12m", main["uptime"])
	}
	if main["agent"] != "claude" {
		t.Errorf("agent = %v, want claude", main["agent"])
	}
	if _, ok := main["code"]; ok {
		t.Errorf("healthy server should not carry a code: %+v", main)
	}

	errSrv := servers[1]
	if errSrv["status"] != "error" {
		t.Errorf("5xx status = %v, want error", errSrv["status"])
	}
	if errSrv["code"].(float64) != 500 {
		t.Errorf("5xx code = %v, want 500", errSrv["code"])
	}

	if strings.Contains(out, "refactor") {
		t.Errorf("idle worktree should be summarized, not listed:\n%s", out)
	}
}

func TestJSONAll(t *testing.T) {
	out := JSON(sample(), true)
	top, servers := decode(t, out)

	if _, ok := top["idle"]; ok {
		t.Errorf("with all=true there should be no idle count:\n%s", out)
	}
	if len(servers) != 3 {
		t.Fatalf("with all=true every worktree is listed, got %d\n%s", len(servers), out)
	}
	down := servers[2]
	if down["branch"] != "refactor" || down["status"] != "down" {
		t.Errorf("expected a down entry for refactor, got %+v", down)
	}
	if _, ok := down["port"]; ok {
		t.Errorf("a down worktree should omit the port: %+v", down)
	}
	if _, ok := down["uptime"]; ok {
		t.Errorf("a down worktree should omit uptime: %+v", down)
	}
}

func TestJSONEmpty(t *testing.T) {
	out := JSON(scan.Result{Repo: "x"}, false)
	top, servers := decode(t, out)
	if top["up"].(float64) != 0 || len(servers) != 0 {
		t.Errorf("empty result should report up=0 and no servers:\n%s", out)
	}
}

func TestJSONWorkspaceIncludesProjects(t *testing.T) {
	out := JSON(scan.Result{
		Repo:     "2 projects",
		Projects: []string{"api", "web"},
		Servers: []scan.Server{
			{Project: "api", Worktree: "main", Branch: "main", Port: 8000, Command: "go", Status: scan.StatusHealthy},
			{Project: "web", Worktree: "main", Branch: "main", Port: 3000, Command: "node", Status: scan.StatusHealthy},
		},
	}, false)
	top, servers := decode(t, out)

	projects, ok := top["projects"].([]any)
	if !ok || len(projects) != 2 {
		t.Fatalf("projects missing from workspace JSON:\n%s", out)
	}
	if servers[0]["project"] != "api" || servers[1]["project"] != "web" {
		t.Errorf("server project fields missing: %+v", servers)
	}
}
