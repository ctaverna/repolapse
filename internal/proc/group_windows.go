//go:build windows

package proc

import (
	"os/exec"
	"syscall"
)

// Prepare puts a program in a process group of its own: a Ctrl+C in the console
// is sent to every process that shares it, and the program must not be one of them,
// since repolapse alone decides how it ends.
func Prepare(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
	cmd.Cancel = func() error { return Kill(cmd) }
}

// Kill stops the program.
func Kill(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}
