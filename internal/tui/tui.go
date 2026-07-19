// Package tui renders the live dev-server dashboard — the `owl` command with no
// arguments. It runs the same scan as `owl ls` on a refresh loop and draws a
// "cockpit / dense status board": a mission-control summary chip bar, then tight
// scannable rows. Status is calm by default (a colored dot + word) with a modern
// soft red pill for a 5xx; pink carries the chrome (brand, worktree, ports, agent
// tag); a cyan gutter marks the selection.
//
// Observation-first: the only state-changing action is killing the selected
// server (with a confirmation); it never launches or assigns ports.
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

	"github.com/Mars7attack/owl/internal/scan"
)

// Column budgets. Widths are clamped so the board stays tidy even when a
// worktree or branch name is long; the URL is rendered without its scheme to
// claw back horizontal space for the dense layout.
const (
	worktreeMax = 16
	branchMax   = 16
	ramWidth    = 7  // RAM cell width — fits "340M" / "1.2G"
	pillWidth   = 11 // inner width of the status cell / pill, incl. glyph + label
)

// Palette — vivid but disciplined. Status colors carry meaning (green up, amber
// starting, red error); pink is the chrome accent that ties owl to the user's
// terminal theme.
var (
	plain = lipgloss.NewStyle()

	// Chrome.
	brandStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("213")) // owl pink
	repoStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("231"))
	dimStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	faintStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	ruleStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("238"))
	clockStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("117"))
	errMsgStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("203"))
	flashStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("213"))

	// Row content.
	headerStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Bold(true)
	projectStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("117")).Bold(true)
	wtStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("213"))            // pink (ports are bold pink for hierarchy)
	branchStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("147"))            // soft violet
	portStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("213")).Bold(true) // pink — the value you scan for most
	ramStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("208"))            // orange — echoes hoot
	uptimeStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("108"))

	// Per-status accent colors, used for the chip text, the dot+word status, and
	// the row gutter.
	healthyColor  = lipgloss.Color("42")  // green
	startingColor = lipgloss.Color("214") // amber
	errorColor    = lipgloss.Color("203") // red
	idleColor     = lipgloss.Color("240") // grey

	// Muted dark fills for the modern "soft" chips/pills — bright text on a dark
	// tint, softer and more contemporary than full-saturation inverse blocks.
	healthyBg  = lipgloss.Color("22") // dark green
	startingBg = lipgloss.Color("58") // dark amber
	errorBg    = lipgloss.Color("52") // dark red

	// Selection accent — cyan, to stand apart from the pink chrome.
	cursorBar = lipgloss.NewStyle().Foreground(lipgloss.Color("51")).Bold(true)
	selBg     = lipgloss.NewStyle().Background(lipgloss.Color("236"))
)

// Run starts the dashboard and blocks until the user quits.
func Run(scanner *scan.Scanner, repoDirs []string, scope string, interval time.Duration) error {
	m := newModel(scanner, repoDirs, scope, interval)
	_, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
	return err
}

type killTarget struct {
	pid  int
	desc string
}

type model struct {
	scanner  *scan.Scanner
	repoDirs []string
	scope    string
	interval time.Duration

	result      scan.Result
	err         error
	updated     time.Time
	scanning    bool
	cursor      int
	width       int
	flash       string      // transient status message (opened / copied / killed)
	pendingKill *killTarget // set while awaiting kill confirmation
}

// newModel seeds sane defaults; width is filled in by the first WindowSizeMsg.
func newModel(scanner *scan.Scanner, repoDirs []string, scope string, interval time.Duration) model {
	return model{
		scanner:  scanner,
		repoDirs: repoDirs,
		scope:    scope,
		interval: interval,
		width:    100, // assume ~100 cols until the terminal tells us otherwise
	}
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
		res, err := m.scanner.SnapshotMany(m.repoDirs)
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

	case tea.WindowSizeMsg:
		m.width = msg.Width
		return m, nil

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
		if s, ok := selected(vis, m.cursor); ok && s.URL != "" {
			m.flash = "opened " + s.URL
			return m, openCmd(s.URL)
		}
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

// visible returns only worktrees with a running server (Port != 0). Idle/down
// worktrees are summarized as a count rather than listed — the board shows
// what's up.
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

func openCmd(url string) tea.Cmd {
	return func() tea.Msg {
		_ = openURL(url)
		return nil
	}
}

func killCmd(pid int) tea.Cmd {
	return func() tea.Msg {
		return killResultMsg{pid: pid, err: killProcess(pid)}
	}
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
