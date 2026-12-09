//go:build !windows

package main

import "os"

// enableVT does nothing: terminals other than the Windows console understand
// escape sequences as they are.
func enableVT(*os.File) (func(), error) { return func() {}, nil }
