package scan

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// PsRAMResolver reports per-server resident memory via a single `ps` of the
// whole process table. It reads every process's pid, parent pid and RSS once,
// builds the parent→children tree, then sums the subtree rooted at each
// requested PID. One `ps` covers all servers regardless of how many were asked
// for — the cost does not grow with the number of dev servers.
//
// Like any RSS-based figure this over-counts shared memory (a library mapped by
// both a parent and its worker is counted twice), so the number is a proxy for
// "how much is this server costing", not an exact private-footprint.
type PsRAMResolver struct{}

func (PsRAMResolver) RAM(pids []int) (map[int]uint64, error) {
	res := map[int]uint64{}
	if len(pids) == 0 {
		return res, nil
	}

	out, err := run(5*time.Second, "ps", "-axo", "pid=,ppid=,rss=")
	if len(out) == 0 {
		if err != nil {
			return res, fmt.Errorf("ps rss: %w", err)
		}
		return res, nil
	}

	rss, children := parseProcTree(string(out))
	for _, root := range pids {
		res[root] = subtreeRSS(root, rss, children)
	}
	return res, nil
}

// parseProcTree reads `ps -axo pid=,ppid=,rss=` lines ("<pid> <ppid> <rssKB>")
// into a per-PID resident-bytes map and a parent→children adjacency map.
func parseProcTree(s string) (rss map[int]uint64, children map[int][]int) {
	rss = map[int]uint64{}
	children = map[int][]int{}
	for _, line := range strings.Split(s, "\n") {
		f := strings.Fields(line)
		if len(f) != 3 {
			continue
		}
		pid, err1 := strconv.Atoi(f[0])
		ppid, err2 := strconv.Atoi(f[1])
		kb, err3 := strconv.ParseUint(f[2], 10, 64)
		if err1 != nil || err2 != nil || err3 != nil {
			continue
		}
		rss[pid] = kb * 1024
		children[ppid] = append(children[ppid], pid)
	}
	return rss, children
}

// subtreeRSS sums the resident memory of root and every process descended from
// it, walking the children map. A visited set guards against the pathological
// case of a cycle in the reported parentage so the walk always terminates.
func subtreeRSS(root int, rss map[int]uint64, children map[int][]int) uint64 {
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
		total += rss[pid]
		stack = append(stack, children[pid]...)
	}
	return total
}

// HumanizeRAM renders a resident-memory size compactly for the dashboard and
// the `owl ls` output: "340M", "1.2G". Zero (unknown / down) renders as "".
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
