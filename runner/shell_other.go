//go:build !windows

package runner

import (
	"context"
	"os"
	"os/exec"
	"syscall"
)

// shellCommand runs command through sh.
func shellCommand(ctx context.Context, command string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd
}

// killTree stops a shellCommand and everything it started, which share its
// process group.
func killTree(p *os.Process) error {
	return syscall.Kill(-p.Pid, syscall.SIGKILL)
}
