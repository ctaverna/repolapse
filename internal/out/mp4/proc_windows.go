//go:build windows

package mp4

import (
	"os/exec"
	"syscall"
)

// prepare puts ffmpeg in a process group of its own: a Ctrl+C in the console
// is sent to every process that shares it, and ffmpeg must not be one of them,
// since repolapse alone decides how it ends.
func prepare(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
	cmd.Cancel = func() error { return kill(cmd) }
}

// kill stops ffmpeg.
func kill(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}
