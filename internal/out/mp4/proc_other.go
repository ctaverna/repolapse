//go:build !unix && !windows

package mp4

import "os/exec"

func prepare(cmd *exec.Cmd) {
	cmd.Cancel = func() error { return kill(cmd) }
}

func kill(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}
