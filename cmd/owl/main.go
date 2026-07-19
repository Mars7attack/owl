// Command owl monitors the dev servers running across the git worktrees of one
// repository or a saved/ad hoc workspace.
//
//	owl       live TUI dashboard
//	owl ls    one-shot JSON snapshot for AI agents / scripts
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/Mars7attack/owl/internal/render"
	"github.com/Mars7attack/owl/internal/scan"
	"github.com/Mars7attack/owl/internal/tui"
	"github.com/Mars7attack/owl/internal/workspace"
)

const usage = `owl — monitor dev servers across your git worktrees

Usage:
  owl                         live TUI dashboard (auto-refreshes)
  owl ls                      print a one-shot JSON snapshot (for agents / scripts)
  owl workspace save NAME DIR [DIR...]
  owl workspace list
  owl workspace show NAME
  owl workspace rm NAME

Flags:
  -C <path>                   repository directory to inspect; repeat for a workspace (default: current directory)
  -w <name>                   saved workspace to inspect
  -i <duration>               TUI refresh interval (default: 10s)
  -a                          (ls) list idle worktrees too, not just running servers
  -h                          show this help
`

type repoDirsFlag []string

func (f *repoDirsFlag) Set(value string) error {
	*f = append(*f, value)
	return nil
}

func (f *repoDirsFlag) String() string {
	return strings.Join(*f, ",")
}

func main() {
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "workspace" {
		os.Exit(workspaceCmd(args[1:]))
	}

	mode := "tui"
	if len(args) > 0 && args[0] == "ls" {
		mode = "ls"
		args = args[1:]
	}

	fs := flag.NewFlagSet("owl", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	var repoDirs repoDirsFlag
	fs.Var(&repoDirs, "C", "repository directory (repeatable)")
	workspaceName := fs.String("w", "", "saved workspace")
	interval := fs.Duration("i", 10*time.Second, "TUI refresh interval")
	all := fs.Bool("a", false, "list idle worktrees too (ls)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		os.Exit(2)
	}

	dirs, scope, err := resolveTargets(repoDirs, *workspaceName)
	if err != nil {
		fmt.Fprintln(os.Stderr, "owl:", err)
		os.Exit(1)
	}

	scanner := scan.New()

	switch mode {
	case "ls":
		res, err := scanner.SnapshotMany(dirs)
		if err != nil {
			fmt.Fprintln(os.Stderr, "owl:", err)
			os.Exit(1)
		}
		fmt.Print(render.JSON(res, *all))
	default:
		if err := tui.Run(scanner, dirs, scope, *interval); err != nil {
			fmt.Fprintln(os.Stderr, "owl:", err)
			os.Exit(1)
		}
	}
}

func resolveTargets(repoDirs []string, workspaceName string) ([]string, string, error) {
	if workspaceName != "" {
		if len(repoDirs) > 0 {
			return nil, "", errors.New("-w and -C cannot be used together")
		}
		cfg, err := workspace.Load()
		if err != nil {
			return nil, "", err
		}
		dirs, ok := cfg.Workspaces[workspaceName]
		if !ok {
			return nil, "", fmt.Errorf("unknown workspace %q", workspaceName)
		}
		dirs, err = workspace.NormalizeDirs(dirs)
		if err != nil {
			return nil, "", err
		}
		return dirs, workspaceName, nil
	}

	if len(repoDirs) == 0 {
		repoDirs = []string{"."}
	}
	dirs, err := workspace.NormalizeDirs(repoDirs)
	if err != nil {
		return nil, "", err
	}
	return dirs, "", nil
}

func workspaceCmd(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, workspaceUsage())
		return 2
	}

	switch args[0] {
	case "save":
		if len(args) < 3 {
			fmt.Fprint(os.Stderr, workspaceUsage())
			return 2
		}
		name := args[1]
		if strings.TrimSpace(name) == "" {
			fmt.Fprintln(os.Stderr, "owl: workspace name cannot be empty")
			return 1
		}
		dirs, err := workspace.NormalizeDirs(args[2:])
		if err != nil {
			fmt.Fprintln(os.Stderr, "owl:", err)
			return 1
		}
		if err := workspace.ValidateDirs(dirs); err != nil {
			fmt.Fprintln(os.Stderr, "owl:", err)
			return 1
		}
		cfg, err := workspace.Load()
		if err != nil {
			fmt.Fprintln(os.Stderr, "owl:", err)
			return 1
		}
		cfg.Workspaces[name] = dirs
		if err := workspace.Save(cfg); err != nil {
			fmt.Fprintln(os.Stderr, "owl:", err)
			return 1
		}
		fmt.Printf("saved workspace %q (%d dirs)\n", name, len(dirs))
		return 0

	case "list":
		if len(args) != 1 {
			fmt.Fprint(os.Stderr, workspaceUsage())
			return 2
		}
		cfg, err := workspace.Load()
		if err != nil {
			fmt.Fprintln(os.Stderr, "owl:", err)
			return 1
		}
		for _, entry := range workspace.List(cfg) {
			fmt.Printf("%s\t%s\n", entry.Name, strings.Join(entry.Dirs, " "))
		}
		return 0

	case "show":
		if len(args) != 2 {
			fmt.Fprint(os.Stderr, workspaceUsage())
			return 2
		}
		cfg, err := workspace.Load()
		if err != nil {
			fmt.Fprintln(os.Stderr, "owl:", err)
			return 1
		}
		dirs, ok := cfg.Workspaces[args[1]]
		if !ok {
			fmt.Fprintf(os.Stderr, "owl: unknown workspace %q\n", args[1])
			return 1
		}
		for _, dir := range dirs {
			fmt.Println(dir)
		}
		return 0

	case "rm", "remove":
		if len(args) != 2 {
			fmt.Fprint(os.Stderr, workspaceUsage())
			return 2
		}
		cfg, err := workspace.Load()
		if err != nil {
			fmt.Fprintln(os.Stderr, "owl:", err)
			return 1
		}
		if _, ok := cfg.Workspaces[args[1]]; !ok {
			fmt.Fprintf(os.Stderr, "owl: unknown workspace %q\n", args[1])
			return 1
		}
		delete(cfg.Workspaces, args[1])
		if err := workspace.Save(cfg); err != nil {
			fmt.Fprintln(os.Stderr, "owl:", err)
			return 1
		}
		fmt.Printf("removed workspace %q\n", args[1])
		return 0

	default:
		fmt.Fprint(os.Stderr, workspaceUsage())
		return 2
	}
}

func workspaceUsage() string {
	return `Usage:
  owl workspace save NAME DIR [DIR...]
  owl workspace list
  owl workspace show NAME
  owl workspace rm NAME
`
}
