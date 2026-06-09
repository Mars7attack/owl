package scan

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// LsofPortLister lists listening TCP sockets via lsof. Works on macOS and
// Linux. lsof's -F field output is stable and machine-parsable.
type LsofPortLister struct{}

func (LsofPortLister) Listeners() ([]Listener, error) {
	// -n no DNS, -P numeric ports (so we get "3000" not "hbci"),
	// -iTCP -sTCP:LISTEN only listening TCP sockets,
	// -Fpcn machine output with the pid (p), command (c) and name (n) fields.
	out, err := run(5*time.Second, "lsof", "-nP", "-iTCP", "-sTCP:LISTEN", "-Fpcn")
	if len(out) == 0 {
		if err != nil {
			return nil, fmt.Errorf("lsof: %w (is lsof installed?)", err)
		}
		return nil, nil
	}
	return parseListeners(string(out)), nil
}

// parseListeners reads lsof -Fpcn output. Lines are tagged by their first
// character: p<pid>, c<command>, n<address>. Each n line under the current
// p/c pair is one listening socket.
func parseListeners(s string) []Listener {
	var out []Listener
	var pid int
	var command string
	for _, line := range strings.Split(s, "\n") {
		if line == "" {
			continue
		}
		switch line[0] {
		case 'p':
			pid, _ = strconv.Atoi(line[1:])
			command = ""
		case 'c':
			command = line[1:]
		case 'n':
			if port := parsePort(line[1:]); port > 0 {
				out = append(out, Listener{Port: port, PID: pid, Command: command})
			}
		}
	}
	return out
}

// parsePort extracts the port from an lsof address such as "*:3000",
// "127.0.0.1:5432" or "[::1]:5432". Returns 0 when there is no numeric port.
func parsePort(addr string) int {
	i := strings.LastIndex(addr, ":")
	if i < 0 {
		return 0
	}
	port, err := strconv.Atoi(addr[i+1:])
	if err != nil {
		return 0
	}
	return port
}

// LsofCwdResolver resolves a PID to its working directory via lsof.
type LsofCwdResolver struct{}

func (LsofCwdResolver) Cwds(pids []int) (map[int]string, error) {
	res := map[int]string{}
	if len(pids) == 0 {
		return res, nil
	}

	ids := make([]string, len(pids))
	for i, p := range pids {
		ids[i] = strconv.Itoa(p)
	}

	// -a ANDs the -p and -d selections. Without it lsof ORs them and prints
	// the cwd of EVERY process plus all files of the listed pids.
	out, err := run(5*time.Second, "lsof", "-a", "-p", strings.Join(ids, ","), "-d", "cwd", "-Fpn")
	if len(out) == 0 {
		if err != nil {
			return res, fmt.Errorf("lsof cwd: %w", err)
		}
		return res, nil
	}

	var pid int
	for _, line := range strings.Split(string(out), "\n") {
		if line == "" {
			continue
		}
		switch line[0] {
		case 'p':
			pid, _ = strconv.Atoi(line[1:])
		case 'n':
			if pid != 0 {
				res[pid] = line[1:]
			}
		}
	}
	return res, nil
}
