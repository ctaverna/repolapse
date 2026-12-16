//go:build !unix

package history

import "os/exec"

// ownGroup has nothing to add here: Windows ends the children of a killed
// process through the job of the parent, and WaitDelay bounds the wait.
func ownGroup(cmd *exec.Cmd) {}
