//go:build windows

package main

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

// enableVT turns on virtual terminal processing on the console, so that it
// understands the escape sequences the pictures are made of, and returns a
// function that puts the console back as it was.
func enableVT(f *os.File) (func(), error) {
	h := windows.Handle(f.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(h, &mode); err != nil {
		return nil, fmt.Errorf("this console cannot show the picture (%w): use Windows Terminal, or --plain", err)
	}
	if err := windows.SetConsoleMode(h, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING); err != nil {
		return nil, fmt.Errorf("this console does not understand escape sequences (%w): use Windows Terminal, or --plain", err)
	}
	return func() { _ = windows.SetConsoleMode(h, mode) }, nil
}
