package main

import (
	"context"
	"fmt"
	"io"

	"github.com/squitoey/atlas/internal/gates"
)

func runMerge(args []string, stdout, stderr io.Writer) int {
	var ref string
	dryRun := false
	for _, a := range args {
		switch {
		case a == "--dry-run":
			dryRun = true
		case ref == "" && a != "" && a[0] != '-':
			ref = a
		default:
			fmt.Fprint(stderr, usage)
			return 2
		}
	}
	if ref == "" {
		fmt.Fprint(stderr, usage)
		return 2
	}
	outcome, err := gates.Merge(context.Background(), ".", gates.NewGitHub("."), ref, dryRun, stdout)
	if err != nil {
		fmt.Fprintln(stderr, "atlas merge:", err)
		return 2
	}
	if outcome == gates.Refused {
		return 1
	}
	return 0
}
