package scan

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// PsRAMResolver reports per-server memory as the **phys_footprint** — the same
// figure Activity Monitor's "Memory" column shows, and the one the macOS memory
// pressure system actually acts on.
//
// It deliberately does NOT use `ps` RSS. On a memory-pressured Mac most of a
// process's memory is compressed: compressed pages leave the resident set (so
// RSS collapses) but still count against the process's footprint. RSS would
// report a 2 GB Next dev server as ~300 MB — wrong in exactly the situation
// where you most want the truth.
//
// It joins two one-shot reads: `top -l 1 -stats pid,mem` for each PID's
// footprint, and `ps -axo pid=,ppid=` for the parent→child tree (a dev server
// forks workers). Both are single calls whose cost is independent of how many
// servers are asked for; the footprint of each server's whole subtree is then
// summed.
type PsRAMResolver struct{}

func (PsRAMResolver) RAM(pids []int) (map[int]uint64, error) {
	res := map[int]uint64{}
	if len(pids) == 0 {
		return res, nil
	}

	topOut, err := run(10*time.Second, "top", "-l", "1", "-stats", "pid,mem")
	if len(topOut) == 0 {
		if err != nil {
			return res, fmt.Errorf("top: %w", err)
		}
		return res, nil
	}
	footprint := parseTopMem(string(topOut))

	// The process tree (best-effort): if ps fails we still report each server's
	// own footprint, just without its workers folded in.
	psOut, _ := run(5*time.Second, "ps", "-axo", "pid=,ppid=")
	children := parseProcParents(string(psOut))

	for _, root := range pids {
		res[root] = subtreeMem(root, footprint, children)
	}
	return res, nil
}

// parseTopMem reads `top -l 1 -stats pid,mem` output into a per-PID footprint
// map (bytes). top prints a multi-line header block first; the process table
// begins at the "PID" column-header line. Each row is "<pid> <mem>" where mem
// is a human size such as "2132M", "8322K" or "1.5G".
func parseTopMem(s string) map[int]uint64 {
	res := map[int]uint64{}
	inTable := false
	for _, line := range strings.Split(s, "\n") {
		if !inTable {
			if strings.HasPrefix(strings.TrimSpace(line), "PID") {
				inTable = true
			}
			continue
		}
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		pid, err := strconv.Atoi(f[0])
		if err != nil {
			continue
		}
		res[pid] = parseTopSize(f[1])
	}
	return res
}

// parseTopSize converts a top size token ("2132M", "8322K", "1.5G", "512B") to
// bytes. top uses 1024-based units.
func parseTopSize(t string) uint64 {
	if t == "" {
		return 0
	}
	var mult float64 = 1
	num := t
	switch t[len(t)-1] {
	case 'K', 'k':
		mult, num = 1024, t[:len(t)-1]
	case 'M', 'm':
		mult, num = 1024*1024, t[:len(t)-1]
	case 'G', 'g':
		mult, num = 1024*1024*1024, t[:len(t)-1]
	case 'T', 't':
		mult, num = 1024*1024*1024*1024, t[:len(t)-1]
	case 'B', 'b':
		num = t[:len(t)-1]
	}
	v, err := strconv.ParseFloat(num, 64)
	if err != nil {
		return 0
	}
	return uint64(v * mult)
}

// parseProcParents reads `ps -axo pid=,ppid=` ("<pid> <ppid>") into a
// parent→children adjacency map.
func parseProcParents(s string) map[int][]int {
	children := map[int][]int{}
	for _, line := range strings.Split(s, "\n") {
		f := strings.Fields(line)
		if len(f) != 2 {
			continue
		}
		pid, err1 := strconv.Atoi(f[0])
		ppid, err2 := strconv.Atoi(f[1])
		if err1 != nil || err2 != nil {
			continue
		}
		children[ppid] = append(children[ppid], pid)
	}
	return children
}

// subtreeMem sums the memory of root and every process descended from it,
// walking the children map. A visited set guards against a cycle in the
// reported parentage so the walk always terminates.
func subtreeMem(root int, mem map[int]uint64, children map[int][]int) uint64 {
	var total uint64
	visited := map[int]bool{}
	stack := []int{root}
	for len(stack) > 0 {
		pid := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if visited[pid] {
			continue
		}
		visited[pid] = true
		total += mem[pid]
		stack = append(stack, children[pid]...)
	}
	return total
}

// HumanizeRAM renders a memory size compactly for the dashboard and the
// `owl ls` output: "340M", "1.2G". Zero (unknown / down) renders as "".
func HumanizeRAM(bytes uint64) string {
	if bytes == 0 {
		return ""
	}
	mb := float64(bytes) / (1024 * 1024)
	if mb < 1024 {
		return fmt.Sprintf("%.0fM", mb)
	}
	return fmt.Sprintf("%.1fG", mb/1024)
}
