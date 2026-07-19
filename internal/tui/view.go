package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/Mars7attack/owl/internal/scan"
)

// View draws the cockpit: a summary chip bar, a thin rule, the dense server
// rows, and a footer of key hints (or a kill confirmation).
func (m model) View() string {
	var b strings.Builder

	vis := m.visible()
	idle := len(m.result.Servers) - len(vis)

	b.WriteString(m.chipBar(vis, idle))
	b.WriteString("\n")
	b.WriteString(ruleStyle.Render(strings.Repeat("─", m.boardWidth())))
	b.WriteString("\n")

	if m.err != nil {
		b.WriteString(errMsgStyle.Render("⚠ scan error: "+m.err.Error()) + "\n")
	}

	switch {
	case m.updated.IsZero() && m.err == nil:
		b.WriteString(dimStyle.Render("  scanning…") + "\n")
	case len(m.result.Servers) == 0:
		b.WriteString(dimStyle.Render("  no worktrees found") + "\n")
	case len(vis) == 0:
		b.WriteString(dimStyle.Render("  all quiet — no dev servers running") + "\n")
	default:
		b.WriteString(m.rows(vis))
	}

	b.WriteString("\n")
	b.WriteString(m.footer())
	return b.String()
}

// chipBar is the mission-control summary: brand + repo on the left, then a run
// of soft count chips, the idle tally, and a clock with a scan indicator.
func (m model) chipBar(vis []scan.Server, idle int) string {
	up, starting, errs := tallies(vis)

	repo := m.result.Repo
	if m.scope != "" {
		repo = m.scope
	}
	if repo == "" {
		repo = "—"
	}

	left := brandStyle.Render("◆ OWL") + dimStyle.Render(" · ") + repoStyle.Render(repo)

	var chips []string
	chips = append(chips, chip(fmt.Sprintf("%d UP", up), healthyColor, healthyBg))
	if starting > 0 {
		chips = append(chips, chip(fmt.Sprintf("%d START", starting), startingColor, startingBg))
	}
	if errs > 0 {
		chips = append(chips, chip(fmt.Sprintf("%d ERR", errs), errorColor, errorBg))
	}
	if idle > 0 {
		chips = append(chips, faintStyle.Render(fmt.Sprintf("◌ %d idle", idle)))
	}

	right := ""
	if !m.updated.IsZero() {
		right = clockStyle.Render(m.updated.Format("15:04:05"))
	}
	if m.scanning {
		right += clockStyle.Render(" ⟳")
	}

	// Lay out: left … chips … right, padding the gap so the clock hugs the
	// right edge of the board when there's room.
	mid := strings.Join(chips, " ")
	leftMid := left + "   " + mid
	gap := m.boardWidth() - lipgloss.Width(leftMid) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	return leftMid + strings.Repeat(" ", gap) + right
}

// rows renders the dense server table. Servers belonging to the same worktree
// (e.g. a front- and back-end) are grouped: only the first row repeats the
// worktree + branch, the rest indent under it.
func (m model) rows(vis []scan.Server) string {
	showProject := len(m.result.Projects) > 1 || showsProjectColumn(vis)
	pW, wW, bW := columnWidths(vis)

	var b strings.Builder
	header := "  " +
		plain.Width(pillWidth).Render("STATUS") + "  "
	if showProject {
		header += plain.Width(pW).Render("PROJECT") + " "
	}
	header += plain.Width(wW).Render("WORKTREE") + " " +
		plain.Width(bW).Render("BRANCH") + " " +
		plain.Width(6).Render("UPTIME") + " " +
		plain.Width(6).Render("PORT") + " " +
		plain.Width(ramWidth).Render("RAM") + " AGENT"
	b.WriteString(headerStyle.Render(header) + "\n")

	prevPath := ""
	for i, s := range vis {
		selectedRow := i == m.cursor

		// Left gutter: bright cyan bar on the selected row, else a thin
		// status-colored tick (keeps at-a-glance color without heavy pills).
		var gutter string
		if selectedRow {
			gutter = cursorBar.Render("▌ ")
		} else {
			gutter = lipgloss.NewStyle().Foreground(statusColor(s)).Render("▏ ")
		}

		pr, wt, br := s.Project, s.Worktree, s.Branch
		if s.Path == prevPath { // continuation row for the same worktree
			pr, wt, br = "", "", "↳"
		}
		prevPath = s.Path

		body := statusCell(s) + "  "
		if showProject {
			body += projectStyle.Render(pad(truncate(pr, pW), pW)) + " "
		}
		body += wtStyle.Render(pad(truncate(wt, wW), wW)) + " " +
			branchStyle.Render(pad(truncate(br, bW), bW)) + " " +
			uptimeStyle.Render(pad(uptimeText(s.Uptime), 6)) + " " +
			portStyle.Render(pad(fmt.Sprintf(":%d", s.Port), 6)) + " " +
			ramStyle.Render(pad(ramText(s.RAMBytes), ramWidth)) + " " +
			agentTag(s.Agent)

		if selectedRow {
			body = selBg.Render(body)
		}
		b.WriteString(gutter + body + "\n")
	}
	return b.String()
}

