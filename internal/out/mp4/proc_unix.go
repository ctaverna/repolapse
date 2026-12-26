//go:build unix

package mp4

import (
	"os/exec"
	"syscall"
)

// prepare runs ffmpeg in a group of its own: Ctrl+C in a terminal goes to the
// foreground group, which is repolapse's, and repolapse alone decides how
// ffmpeg ends. Cancelling the command kills the whole group.
func prepare(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return kill(cmd) }
}

// kill stops ffmpeg and anything it started.
func kill(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}
