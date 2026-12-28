//go:build !windows

package browser

import (
	"io"
	"os"
	"os/exec"
)

// pipes are the two ends that stay with the program: where it writes to the browser, and where it reads from it.
type pipes struct {
	toBrowser   io.WriteCloser
	fromBrowser io.ReadCloser
	// theirs are the ends the browser has, closed here once it runs.
	theirs []*os.File
}

// connect makes the pipes and arranges for the browser to have its ends: the descriptors 3 and 4, which
// --remote-debugging-pipe reads and writes. It must be called after the group is prepared.
func connect(cmd *exec.Cmd) (*pipes, error) {
	inR, inW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		_ = inR.Close()
		_ = inW.Close()
		return nil, err
	}
	cmd.ExtraFiles = []*os.File{inR, outW}
	return &pipes{toBrowser: inW, fromBrowser: outR, theirs: []*os.File{inR, outW}}, nil
}

// pipeArgs are the options that say where the pipes are.
func (p *pipes) pipeArgs() []string { return []string{"--remote-debugging-pipe"} }

// release closes the ends the browser has.
func (p *pipes) release() {
	for _, f := range p.theirs {
		_ = f.Close()
	}
	p.theirs = nil
}

// close closes the ends that stay here, and those of the browser that are still open.
func (p *pipes) close() {
	p.release()
	_ = p.toBrowser.Close()
	_ = p.fromBrowser.Close()
}
