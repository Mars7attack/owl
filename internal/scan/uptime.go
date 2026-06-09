package scan

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// PsUptimeResolver reports how long processes have been running via `ps`.
type PsUptimeResolver struct{}

func (PsUptimeResolver) Uptimes(pids []int) (map[int]time.Duration, error) {
	res := map[int]time.Duration{}
	if len(pids) == 0 {
		return res, nil
	}

	ids := make([]string, len(pids))
	for i, p := range pids {
		ids[i] = strconv.Itoa(p)
	}

	// etime is the elapsed running time, formatted "[[dd-]hh:]mm:ss".
	out, err := run(5*time.Second, "ps", "-o", "pid=,etime=", "-p", strings.Join(ids, ","))
	if len(out) == 0 {
		if err != nil {
			return res, fmt.Errorf("ps etime: %w", err)
		}
		return res, nil
	}

	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		i := strings.IndexByte(line, ' ')
		if i < 0 {
			continue
		}
		pid, err := strconv.Atoi(line[:i])
		if err != nil {
			continue
		}
		res[pid] = parseEtime(strings.TrimSpace(line[i+1:]))
	}
	return res, nil
}

// parseEtime parses the `ps` elapsed-time format: "ss", "mm:ss", "hh:mm:ss",
// or "dd-hh:mm:ss".
func parseEtime(s string) time.Duration {
	days := 0
	if i := strings.IndexByte(s, '-'); i >= 0 {
		days, _ = strconv.Atoi(s[:i])
		s = s[i+1:]
	}
	parts := strings.Split(s, ":")
	var h, m, sec int
	switch len(parts) {
	case 3:
		h, _ = strconv.Atoi(parts[0])
		m, _ = strconv.Atoi(parts[1])
		sec, _ = strconv.Atoi(parts[2])
	case 2:
		m, _ = strconv.Atoi(parts[0])
		sec, _ = strconv.Atoi(parts[1])
	case 1:
		sec, _ = strconv.Atoi(parts[0])
	default:
		return 0
	}
	return time.Duration(days)*24*time.Hour +
		time.Duration(h)*time.Hour +
		time.Duration(m)*time.Minute +
		time.Duration(sec)*time.Second
}
