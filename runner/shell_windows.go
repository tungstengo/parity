package runner

import (
	"context"
	"os/exec"
	"syscall"
)

// shellCommand runs command through cmd.exe. The command line is passed
// as-is, because cmd.exe does its own quote parsing that Go's argument
// escaping would break...
func shellCommand(ctx context.Context, command string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /d /s /c "` + command + `"`}
	return cmd
}
