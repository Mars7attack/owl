// Package render turns a scan result into the JSON that `owl ls` prints for AI
// agents and scripts. JSON makes the fields self-describing — an agent reads
// the keys instead of guessing the meaning of positional columns.
//
// The layout is "one server object per line": correct JSON, but laid out so
// the output stays scannable for a human and lean on tokens (no per-field
// indentation).
package render

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/originlabs/owl/internal/scan"
)

// serverJSON is one server in the output. Zero-valued fields are omitted, so a
// down worktree is just {worktree, branch, status} and a healthy server with
// no agent drops the agent key entirely.
type serverJSON struct {
	Worktree string `json:"worktree"`
	Branch   string `json:"branch"`
	Port     int    `json:"port,omitempty"`
	Status   string `json:"status"`
	Code     int    `json:"code,omitempty"` // HTTP code, only for a 5xx "error"
	Uptime   string `json:"uptime,omitempty"`
	RAMMB    int    `json:"ram_mb,omitempty"` // listener PID + descendants, megabytes
	Command  string `json:"command,omitempty"`
	Agent    string `json:"agent,omitempty"` // "claude" / "codex"
}

// JSON renders a scan result. By default only running servers are listed and
// idle worktrees collapse into an "idle" count (token-cheap for agents); when
// all is true every idle worktree is listed too as a {status:"down"} entry and
// the count is dropped.
//
//	{
//	  "repo": "myapp",
//	  "up": 2,
//	  "idle": 3,
//	  "servers": [
//	    {"worktree":"main","branch":"main","port":3000,"status":"healthy","uptime":"1h12m","command":"node","agent":"claude"},
//	    {"worktree":"feat","branch":"fix/login","port":8000,"status":"error","code":500,"uptime":"3m","command":"python3"}
//	  ]
//	}
func JSON(r scan.Result, all bool) string {
	repo := r.Repo
	if repo == "" {
		repo = "repo"
	}

	up, idle := 0, 0
	var lines []string
	for _, s := range r.Servers {
		if s.Port == 0 { // idle worktree (nothing listening)
			if !all {
				idle++
				continue
			}
		} else {
			up++
		}

		sj := serverJSON{
			Worktree: s.Worktree,
			Branch:   s.Branch,
			Port:     s.Port,
			Status:   statusLabel(s),
			Uptime:   scan.HumanizeUptime(s.Uptime),
			RAMMB:    int(s.RAMBytes / (1024 * 1024)),
			Command:  s.Command,
			Agent:    s.Agent,
		}
		if s.Status == scan.StatusResponded {
			sj.Code = s.Code // surface the code only for a 5xx
		}

		row, _ := json.Marshal(sj)
		lines = append(lines, "    "+string(row))
	}

	repoKey, _ := json.Marshal(repo) // proper escaping for the repo name

	var b strings.Builder
	b.WriteString("{\n")
	fmt.Fprintf(&b, "  \"repo\": %s,\n", repoKey)
	fmt.Fprintf(&b, "  \"up\": %d,\n", up)
	if !all {
		fmt.Fprintf(&b, "  \"idle\": %d,\n", idle)
	}
	if len(lines) == 0 {
		b.WriteString("  \"servers\": []\n")
	} else {
		b.WriteString("  \"servers\": [\n")
		b.WriteString(strings.Join(lines, ",\n"))
		b.WriteString("\n  ]\n")
	}
	b.WriteString("}\n")
	return b.String()
}

// statusLabel maps the internal status to the agent-facing word. The internal
// "responded" (a 5xx) surfaces as the clearer "error".
func statusLabel(s scan.Server) string {
	if s.Status == scan.StatusResponded {
		return "error"
	}
	return string(s.Status)
}
