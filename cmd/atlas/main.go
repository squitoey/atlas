package main

import (
	"fmt"
	"io"
	"os"

	"github.com/squitoey/atlas/internal/gitscan"
	"github.com/squitoey/atlas/internal/lint"
	"github.com/squitoey/atlas/internal/terms"
)

const usage = `usage:
  atlas terms staged          refuse staged files that contain a private term
  atlas terms message <file>  refuse a commit message that contains a private term
  atlas terms history         refuse any commit message or added line, on any ref, that contains a private term
  atlas lint                  refuse comments and markdown outside the allowlist in this repository
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	switch {
	case len(args) >= 2 && args[0] == "terms":
		return runTerms(args[1], args[2:], stdout, stderr)
	case len(args) == 1 && args[0] == "lint":
		return runLint(stdout, stderr)
	}
	fmt.Fprint(stderr, usage)
	return 2
}

func runLint(stdout, stderr io.Writer) int {
	findings, err := lint.Run(".")
	if err != nil {
		fmt.Fprintln(stderr, "atlas lint:", err)
		return 2
	}
	for _, f := range findings {
		fmt.Fprintf(stdout, "%s:%d: %s: %s\n", f.Path, f.Line, f.Rule, f.Message)
	}
	if len(findings) > 0 {
		fmt.Fprintf(stderr, "atlas lint: %d finding(s)\n", len(findings))
		return 1
	}
	return 0
}

func runTerms(mode string, rest []string, stdout, stderr io.Writer) int {
	list, err := terms.Load()
	if err != nil {
		fmt.Fprintln(stderr, "atlas terms:", err)
		return 2
	}
	texts, err := collect(mode, rest)
	if err != nil {
		fmt.Fprintln(stderr, "atlas terms:", err)
		return 2
	}
	found := 0
	for _, text := range texts {
		for _, m := range list.Find(text.Body) {
			found++
			fmt.Fprintf(stdout, "%s:%d: private term #%d\n", text.Where, text.Line+m.Line-1, m.Term)
		}
	}
	if found > 0 {
		fmt.Fprintf(stderr, "atlas terms: %d private term(s) found; this repo is public\n", found)
		return 1
	}
	return 0
}

func collect(mode string, rest []string) ([]gitscan.Text, error) {
	switch {
	case mode == "staged" && len(rest) == 0:
		return gitscan.Staged(".")
	case mode == "history" && len(rest) == 0:
		return gitscan.History(".")
	case mode == "message" && len(rest) == 1:
		body, err := os.ReadFile(rest[0])
		if err != nil {
			return nil, err
		}
		return []gitscan.Text{{Where: "commit message", Line: 1, Body: string(body)}}, nil
	}
	return nil, fmt.Errorf("unknown command %q\n%s", append([]string{mode}, rest...), usage)
}
