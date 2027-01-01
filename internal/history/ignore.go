package history

import (
	"context"
	"errors"
	"os/exec"
)

// NotIgnored tells whether name, a file in the folder dir, is in the working tree of a Git repository that does not
// ignore it, so that "git add ." would take it. It is false when dir is in no repository and when Git cannot tell.
func NotIgnored(ctx context.Context, dir, name string) bool {
	// check-ignore ends with 0 for an ignored file, 1 for one that is not, and 128 outside a working tree.
	_, err := runGit(ctx, dir, "check-ignore", "-q", "--", name)
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == 1
}
