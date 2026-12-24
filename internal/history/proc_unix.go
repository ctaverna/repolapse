//go:build unix

package history

import (
	"os/exec"
	"syscall"
)

// ownGroup runs cmd in its own process group and makes cancelling it stop the
// whole group: git starts helper programs (git-remote-https) that would
// otherwise keep running, and keep the output pipes open, after git is gone.
func ownGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
