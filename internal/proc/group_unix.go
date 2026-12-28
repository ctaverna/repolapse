//go:build unix

package proc

import (
	"os/exec"
	"syscall"
)

// Prepare runs a program in a group of its own: Ctrl+C in a terminal goes to the
// foreground group, which is repolapse's, and repolapse alone decides how the
// program ends. Cancelling the command kills the whole group.
func Prepare(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return Kill(cmd) }
}

// Kill stops the program and anything it started.
func Kill(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}
