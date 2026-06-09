// Package tui renders the live dev-server dashboard — the `owl` command with no
// arguments. It runs the same scan as `owl ls` on a refresh loop and draws a
// table you keep in the corner of your screen. It is read-only: you can open a
// server in the browser, but never launch or kill anything.
package tui

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/originlabs/owl/internal/scan"
)

const (
	worktreeMax = 18
	branchMax   = 28
)

var (
	plain         = lipgloss.NewStyle()
	titleStyle    = lipgloss.NewStyle().Bold(true)
	dimStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	footerStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	accentStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("213")).Bold(true)
	errStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("203")).Bold(true)
	healthyStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))  // green
	startingStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("214")) // amber
	downStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("203")) // red
)

// Run starts the dashboard and blocks until the user quits.
func Run(scanner *scan.Scanner, repoDir string, interval time.Duration) error {
	m := model{scanner: scanner, repoDir: repoDir, interval: interval}
	_, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
	return err
}

type model struct {
	scanner  *scan.Scanner
	repoDir  string
	interval time.Duration

	result   scan.Result
	err      error
	updated  time.Time
	scanning bool
	cursor   int
}

type tickMsg time.Time

type resultMsg struct {
	res scan.Result
	err error
}

func (m model) Init() tea.Cmd {
	return tea.Batch(m.scanCmd(), tickCmd(m.interval))
}

func (m model) scanCmd() tea.Cmd {
	return func() tea.Msg {
		res, err := m.scanner.Snapshot(m.repoDir)
		return resultMsg{res: res, err: err}
	}
}

func tickCmd(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c", "esc":
			return m, tea.Quit
		case "r":
			m.scanning = true
			return m, m.scanCmd()
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.visible())-1 {
				m.cursor++
			}
		case "o", "enter":
			return m, m.openSelected()
		}
		return m, nil

	case tickMsg:
		m.scanning = true
		// Re-arm the tick and kick off a scan; the two are decoupled so a slow
		// scan never delays the next tick.
		return m, tea.Batch(m.scanCmd(), tickCmd(m.interval))

	case resultMsg:
		m.scanning = false
		m.err = msg.err
		if msg.err == nil {
			m.result = msg.res
			m.updated = time.Now()
			if n := len(m.visible()); m.cursor > n-1 {
				m.cursor = max(0, n-1)
			}
		}
		return m, nil
	}
	return m, nil
}

func (m model) openSelected() tea.Cmd {
	vis := m.visible()
	if m.cursor < 0 || m.cursor >= len(vis) {
		return nil
	}
	url := vis[m.cursor].URL
	if url == "" {
		return nil
	}
	return func() tea.Msg {
		_ = openURL(url)
		return nil
	}
}

func (m model) View() string {
	var b strings.Builder

	vis := m.visible()
	idle := len(m.result.Servers) - len(vis)

	repo := m.result.Repo
	if repo == "" {
		repo = "—"
	}
	meta := fmt.Sprintf("  ·  %d up", len(vis))
	if idle > 0 {
		meta += fmt.Sprintf("  ·  %d idle", idle)
	}
	if !m.updated.IsZero() {
		meta += "  ·  updated " + m.updated.Format("15:04:05")
	}
	if m.scanning {
		meta += " ⟳"
	}
	b.WriteString(titleStyle.Render("🦉 "+repo) + dimStyle.Render(meta) + "\n")

	if m.err != nil {
		b.WriteString(errStyle.Render("error: "+m.err.Error()) + "\n")
	}
	b.WriteString("\n")

	if m.updated.IsZero() && m.err == nil {
		b.WriteString(dimStyle.Render("scanning…") + "\n")
		return b.String()
	}
	if len(m.result.Servers) == 0 {
		b.WriteString(dimStyle.Render("no worktrees found") + "\n")
		return b.String()
	}
	if len(vis) == 0 {
		b.WriteString(dimStyle.Render("no dev servers running") + "\n")
		return b.String()
	}

	w, bw := worktreeBranchWidths(vis)

	header := "  " +
		plain.Width(11).Render("STATUS") + " " +
		plain.Width(w).Render("WORKTREE") + " " +
		plain.Width(bw).Render("BRANCH") + " " +
		plain.Width(6).Render("PORT") + " URL"
	b.WriteString(dimStyle.Render(header) + "\n")

	prevPath := ""
	for i, s := range vis {
		gutter := "  "
		if i == m.cursor {
			gutter = accentStyle.Render("▸") + " "
		}

		wt, br := s.Worktree, s.Branch
		if s.Path == prevPath { // group extra servers under the same worktree
			wt, br = "", ""
		}
		prevPath = s.Path

		port := "—"
		if s.Port != 0 {
			port = fmt.Sprintf(":%d", s.Port)
		}

		row := gutter +
			statusCell(s.Status) + " " +
			plain.Width(w).Render(truncate(wt, w)) + " " +
			plain.Width(bw).Render(truncate(br, bw)) + " " +
			plain.Width(6).Render(port) + " " +
			s.URL
		b.WriteString(row + "\n")
	}

	b.WriteString("\n")
	foot := fmt.Sprintf("↑/↓ move · o open · r refresh · q quit · auto every %s", m.interval)
	b.WriteString(footerStyle.Render(foot) + "\n")
	return b.String()
}

func statusCell(s scan.Status) string {
	glyph, word, st := "✕", "down", downStyle
	switch s {
	case scan.StatusHealthy:
		glyph, word, st = "●", "healthy", healthyStyle
	case scan.StatusStarting:
		glyph, word, st = "◐", "starting", startingStyle
	}
	return st.Width(11).Render(glyph + " " + word)
}

// visible returns only worktrees with a running server (healthy or starting).
// Idle/down worktrees are intentionally hidden from the dashboard — `owl`
// shows what's up; use `owl ls -a` to see everything.
func (m model) visible() []scan.Server {
	out := make([]scan.Server, 0, len(m.result.Servers))
	for _, s := range m.result.Servers {
		if s.Port != 0 {
			out = append(out, s)
		}
	}
	return out
}

func worktreeBranchWidths(servers []scan.Server) (w, bw int) {
	w, bw = len("WORKTREE"), len("BRANCH")
	for _, s := range servers {
		if l := len([]rune(s.Worktree)); l > w {
			w = l
		}
		if l := len([]rune(s.Branch)); l > bw {
			bw = l
		}
	}
	return min(w, worktreeMax), min(bw, branchMax)
}

func truncate(s string, w int) string {
	r := []rune(s)
	if len(r) <= w {
		return s
	}
	if w <= 1 {
		return string(r[:w])
	}
	return string(r[:w-1]) + "…"
}

func openURL(url string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", url).Start()
	}
	return exec.Command("xdg-open", url).Start()
}
