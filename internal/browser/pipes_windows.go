//go:build windows

package browser

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"
)

// pipes are the two ends that stay with the program: where it writes to the browser, and where it reads from it.
type pipes struct {
	toBrowser   io.WriteCloser
	fromBrowser io.ReadCloser
	// theirs are the ends the browser has, closed here once it runs.
	theirs []*os.File
	handle [2]syscall.Handle
}

// connect makes the pipes and arranges for the browser to have its ends. There are no ExtraFiles on Windows:
// the two handles are made inheritable and named to the browser, which reads the first and writes the second
// (--remote-debugging-io-pipes). It must be called after the group is prepared, since it adds to its attributes.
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
	p := &pipes{toBrowser: inW, fromBrowser: outR, theirs: []*os.File{inR, outW}}
	p.handle = [2]syscall.Handle{syscall.Handle(inR.Fd()), syscall.Handle(outW.Fd())}
	for _, h := range p.handle {
		if err := syscall.SetHandleInformation(h, syscall.HANDLE_FLAG_INHERIT, syscall.HANDLE_FLAG_INHERIT); err != nil {
			p.close()
			return nil, err
		}
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.AdditionalInheritedHandles = append(cmd.SysProcAttr.AdditionalInheritedHandles, p.handle[0], p.handle[1])
	return p, nil
}

// pipeArgs are the options that say where the pipes are.
func (p *pipes) pipeArgs() []string {
	return []string{"--remote-debugging-pipe", fmt.Sprintf("--remote-debugging-io-pipes=%d,%d", uint(p.handle[0]), uint(p.handle[1]))}
}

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
