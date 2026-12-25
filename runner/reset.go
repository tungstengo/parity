package runner

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"time"
)

// resetTimeout bounds one reset command; migrate:fresh with seeders on a
// large app can take a while...
var resetTimeout = 5 * time.Minute

// runReset runs command in dir through the system shell and returns an error
// carrying the tail of its output when it fails.
func runReset(ctx context.Context, command, dir string) error {
	ctx, cancel := context.WithTimeout(ctx, resetTimeout)
	defer cancel()

	cmd := shellCommand(ctx, command)
	cmd.Dir = dir
	// Stop what the shell started, not the shell alone, and do not wait for
	// an output that something still holds open.
	cmd.Cancel = func() error { return killTree(cmd.Process) }
	cmd.WaitDelay = 5 * time.Second

	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out

	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			err = fmt.Errorf("timed out after %s", resetTimeout)
		}
		return fmt.Errorf("%q in %s: %w%s", command, dir, err, tail(out.String(), 20))
	}
	return nil
}

func tail(output string, n int) string {
	lines := strings.Split(strings.TrimRight(output, "\r\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return ""
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	for i, l := range lines {
		lines[i] = "    | " + strings.TrimRight(l, "\r")
	}
	return "\n" + strings.Join(lines, "\n")
}
