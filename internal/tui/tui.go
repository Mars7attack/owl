// Package tui renders the live dev-server dashboard — the `owl` command with no
// arguments. It runs the same scan as `owl ls` on a refresh loop and draws a
// table you keep in the corner of your screen. It is observation-first: the
// only state-changing action is killing the selected server (with a
// confirmation); it never launches or assigns ports.
package tui

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/originlabs/owl/internal/scan"
)

const (
	worktreeMax = 16
	branchMax   = 16
	urlWidth    = 23
)

var (
	plain         = lipgloss.NewStyle()
	titleStyle    = lipgloss.NewStyle().Bold(true)
	dimStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	footerStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	accentStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("213")).Bold(true)
	agentStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("75")) // soft blue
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

type killTarget struct {
	pid  int
	desc string
}

type model struct {
	scanner  *scan.Scanner
	repoDir  string
	interval time.Duration

	result      scan.Result
	err         error
	updated     time.Time
	scanning    bool
	cursor      int
	flash       string      // transient status message (copied / killed / cancelled)
	pendingKill *killTarget // set while awaiting kill confirmation
}

type tickMsg time.Time

type resultMsg struct {
	res scan.Result
	err error
}

type killResultMsg struct {
	pid int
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
		return m.handleKey(msg.String())

	case tickMsg:
		m.scanning = true
		m.flash = ""
		// Re-arm the tick and kick off a scan; decoupled so a slow scan never
		// delays the next tick.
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

	case killResultMsg:
		if msg.err != nil {
			m.flash = fmt.Sprintf("kill PID %d failed: %v", msg.pid, msg.err)
		} else {
			m.flash = fmt.Sprintf("killed PID %d", msg.pid)
		}
		m.scanning = true
		return m, m.scanCmd() // refresh to reflect the kill
	}
	return m, nil
}

func (m model) handleKey(key string) (tea.Model, tea.Cmd) {
	// While a kill is pending, the next keypress confirms or cancels it.
	if m.pendingKill != nil {
		t := *m.pendingKill
		m.pendingKill = nil
		if key == "y" || key == "Y" {
			m.flash = "killing " + t.desc + "…"
			return m, killCmd(t.pid)
		}
		m.flash = "kill cancelled"
		return m, nil
	}

	m.flash = ""
	vis := m.visible()
	switch key {
	case "q", "ctrl+c", "esc":
		return m, tea.Quit
	case "r":
		m.scanning = true
		return m, m.scanCmd()
	case "up":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down":
		if m.cursor < len(vis)-1 {
			m.cursor++
		}
	case "o", "enter":
		return m, openSelectedCmd(vis, m.cursor)
	case "c":
		if s, ok := selected(vis, m.cursor); ok && s.URL != "" {
			if err := copyToClipboard(s.URL); err == nil {
				m.flash = "copied " + s.URL
			} else {
				m.flash = "copy failed"
			}
		}
	case "k":
		if s, ok := selected(vis, m.cursor); ok && s.PID != 0 {
			m.pendingKill = &killTarget{
				pid:  s.PID,
				desc: fmt.Sprintf("%s :%d (PID %d)", s.Command, s.Port, s.PID),
			}
		}
	}
	return m, nil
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
		plain.Width(7).Render("UPTIME") + " " +
		plain.Width(6).Render("PORT") + " " +
		plain.Width(urlWidth).Render("URL") + " AGENT"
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

		row := gutter +
			statusCell(s) + " " +
			plain.Width(w).Render(truncate(wt, w)) + " " +
			plain.Width(bw).Render(truncate(br, bw)) + " " +
			plain.Width(7).Render(humanizeUptime(s.Uptime)) + " " +
			plain.Width(6).Render(fmt.Sprintf(":%d", s.Port)) + " " +
			plain.Width(urlWidth).Render(truncate(s.URL, urlWidth)) + " " +
			agentStyle.Render(s.Agent)
		b.WriteString(row + "\n")
	}

	b.WriteString("\n")
	if m.pendingKill != nil {
		b.WriteString(errStyle.Render("kill "+m.pendingKill.desc+" ?") +
			dimStyle.Render("   [y] confirm    [any other key] cancel") + "\n")
	} else {
		if m.flash != "" {
			b.WriteString(accentStyle.Render(m.flash) + "\n")
		}
		foot := fmt.Sprintf("↑/↓ move · o open · c copy · k kill · r refresh · q quit · auto every %s", m.interval)
		b.WriteString(footerStyle.Render(foot) + "\n")
	}
	return b.String()
}

// visible returns only worktrees with a running server (healthy/starting/non-2xx).
// Idle/down worktrees are intentionally hidden from the dashboard — `owl` shows
// what's up; use `owl ls -a` to see everything.
func (m model) visible() []scan.Server {
	out := make([]scan.Server, 0, len(m.result.Servers))
	for _, s := range m.result.Servers {
		if s.Port != 0 {
			out = append(out, s)
		}
	}
	return out
}

func selected(vis []scan.Server, cursor int) (scan.Server, bool) {
	if cursor < 0 || cursor >= len(vis) {
		return scan.Server{}, false
	}
	return vis[cursor], true
}

func openSelectedCmd(vis []scan.Server, cursor int) tea.Cmd {
	s, ok := selected(vis, cursor)
	if !ok || s.URL == "" {
		return nil
	}
	return func() tea.Msg {
		_ = openURL(s.URL)
		return nil
	}
}

func killCmd(pid int) tea.Cmd {
	return func() tea.Msg {
		return killResultMsg{pid: pid, err: killProcess(pid)}
	}
}

func statusCell(s scan.Server) string {
	switch s.Status {
	case scan.StatusHealthy:
		return healthyStyle.Width(11).Render("● healthy")
	case scan.StatusStarting:
		return startingStyle.Width(11).Render("◐ starting")
	case scan.StatusResponded:
		st := startingStyle
		if s.Code >= 500 {
			st = downStyle
		}
		return st.Width(11).Render(fmt.Sprintf("▲ %d", s.Code))
	default:
		return downStyle.Width(11).Render("✕ down")
	}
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

// humanizeUptime renders a duration compactly: "45s", "12m", "1h12m", "3d4h".
func humanizeUptime(d time.Duration) string {
	if d <= 0 {
		return ""
	}
	s := int(d.Seconds())
	switch {
	case s < 60:
		return fmt.Sprintf("%ds", s)
	case s < 3600:
		return fmt.Sprintf("%dm", s/60)
	case s < 86400:
		h, m := s/3600, (s%3600)/60
		if m == 0 {
			return fmt.Sprintf("%dh", h)
		}
		return fmt.Sprintf("%dh%dm", h, m)
	default:
		dd, h := s/86400, (s%86400)/3600
		if h == 0 {
			return fmt.Sprintf("%dd", dd)
		}
		return fmt.Sprintf("%dd%dh", dd, h)
	}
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

func copyToClipboard(s string) error {
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("pbcopy")
	} else {
		cmd = exec.Command("xclip", "-selection", "clipboard")
	}
	cmd.Stdin = strings.NewReader(s)
	return cmd.Run()
}

// killProcess sends SIGTERM, then SIGKILL if the process is still alive after a
// short grace period.
func killProcess(pid int) error {
	if pid < 2 {
		return fmt.Errorf("refusing to kill pid %d", pid)
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	if err := proc.Signal(syscall.SIGTERM); err != nil {
		return err
	}
	time.Sleep(1500 * time.Millisecond)
	if proc.Signal(syscall.Signal(0)) == nil { // still alive → force
		_ = proc.Signal(syscall.SIGKILL)
	}
	return nil
}