// footer shows a kill confirmation when one is pending, otherwise the key hints
// and auto-refresh cadence with any transient flash message above them.
func (m model) footer() string {
	if m.pendingKill != nil {
		return errMsgStyle.Render("  kill "+m.pendingKill.desc+" ?") +
			faintStyle.Render("   [y] confirm   [any other key] cancel")
	}

	var b strings.Builder
	if m.flash != "" {
		b.WriteString(flashStyle.Render("  "+m.flash) + "\n")
	}
	hints := faintStyle.Render("  ↑/↓") + dimStyle.Render(" move") +
		faintStyle.Render("   o") + dimStyle.Render(" open") +
		faintStyle.Render("   c") + dimStyle.Render(" copy") +
		faintStyle.Render("   k") + dimStyle.Render(" kill") +
		faintStyle.Render("   r") + dimStyle.Render(" refresh") +
		faintStyle.Render("   q") + dimStyle.Render(" quit") +
		faintStyle.Render(fmt.Sprintf("   · auto %s", m.interval))
	b.WriteString(hints)
	return b.String()
}

// boardWidth clamps the drawing width so the board never gets absurdly wide and
// never underflows on a narrow terminal.
func (m model) boardWidth() int {
	w := m.width
	if w <= 0 {
		w = 100
	}
	if w > 120 {
		w = 120
	}
	if w < 40 {
		w = 40
	}
	return w
}

// chip renders a modern "soft" count chip: bright colored text on a muted dark
// fill, padded — a contemporary badge rather than a harsh inverse block.
func chip(label string, fg, bg lipgloss.Color) string {
	return lipgloss.NewStyle().
		Background(bg).
		Foreground(fg).
		Bold(true).
		Padding(0, 1).
		Render(label)
}

// statusCell renders the per-row status "calm by default, loud on errors": a
// healthy/starting server is just a colored dot + word (no block), while a 5xx
// keeps a pill — a modern soft one (bright text on a dark-red fill) — so a real
// failure still screams without making the whole column look heavy.
func statusCell(s scan.Server) string {
	switch s.Status {
	case scan.StatusHealthy:
		return lipgloss.NewStyle().Foreground(healthyColor).Width(pillWidth).Render("● healthy")
	case scan.StatusStarting:
		return lipgloss.NewStyle().Foreground(startingColor).Width(pillWidth).Render("◐ starting")
	case scan.StatusResponded:
		if s.Code >= 500 {
			return lipgloss.NewStyle().
				Background(errorBg).
				Foreground(errorColor).
				Bold(true).
				Width(pillWidth).
				Align(lipgloss.Center).
				Render(fmt.Sprintf("▲ %d ERR", s.Code))
		}
		return lipgloss.NewStyle().Foreground(startingColor).Width(pillWidth).Render(fmt.Sprintf("◑ %d", s.Code))
	default:
		return lipgloss.NewStyle().Foreground(idleColor).Width(pillWidth).Render("○ down")
	}
}

// statusColor is the bare accent color for a status, used for the row gutter.
func statusColor(s scan.Server) lipgloss.Color {
	switch s.Status {
	case scan.StatusHealthy:
		return healthyColor
	case scan.StatusStarting:
		return startingColor
	case scan.StatusResponded:
		if s.Code >= 500 {
			return errorColor
		}
		return startingColor
	default:
		return idleColor
	}
}

// agentTag renders the coding-agent badge in the pink chrome family.
func agentTag(agent string) string {
	switch agent {
	case "claude":
		return lipgloss.NewStyle().Foreground(lipgloss.Color("213")).Render("✦ claude")
	case "codex":
		return lipgloss.NewStyle().Foreground(lipgloss.Color("219")).Render("✦ codex")
	case "":
		return ""
	default:
		return dimStyle.Render("✦ " + agent)
	}
}

// tallies counts running servers by broad health bucket for the chip bar.
func tallies(vis []scan.Server) (up, starting, errs int) {
	for _, s := range vis {
		switch s.Status {
		case scan.StatusHealthy:
			up++
		case scan.StatusStarting:
			starting++
		case scan.StatusResponded:
			if s.Code >= 500 {
				errs++
			} else {
				up++ // a non-5xx response still counts as serving
			}
		}
	}
	return up, starting, errs
}

func showsProjectColumn(servers []scan.Server) bool {
	seen := map[string]bool{}
	for _, s := range servers {
		if s.Project == "" {
			continue
		}
		seen[s.Project] = true
		if len(seen) > 1 {
			return true
		}
	}
	return false
}

func columnWidths(servers []scan.Server) (pw, ww, bw int) {
	pw, ww, bw = len("PROJECT"), len("WORKTREE"), len("BRANCH")
	for _, s := range servers {
		if l := len([]rune(s.Project)); l > pw {
			pw = l
		}
		if l := len([]rune(s.Worktree)); l > ww {
			ww = l
		}
		if l := len([]rune(s.Branch)); l > bw {
			bw = l
		}
	}
	return min(pw, worktreeMax), min(ww, worktreeMax), min(bw, branchMax)
}

// ramText is the row's RAM cell: the shared humanized form, or a dash when it
// is unknown (so the column never goes blank in the dashboard).
func ramText(bytes uint64) string {
	if h := scan.HumanizeRAM(bytes); h != "" {
		return h
	}
	return "—"
}

// uptimeText is the row's uptime cell: the shared humanized form, or a dash
// when it is unknown (so the column never goes blank in the dashboard).
func uptimeText(d time.Duration) string {
	if h := scan.HumanizeUptime(d); h != "" {
		return h
	}
	return "—"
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

// pad right-pads s with spaces to width w (runes), so colored cells align
// without relying on lipgloss.Width inside an already-styled string.
func pad(s string, w int) string {
	n := len([]rune(s))
	if n >= w {
		return s
	}
	return s + strings.Repeat(" ", w-n)
}
