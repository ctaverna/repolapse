package browser

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// ErrNotFound is the error when no browser is installed in the usual places or in PATH.
var ErrNotFound = errors.New("no Google Chrome, Chromium or Microsoft Edge was found")

// NamedError is the error when the browser that was named is not there or is not a program.
type NamedError struct {
	Name string
	Err  error
}

func (e *NamedError) Error() string {
	return fmt.Sprintf("the browser %s cannot be used: %v", e.Name, e.Err)
}
func (e *NamedError) Unwrap() error { return e.Err }

// system is what Find asks of the machine, so that a test can put another in its place.
type system struct {
	goos     string
	getenv   func(string) string
	home     string
	isFile   func(path string) bool
	lookPath func(name string) (string, error)
}

func hostSystem() system {
	home, _ := os.UserHomeDir()
	return system{goos: runtime.GOOS, getenv: os.Getenv, home: home, isFile: isRunnable, lookPath: exec.LookPath}
}

// isRunnable tells whether a path is a file that can be run (on Windows, any file).
func isRunnable(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	return runtime.GOOS == "windows" || info.Mode().Perm()&0o111 != 0
}

// Find gives the program to run: the one named (override), which is a path or a name in PATH, or the first of
// Google Chrome, Chromium and Microsoft Edge, in this order, in the usual places of the system and in PATH.
func Find(override string) (string, error) { return hostSystem().find(override) }

func (s system) find(override string) (string, error) {
	if override != "" {
		if strings.ContainsAny(override, `/\`) {
			if !s.isFile(override) {
				return "", &NamedError{Name: override, Err: errors.New("it is not a program")}
			}
			return override, nil
		}
		path, err := s.lookPath(override)
		if err != nil {
			return "", &NamedError{Name: override, Err: errors.New("it was not found in the PATH")}
		}
		return path, nil
	}
	for _, c := range s.candidates() {
		if c.path != "" && s.isFile(c.path) {
			return c.path, nil
		}
		if c.name != "" {
			if path, err := s.lookPath(c.name); err == nil {
				return path, nil
			}
		}
	}
	return "", ErrNotFound
}

// candidate is a place to look in, or a name to look for in PATH.
type candidate struct{ path, name string }

// candidates are the places and the names to try, in the order of preference: all that is for Google Chrome, then
// all that is for Chromium, then all that is for Microsoft Edge.
func (s system) candidates() []candidate {
	var out []candidate
	var roots []string
	switch s.goos {
	case "darwin":
		roots = []string{"/Applications", filepath.Join(s.home, "Applications")}
	case "windows":
		for _, v := range []string{"ProgramFiles", "ProgramFiles(x86)", "LocalAppData"} {
			if dir := s.getenv(v); dir != "" {
				roots = append(roots, dir)
			}
		}
	}
	apps := []struct {
		mac     [2]string // the application and the program in it
		windows []string
		names   []string // in PATH
	}{
		{[2]string{"Google Chrome", "Google Chrome"}, []string{"Google", "Chrome", "Application", "chrome.exe"}, []string{"google-chrome", "google-chrome-stable"}},
		{[2]string{"Chromium", "Chromium"}, []string{"Chromium", "Application", "chrome.exe"}, []string{"chromium", "chromium-browser"}},
		{[2]string{"Microsoft Edge", "Microsoft Edge"}, []string{"Microsoft", "Edge", "Application", "msedge.exe"}, []string{"microsoft-edge", "microsoft-edge-stable"}},
	}
	for _, app := range apps {
		for _, root := range roots {
			if s.goos == "darwin" {
				out = append(out, candidate{path: filepath.Join(root, app.mac[0]+".app", "Contents", "MacOS", app.mac[1])})
			} else {
				out = append(out, candidate{path: filepath.Join(append([]string{root}, app.windows...)...)})
			}
		}
		if s.goos == "windows" {
			out = append(out, candidate{name: app.windows[len(app.windows)-1]})
			continue
		}
		for _, name := range app.names {
			out = append(out, candidate{name: name})
		}
	}
	return out
}
