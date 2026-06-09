package scan

import (
	"bytes"
	"context"
	"os/exec"
	"time"
)

// run executes a command with a timeout and returns its stdout. The exit code
// is returned as err but stdout is always returned too: lsof commonly exits
// non-zero (a file it could not stat) while still printing everything we need,
// so callers parse stdout and only treat err as fatal when stdout is empty.
func run(timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	var stdout bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout = &stdout
	err := cmd.Run()
	return stdout.Bytes(), err
}
