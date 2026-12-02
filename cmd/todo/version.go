package main

import (
	"fmt"
	"io"
	"runtime/debug"
)

// version is the version of the binary. A release build sets it with
// -ldflags "-X main.version=v1.2.3"; otherwise it is empty and
// versionString falls back to the build info.
var version string

// readBuildInfo is the lookup of the build info. Tests replace it.
var readBuildInfo = debug.ReadBuildInfo

// versionString returns the version: the ldflags variable, else the module
// version of the build info (set by go install ...@vX), else "dev".
func versionString() string {
	if version != "" {
		return version
	}
	if bi, ok := readBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return "dev"
}

func versionCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		fmt.Fprintln(stderr, "todo: version: takes no arguments")
		return 2
	}
	fmt.Fprintln(stdout, "todo "+versionString())
	return 0
}
