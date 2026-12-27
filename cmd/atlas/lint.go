package main

import (
	"fmt"
	"io"

	"github.com/squitoey/atlas/internal/lint"
	"github.com/squitoey/atlas/internal/lint/baseline"
	"github.com/squitoey/atlas/internal/lint/rule"
)

func runLint(rest []string, stdout, stderr io.Writer) int {
	write := len(rest) == 1 && rest[0] == "--baseline-write"
	if len(rest) > 0 && !write {
		fmt.Fprint(stderr, usage)
		return 2
	}
	findings, err := lint.Run(".")
	if err != nil {
		fmt.Fprintln(stderr, "atlas lint:", err)
		return 2
	}
	findings, notices := splitNotices(findings)
	for _, n := range notices {
		if n.Skipped {
			fmt.Fprintln(stderr, n.Message)
		} else {
			fmt.Fprintln(stdout, n.Message)
		}
	}
	if write {
		if err := baseline.Write(".", findings); err != nil {
			fmt.Fprintln(stderr, "atlas lint:", err)
			return 2
		}
		fmt.Fprintf(stdout, "atlas lint: %s records %d finding(s)\n", baseline.Path, len(findings))
		return 0
	}
	base, ok, err := baseline.Read(".")
	if err != nil {
		fmt.Fprintln(stderr, "atlas lint:", err)
		return 2
	}
	what := "finding(s)"
	if ok {
		var shrink []baseline.Shrink
		findings, shrink = baseline.Compare(base, findings)
		for _, s := range shrink {
			fmt.Fprintf(stdout, "baseline can shrink: %s %s %d -> %d; run atlas lint --baseline-write\n", s.Path, s.Rule, s.From, s.To)
		}
		what = "finding(s) over " + baseline.Path
	}
	for _, f := range findings {
		fmt.Fprintf(stdout, "%s:%d: %s: %s\n", f.Path, f.Line, f.Rule, f.Message)
	}
	if len(findings) > 0 {
		fmt.Fprintf(stderr, "atlas lint: %d %s\n", len(findings), what)
		return 1
	}
	return 0
}

func splitNotices(all []rule.Finding) (findings, notices []rule.Finding) {
	for _, f := range all {
		if f.Notice {
			notices = append(notices, f)
		} else {
			findings = append(findings, f)
		}
	}
	return findings, notices
}
