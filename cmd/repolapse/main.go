// Command repolapse replays the history of a Git repository as an animation.
package main

import (
	"flag"
	"fmt"
	"os"
)

// version is overridden at build time:
//
//	go build -ldflags "-X main.version=v0.1.0" ./cmd/repolapse
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) > 0 && args[0] == "stats" {
		return runStats(args[1:], os.Stdout, os.Stderr)
	}
	fs := flag.NewFlagSet("repolapse", flag.ContinueOnError)
	showVersion := fs.Bool("version", false, "print the version and exit")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *showVersion {
		fmt.Println("repolapse", version)
		return 0
	}
	fmt.Fprintln(os.Stderr, "repolapse: nothing to do yet (try --version)")
	return 2
}
