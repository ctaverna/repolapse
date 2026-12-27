package main

import (
	"os/exec"
	"runtime"
)

// startBrowser opens a file in the default browser of the system, and does not wait for it. It is a
// variable so that the tests put a stand-in in its place and never open a real browser.
var startBrowser = openInBrowser

func openInBrowser(path string) error {
	name, args := browserCommand(runtime.GOOS, path)
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	// The program that opens the browser ends by itself; nobody waits for it.
	go func() { _ = cmd.Wait() }()
	return nil
}

// browserCommand is the command that opens a file in the default browser, by the name Go gives the system.
func browserCommand(goos, path string) (string, []string) {
	switch goos {
	case "darwin":
		return "open", []string{path}
	case "windows":
		return "rundll32", []string{"url.dll,FileProtocolHandler", path}
	}
	return "xdg-open", []string{path}
}
