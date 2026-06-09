// Command owl monitors the dev servers running across the git worktrees of a
// repository.
//
//	owl       live TUI dashboard
//	owl ls    one-shot markdown snapshot for AI agents / scripts
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/originlabs/owl/internal/render"
	"github.com/originlabs/owl/internal/scan"
	"github.com/originlabs/owl/internal/tui"
)

const usage = `owl — monitor dev servers across your git worktrees

Usage:
  owl              live TUI dashboard (auto-refreshes)
  owl ls           print a one-shot markdown snapshot (for agents / scripts)

Flags:
  -C <path>        repository directory to inspect (default: current directory)
  -i <duration>    TUI refresh interval (default: 10s)
  -a               (ls) list idle worktrees too, not just running servers
  -h               show this help
`

func main() {
	args := os.Args[1:]

	mode := "tui"
	if len(args) > 0 && args[0] == "ls" {
		mode = "ls"
		args = args[1:]
	}

	fs := flag.NewFlagSet("owl", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	repoDir := fs.String("C", ".", "repository directory")
	interval := fs.Duration("i", 10*time.Second, "TUI refresh interval")
	all := fs.Bool("a", false, "list idle worktrees too (ls)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		os.Exit(2)
	}

	scanner := scan.New()

	switch mode {
	case "ls":
		res, err := scanner.Snapshot(*repoDir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "owl:", err)
			os.Exit(1)
		}
		fmt.Print(render.Markdown(res, *all))
	default:
		if err := tui.Run(scanner, *repoDir, *interval); err != nil {
			fmt.Fprintln(os.Stderr, "owl:", err)
			os.Exit(1)
		}
	}
}
