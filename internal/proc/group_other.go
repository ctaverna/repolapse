//go:build !unix && !windows

package proc

import "os/exec"

// Prepare makes cancelling the command kill the program.
func Prepare(cmd *exec.Cmd) {
	cmd.Cancel = func() error { return Kill(cmd) }
}

// Kill stops the program.
func Kill(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}
