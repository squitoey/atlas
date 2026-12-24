package main

import (
	"fmt"
	"io"
	"runtime/debug"
)

var version = ""

func currentVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

func runVersion(stdout io.Writer) int {
	fmt.Fprintf(stdout, "atlas %s\n", currentVersion())
	return 0
}
